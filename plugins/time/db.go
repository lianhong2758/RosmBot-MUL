package time

import (
	"database/sql"
	log "github.com/sirupsen/logrus"
	_ "modernc.org/sqlite"
)

var TimeDB = &model{}

type model struct{ sql *sql.DB }
type mode struct {
	Key     string // commandKey 生成的任务标识
	RoomKey string // 由 tool.EncodeRoomKey 编码的群组和频道标识
	Types   string //平台
	Word    string //记录的指令
	Time    string //定时
	UserID  string //记录者ID
	BotID   string //优先匹配的botid
}

func initDB(path string) error { return TimeDB.open(path) }
func (db *model) open(path string) error {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	conn.SetMaxOpenConns(1)
	if _, err = conn.Exec("CREATE TABLE IF NOT EXISTS time (Key TEXT PRIMARY KEY, RoomKey TEXT, Types TEXT, Word TEXT, Time TEXT, UserID TEXT, BotID TEXT)"); err != nil {
		conn.Close()
		return err
	}
	// 旧版本使用 String1 保存房间标识。
	var legacy bool
	err = conn.QueryRow("SELECT EXISTS (SELECT 1 FROM pragma_table_info('time') WHERE name = 'String1')").Scan(&legacy)
	if err == nil && legacy {
		_, err = conn.Exec("ALTER TABLE time RENAME COLUMN String1 TO RoomKey")
	}
	if err != nil {
		conn.Close()
		return err
	}
	db.sql = conn
	return nil
}

const columns = "Key, RoomKey, Types, Word, Time, UserID, BotID"

func (db *model) Insert(m *mode) error {
	_, err := db.sql.Exec("INSERT OR REPLACE INTO time ("+columns+") VALUES (?, ?, ?, ?, ?, ?, ?)", m.Key, m.RoomKey, m.Types, m.Word, m.Time, m.UserID, m.BotID)
	return err
}

func (db *model) Delete(key string) error {
	_, err := db.sql.Exec("DELETE FROM time WHERE Key = ?", key)
	return err
}

func (m *mode) scan(row interface{ Scan(...any) error }) error {
	return row.Scan(&m.Key, &m.RoomKey, &m.Types, &m.Word, &m.Time, &m.UserID, &m.BotID)
}

func (db *model) Find(key string) (*mode, error) {
	m := new(mode)
	return m, m.scan(db.sql.QueryRow("SELECT "+columns+" FROM time WHERE Key = ?", key))
}

func (db *model) Range(f func(int, *mode) bool) {
	rows, err := db.sql.Query("SELECT " + columns + " FROM time")
	if err != nil {
		log.Warn(err)
		return
	}
	defer rows.Close()
	var tasks []mode
	for rows.Next() {
		var m mode
		if err := m.scan(rows); err != nil {
			log.Error(err)
			return
		}
		tasks = append(tasks, m)
	}
	if err := rows.Err(); err != nil {
		log.Error(err)
		return
	}
	// 释放单连接后再调用回调，允许回调操作数据库。
	for i := range tasks {
		if !f(i, &tasks[i]) {
			return
		}
	}
}
