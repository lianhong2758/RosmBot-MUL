package rosm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"

	log "github.com/sirupsen/logrus"
)

// Store 是可复制的插件数据库句柄。注册时可保存句柄，OnStart 起可读写。
type Store struct {
	plugin    *PluginNode
	table     string
	extra     *sql.DB
	scope, id string
	ctx       context.Context
	tx        *sql.Tx
	changes   *[]string
}

// DB 始终绑定框架共享库，插件之间按名称隔离。
func (p *PluginNode) DB() Store {
	return Store{plugin: p, table: "plugin_data", scope: "global", ctx: context.Background()}
}

// CreateStore 在额外库创建标准键值表，可在每次 OnStart 时重复调用。
func (p *PluginNode) CreateStore(name string) (Store, error) {
	conn := p.Mydb()
	if conn == nil {
		return Store{}, errors.New("rosm: CreateStore requires an initialized SettingsDB")
	}
	if strings.TrimSpace(name) == "" || strings.ContainsRune(name, 0) {
		return Store{}, errors.New("rosm: invalid table name")
	}
	// SQLite 的表名不能作为占位参数传入。
	table := "\"" + strings.ReplaceAll(name, "\"", "\"\"") + "\""
	if _, err := conn.Exec("CREATE TABLE IF NOT EXISTS " + table + storeColumns); err != nil {
		return Store{}, err
	}
	// 同名自定义表不会被 IF NOT EXISTS 覆盖，提前检查列和复合主键。
	var columns string
	if err := conn.QueryRow(`SELECT group_concat(name || ':' || pk, ',') FROM pragma_table_info(?)`, name).Scan(&columns); err != nil {
		return Store{}, err
	}
	if columns != "plugin:1,scope:2,scope_key:3,key:4,value:0" {
		return Store{}, fmt.Errorf("rosm: incompatible store table %q", name)
	}
	s := p.DB()
	s.extra, s.table = conn, table
	return s, nil
}

func (s Store) connection() *sql.DB {
	if s.extra != nil {
		return s.extra
	}
	if s.plugin == nil {
		return nil
	}
	return s.plugin.storage.shared
}

func (s Store) WithContext(ctx context.Context) Store { s.ctx = ctx; return s }

func (s Store) scoped(scope string, k SessionKey) Store {
	s.scope = scope
	s.id = encodeKey(s.plugin.dbKey(k))
	return s
}

func (s Store) Room(c *Ctx) Store { return s.WithContext(c.Context()).scoped("room", c.RoomKey()) }
func (s Store) User(c *Ctx) Store { return s.WithContext(c.Context()).scoped("user", c.UserKey()) }
func (s Store) Session(c *Ctx) Store {
	return s.WithContext(c.Context()).scoped("session", c.SessionKey())
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s Store) executor() (executor, error) {
	if s.tx != nil {
		return s.tx, nil
	}
	conn := s.connection()
	if conn == nil {
		return nil, errors.New("rosm: database not initialized")
	}
	return conn, nil
}

// Get 读取 JSON 到指针。键不存在时返回 sql.ErrNoRows。
func (s Store) Get(key string, dst any) error {
	q, err := s.executor()
	if err != nil {
		return err
	}
	var data []byte
	err = q.QueryRowContext(s.ctx, "SELECT value FROM "+s.table+" WHERE plugin=? AND scope=? AND scope_key=? AND key=?", s.plugin.Name(), s.scope, s.id, key).Scan(&data)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("rosm: decode %s/%s: %w", s.plugin.Name(), key, err)
	}
	return nil
}

// Load 适合预填默认值的配置，缺失时保留原值，其他错误照常返回。
func (s Store) Load(key string, dst any) error {
	err := s.Get(key, dst)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func Get[T any](s Store, key string) (T, error) {
	var v T
	err := s.Get(key, &v)
	return v, err
}

// GetOr 在读取失败或键不存在时返回默认值。需要区分错误时使用 Get 或 Load。
func GetOr[T any](s Store, key string, fallback T) T {
	v, err := Get[T](s, key)
	if err != nil {
		return fallback
	}
	return v
}

func (s Store) Set(key string, v any) error {
	return s.set(key, v, nil)
}

func (s Store) set(key string, v any, before []byte) error {
	q, err := s.executor()
	if err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	res, err := q.ExecContext(s.ctx, `INSERT INTO `+s.table+`(plugin,scope,scope_key,key,value) VALUES(?,?,?,?,?)
 ON CONFLICT(plugin,scope,scope_key,key) DO UPDATE SET value=excluded.value WHERE value<>excluded.value`, s.plugin.Name(), s.scope, s.id, key, string(data))
	if err == nil {
		s.recordChange(res, "写入", key, before, data)
	}
	return err
}

func (s Store) Delete(key string) error {
	q, err := s.executor()
	if err != nil {
		return err
	}
	res, err := q.ExecContext(s.ctx, "DELETE FROM "+s.table+" WHERE plugin=? AND scope=? AND scope_key=? AND key=?", s.plugin.Name(), s.scope, s.id, key)
	if err == nil {
		s.recordChange(res, "删除", key, nil, nil)
	}
	return err
}

// 作用域派生的 Store 共用事务日志，提交前不对外输出。
func (s Store) recordChange(res sql.Result, action, key string, before, after []byte) {
	if !log.IsLevelEnabled(log.InfoLevel) {
		return
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return
	}
	scope := s.scope
	if s.id != "" {
		scope += " " + s.id
	}
	line := fmt.Sprintf("[数据库] 插件=%q 表=%q 作用域=%s %s键=%q", s.plugin.Name(), s.table, scope, action, key)
	if before != nil {
		if fields := changedFields(before, after); len(fields) > 0 {
			line += fmt.Sprintf(" 修改字段=%q", fields)
		}
	}
	if s.changes != nil {
		*s.changes = append(*s.changes, line)
	} else {
		log.Info(line)
	}
}

// Transaction 回调内只使用传入的 tx 及其派生作用域。返回错误或 panic 时回滚。
func (s Store) Transaction(fn func(tx Store) error) error {
	if s.tx != nil {
		return errors.New("rosm: nested transaction")
	}
	conn := s.connection()
	if conn == nil {
		return errors.New("rosm: database not initialized")
	}
	tx, err := conn.BeginTx(s.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	s.tx = tx
	s.changes = new([]string)
	if err = fn(s); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, line := range *s.changes {
		log.Info(line)
	}
	return nil
}

// Update 原子读取、修改并保存。不存在时从 T 的零值开始。
func Update[T any](s Store, key string, fn func(*T)) error {
	return UpdateE(s, key, func(v *T) error { fn(v); return nil })
}

// UpdateE 允许回调返回错误以放弃修改。在事务内直接复用该事务。
func UpdateE[T any](s Store, key string, fn func(*T) error) error {
	if s.tx == nil {
		return s.Transaction(func(tx Store) error { return UpdateE(tx, key, fn) })
	}
	var v T
	if err := s.Load(key, &v); err != nil {
		return err
	}
	var before []byte
	if log.IsLevelEnabled(log.InfoLevel) && reflect.TypeFor[T]().Kind() == reflect.Struct {
		before, _ = json.Marshal(v)
	}
	if err := fn(&v); err != nil {
		return err
	}
	return s.set(key, v, before)
}

func (s Store) Incr(key string, delta int64) (int64, error) {
	var result int64
	err := UpdateE(s, key, func(v *int64) error {
		if (delta > 0 && *v > math.MaxInt64-delta) || (delta < 0 && *v < math.MinInt64-delta) {
			return errors.New("rosm: integer overflow")
		}
		*v += delta
		result = *v
		return nil
	})
	if err != nil {
		return 0, err
	}
	return result, nil
}
