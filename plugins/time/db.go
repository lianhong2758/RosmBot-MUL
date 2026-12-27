package time

import (
	"crypto/sha256"
	"database/sql"

	log "github.com/sirupsen/logrus"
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

func (db *model) init(conn *sql.DB) error {
	db.sql = conn
	_, err := conn.Exec("CREATE TABLE IF NOT EXISTS time (Key TEXT PRIMARY KEY, RoomKey TEXT, Types TEXT, Word TEXT, Time TEXT, UserID TEXT, BotID TEXT)")
	return err
}

const columns = "Key, RoomKey, Types, Word, Time, UserID, BotID"

func (db *model) Insert(m *mode) error {
	res, err := db.sql.Exec(`INSERT INTO time (`+columns+`) VALUES (?, ?, ?, ?, ?, ?, ?)
 ON CONFLICT(Key) DO UPDATE SET (RoomKey,Types,Word,Time,UserID,BotID) =
 (excluded.RoomKey,excluded.Types,excluded.Word,excluded.Time,excluded.UserID,excluded.BotID)
 WHERE (RoomKey,Types,Word,Time,UserID,BotID) IS NOT
 (excluded.RoomKey,excluded.Types,excluded.Word,excluded.Time,excluded.UserID,excluded.BotID)`, m.Key, m.RoomKey, m.Types, m.Word, m.Time, m.UserID, m.BotID)
	if err == nil {
		logTaskChange(res, "写入", m.Key)
	}
	return err
}

func (db *model) Delete(key string) error {
	res, err := db.sql.Exec("DELETE FROM time WHERE Key = ?", key)
	if err == nil {
		logTaskChange(res, "删除", key)
	}
	return err
}

// 任务键包含完整指令，日志仅使用短摘要关联同一任务。
func logTaskChange(res sql.Result, action, key string) {
	if n, _ := res.RowsAffected(); n > 0 {
		id := sha256.Sum256([]byte(key))
		log.Infof("[数据库] 插件=time 表=time %s任务=%x", action, id[:6])
	}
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
