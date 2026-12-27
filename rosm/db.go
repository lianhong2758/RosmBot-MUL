package rosm

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS plugin_switch (
 plugin TEXT NOT NULL, room_key TEXT NOT NULL, enabled INTEGER NOT NULL,
 PRIMARY KEY(plugin,room_key)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS plugin_data (
 plugin TEXT NOT NULL, scope TEXT NOT NULL, scope_key TEXT NOT NULL,
 key TEXT NOT NULL, value TEXT NOT NULL,
 PRIMARY KEY(plugin,scope,scope_key,key)
) WITHOUT ROWID;
`

// 插件共享连接时仍有独立的开关和业务键空间。
type pluginStorage struct {
	conn          *sql.DB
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
	for _, p := range e.Registry.ordered {
		file := filepath.Join(e.ResponsePlugin().Folder(), "settings.db")
		if name := p.meta.SettingsDB; name != "" {
			if !filepath.IsLocal(name) {
				return fmt.Errorf("invalid settings path %q", name)
			}
			file = filepath.Join(p.Folder(), name)
		}
		conn := e.databases[file]
		if conn == nil {
			// 在读改写事务开始时取得写锁。
			conn, err = sql.Open("sqlite", file+"?_txlock=immediate&_pragma=busy_timeout(5000)")
			if err != nil {
				return err
			}
			conn.SetMaxOpenConns(1)
			e.databases[file] = conn
			if _, err = conn.Exec(schema); err != nil {
				return fmt.Errorf("rosm: schema %s: %w", file, err)
			}
		}
		p.storage.conn = conn
		p.storage.separateByBot = config.DBSeparateByBot
		if err = p.loadSwitches(); err != nil {
			return fmt.Errorf("rosm: load switches %s: %w", p.Name(), err)
		}
	}
	return nil
}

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
	rows, err := p.storage.conn.Query("SELECT room_key,enabled FROM plugin_switch WHERE plugin=?", p.Name())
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
	if p == nil || p.storage.conn == nil {
		return fmt.Errorf("rosm: plugin %q not initialized", name)
	}
	room := p.dbKey(ctx.RoomKey())
	p.storage.writeMu.Lock()
	defer p.storage.writeMu.Unlock()
	_, err := p.storage.conn.ExecContext(ctx.Context(), `INSERT INTO plugin_switch(plugin,room_key,enabled) VALUES(?,?,?)
 ON CONFLICT(plugin,room_key) DO UPDATE SET enabled=excluded.enabled`, name, encodeKey(room), enabled)
	if err == nil {
		p.storage.switches.Store(room, enabled)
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
