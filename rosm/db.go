package rosm

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	log "github.com/sirupsen/logrus"
	_ "modernc.org/sqlite"
)

const switchSchema = `
CREATE TABLE IF NOT EXISTS plugin_switch (
 plugin TEXT NOT NULL, room_key TEXT NOT NULL, enabled INTEGER NOT NULL,
 PRIMARY KEY(plugin,room_key)
) WITHOUT ROWID;
`

const storeColumns = ` (
 plugin TEXT NOT NULL, scope TEXT NOT NULL, scope_key TEXT NOT NULL,
 key TEXT NOT NULL, value TEXT NOT NULL,
 PRIMARY KEY(plugin,scope,scope_key,key)
) WITHOUT ROWID;
`

// 插件共享连接时仍有独立的开关和业务键空间。
type pluginStorage struct {
	shared, extra *sql.DB
	separateByBot bool
	switches      sync.Map // SessionKey -> bool，只缓存显式设置
	writeMu       sync.Mutex
}

func (e *Engine) openDatabases() (err error) {
	e.databases = make(map[string]*sql.DB)
	defer func() {
		if err != nil {
			err = errors.Join(err, e.closeDatabases())
		}
	}()
	shared, err := e.openSQLite(filepath.Join(e.ResponsePlugin().Folder(), "settings.db"))
	if err != nil {
		return err
	}
	if _, err = shared.Exec(switchSchema + "CREATE TABLE IF NOT EXISTS plugin_data" + storeColumns); err != nil {
		return err
	}
	for _, p := range e.Registry.ordered {
		p.storage.shared = shared
		if name := p.meta.SettingsDB; name != "" {
			if !filepath.IsLocal(name) || strings.ContainsAny(filepath.Join(p.Folder(), name), "?#") {
				return fmt.Errorf("invalid settings path %q", name)
			}
			p.storage.extra, err = e.openSQLite(filepath.Join(p.Folder(), name))
			if err != nil {
				return fmt.Errorf("rosm: open %s: %w", p.Name(), err)
			}
		}
		p.storage.separateByBot = config.DBSeparateByBot
		if err = p.loadSwitches(); err != nil {
			return fmt.Errorf("rosm: load switches %s: %w", p.Name(), err)
		}
	}
	return nil
}

// 每个文件由引擎统一管理，额外库由插件决定表结构。
func (e *Engine) openSQLite(file string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return nil, err
	}
	conn, err := sql.Open("sqlite", file+"?_txlock=immediate&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	defer func() {
		if e.databases[file] != conn {
			conn.Close()
		}
	}()
	conn.SetMaxOpenConns(1)
	// sql.Open 延迟连接，主动打开空库并验证真实文件没有与其他库重合。
	if err = conn.Ping(); err != nil {
		return nil, err
	}
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	for path := range e.databases {
		other, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if os.SameFile(info, other) {
			return nil, fmt.Errorf("rosm: database already in use: %s", file)
		}
	}
	e.databases[file] = conn
	return conn, nil
}

// Mydb 返回 SettingsDB 指定的额外连接。OnStart 起可用，未配置时返回 nil，由引擎关闭。
func (p *PluginNode) Mydb() *sql.DB { return p.storage.extra }

func (e *Engine) closeDatabases() error {
	var err error
	for _, conn := range e.databases {
		err = errors.Join(err, conn.Close())
	}
	return err
}

func (p *PluginNode) dbKey(k SessionKey) SessionKey {
	if !p.storage.separateByBot {
		k.BotID = ""
	}
	return k
}

func encodeKey(k SessionKey) string {
	b, _ := json.Marshal(k)
	return string(b)
}

func (p *PluginNode) loadSwitches() error {
	rows, err := p.storage.shared.Query("SELECT room_key,enabled FROM plugin_switch WHERE plugin=?", p.Name())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key []byte
		var room SessionKey
		var enabled bool
		if err := rows.Scan(&key, &enabled); err != nil {
			return err
		}
		if err := json.Unmarshal(key, &room); err != nil {
			return err
		}
		p.storage.switches.Store(room, enabled)
	}
	return rows.Err()
}

// SetPluginEnabled 写入成功后立即更新当前房间的缓存。
func (ctx *Ctx) SetPluginEnabled(name string, enabled bool) error {
	p := ctx.engineOf().Registry.plugins[name]
	if p == nil || p.storage.shared == nil {
		return fmt.Errorf("rosm: plugin %q not initialized", name)
	}
	room := p.dbKey(ctx.RoomKey())
	p.storage.writeMu.Lock()
	defer p.storage.writeMu.Unlock()
	res, err := p.storage.shared.ExecContext(ctx.Context(), `INSERT INTO plugin_switch(plugin,room_key,enabled) VALUES(?,?,?)
 ON CONFLICT(plugin,room_key) DO UPDATE SET enabled=excluded.enabled WHERE enabled<>excluded.enabled`, name, encodeKey(room), enabled)
	if err == nil {
		p.storage.switches.Store(room, enabled)
		if n, _ := res.RowsAffected(); n > 0 {
			log.Infof("[数据库] 插件=%q 表=plugin_switch 房间=%s enabled=%t", name, encodeKey(room), enabled)
		}
	}
	return err
}

func MatcherIsOn(m *Matcher) Rule { return PluginIsOn(m.PluginNode) }

func PluginIsOn(p *PluginNode) Rule {
	return func(ctx *Ctx) bool {
		if v, ok := p.storage.switches.Load(p.dbKey(ctx.RoomKey())); ok {
			return v.(bool)
		}
		return !p.meta.DefaultOff
	}
}
