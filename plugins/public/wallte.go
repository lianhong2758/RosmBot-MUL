// Package walle 提供由 rosm.CallFunc 调用的钱包、字体和绘图功能。
package walle

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	floatSQL "github.com/FloatTech/sqlite"
)

type storage struct {
	sync.RWMutex
	db *floatSQL.Sqlite
}

type wallet struct {
	UID   string
	Money int
}

var swdb = &storage{db: &floatSQL.Sqlite{DBPath: "data/wallet/wallet.db"}}

func init() {
	if err := os.MkdirAll("data/wallet", 0755); err != nil {
		panic(err)
	}
	if err := swdb.db.Open(24 * time.Hour); err != nil {
		panic(err)
	}
	if err := swdb.db.Create("storage", &wallet{}); err != nil {
		panic(err)
	}
}

func getWalletOf(uid string) (int, error) {
	swdb.RLock()
	defer swdb.RUnlock()
	var money int
	err := swdb.db.DB.QueryRow("SELECT Money FROM storage WHERE UID = ?", uid).Scan(&money)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return money, err
}

func addWalletOf(uid string, delta int) error {
	swdb.Lock()
	defer swdb.Unlock()
	_, err := swdb.db.DB.Exec(`INSERT INTO storage (UID, Money) VALUES (?, ?)
        ON CONFLICT(UID) DO UPDATE SET Money = storage.Money + excluded.Money`, uid, delta)
	return err
}

func getGroupWalletOf(uids []string, descending bool) ([]map[string]any, error) {
	swdb.RLock()
	defer swdb.RUnlock()
	order := "ASC"
	if descending {
		order = "DESC"
	}
	args := make([]any, len(uids))
	for i, uid := range uids {
		args[i] = uid
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(uids)), ",")
	rows, err := swdb.db.DB.Query("SELECT UID, Money FROM storage WHERE UID IN ("+placeholders+") ORDER BY Money "+order+", UID ASC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	wallets := make([]map[string]any, 0)
	for rows.Next() {
		var w wallet
		if err := rows.Scan(&w.UID, &w.Money); err != nil {
			return nil, err
		}
		wallets = append(wallets, map[string]any{"uid": w.UID, "money": w.Money})
	}
	return wallets, rows.Err()
}
