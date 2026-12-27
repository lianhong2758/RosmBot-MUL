package time

import (
	"bytes"
	"database/sql"
	log "github.com/sirupsen/logrus"
	"strings"
	"testing"
)

func TestTaskChangeLog(t *testing.T) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var db model
	if err = db.init(conn); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	defer log.SetOutput(log.StandardLogger().Out)
	log.SetOutput(&out)
	m := &mode{Key: "secret", Word: "secret"}
	for _, v := range []string{"1", "1", "2"} {
		m.Time = v
		if err = db.Insert(m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Find(m.Key); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = db.Delete(m.Key); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Count(out.String(), "[数据库]") != 3 || strings.Contains(out.String(), "secret") {
		t.Fatal(out.String())
	}
}
