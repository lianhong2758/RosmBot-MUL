package rosm

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/tool"
	log "github.com/sirupsen/logrus"
	_ "modernc.org/sqlite"
)

var PluginDB = Default.db

func (db *model) open(path string, r *Registry) error {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	conn.SetMaxOpenConns(1)
	db.sql = conn
	db.private = make(map[string]*sql.DB)
	for _, p := range r.ordered {
		if err := db.createTable(p); err != nil {
			db.close()
			return fmt.Errorf("rosm: create %s: %w", p.meta.Name, err)
		}
	}
	return nil
}

func (db *model) createTable(p *PluginNode) error {
	conn := db.sql
	if p.meta.SettingsDB != "" {
		if !filepath.IsLocal(p.meta.SettingsDB) {
			return fmt.Errorf("invalid settings path %q", p.meta.SettingsDB)
		}
		var err error
		conn, err = sql.Open("sqlite", filepath.Join(p.meta.DataFolder, p.meta.SettingsDB))
		if err != nil {
			return err
		}
		conn.SetMaxOpenConns(1)
		db.private[p.meta.Name] = conn
	}
	_, err := conn.Exec("CREATE TABLE IF NOT EXISTS " + pluginTable(p.meta.Name) + " (RoomKey TEXT PRIMARY KEY, Disabled BOOLEAN NOT NULL DEFAULT 0, TextValue TEXT NOT NULL DEFAULT '', IntValue INTEGER NOT NULL DEFAULT 0)")
	return err
}

func (db *model) close() error {
	err := db.sql.Close()
	for _, conn := range db.private {
		err = errors.Join(err, conn.Close())
	}
	return err
}

func (db *model) connection(plugin string) *sql.DB {
	if conn := db.private[plugin]; conn != nil {
		return conn
	}
	return db.sql
}

func pluginTable(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }
func newModel() *model               { return &model{} }

type model struct {
	sql     *sql.DB
	private map[string]*sql.DB
}

// 每个房间的插件开关和可选文本、整数配置。
type mode struct {
	RoomKey   string
	Disabled  bool // true 表示禁用插件
	TextValue string
	IntValue  int
}

func (db *model) upsert(plugin, room, column string, value any) error {
	_, err := db.connection(plugin).Exec("INSERT INTO "+pluginTable(plugin)+" (RoomKey, "+column+") VALUES (?, ?) ON CONFLICT(RoomKey) DO UPDATE SET "+column+" = excluded."+column, room, value)
	return err
}

func (db *model) Delete(plugin, room string) error {
	_, err := db.connection(plugin).Exec("DELETE FROM "+pluginTable(plugin)+" WHERE RoomKey = ?", room)
	return err
}

func (db *model) Find(plugin, room string) (m mode, err error) {
	err = db.connection(plugin).QueryRow("SELECT RoomKey, Disabled, TextValue, IntValue FROM "+pluginTable(plugin)+" WHERE RoomKey = ?", room).Scan(&m.RoomKey, &m.Disabled, &m.TextValue, &m.IntValue)
	return
}

func (db *model) InsertOff(plugin, room string, v bool) error {
	return db.upsert(plugin, room, "Disabled", v)
}

func (db *model) FindOff(plugin, room string) (bool, error) {
	m, err := db.Find(plugin, room)
	return m.Disabled, err
}

func (db *model) InsertString(plugin, room string, v string) error {
	return db.upsert(plugin, room, "TextValue", v)
}

func (db *model) FindString(plugin, room string) (string, error) {
	m, err := db.Find(plugin, room)
	return m.TextValue, err
}

func (db *model) InsertInt(plugin, room string, v int) error {
	return db.upsert(plugin, room, "IntValue", v)
}

func (db *model) FindInt(plugin, room string) (int, error) {
	m, err := db.Find(plugin, room)
	return m.IntValue, err
}

// 查询是否开启插件
func MatcherIsOn(m *Matcher) func(ctx *Ctx) bool {
	return func(ctx *Ctx) bool {
		off, err := ctx.engineOf().db.FindOff(m.PluginNode.meta.Name, tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID))
		log.Debugln("[db]PluginIsOn 插件:", m.PluginNode.meta.Name, "Disabled: ", off, "err: ", err)
		return (!off && err == nil) || (!m.PluginNode.meta.DefaultOff && err == sql.ErrNoRows)
	}
}

// 查询是否开启插件,传入Plugin
func PluginIsOn(PluginNode *PluginNode) func(ctx *Ctx) bool {
	return func(ctx *Ctx) bool {
		off, err := ctx.engineOf().db.FindOff(PluginNode.meta.Name, tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID))
		log.Debugln("[db]PluginIsOn 插件:", PluginNode.meta.Name, "Disabled: ", off, "err: ", err)
		return (!off && err == nil) || (!PluginNode.meta.DefaultOff && err == sql.ErrNoRows)
	}
}
