package chatgpt

import (
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func TestRoomSettings(t *testing.T) {
	t.Chdir(t.TempDir())
	previous := db
	defer func() { db = previous }()
	e := rosm.NewEngine()
	defer e.Close()
	db = e.Registry.Register(rosm.Plugin{Name: plugin}).DB()
	if err := e.Init(); err != nil {
		t.Fatal(err)
	}
	c := rosm.NewCtx(nil, rosm.Event{GroupID: "test"})
	manage(c, "添加预设", "p prompt")
	manage(c, "设置预设", "p")
	if got := manage(c, "设置模型", "new high"); got != "本房间模型已设置为 new (high)" {
		t.Fatal(got)
	}

	conf, prompt, err := snapshot(c)
	if err != nil || conf.Mode != "new" || prompt != "prompt" {
		t.Fatal(conf.Mode, prompt, err)
	}
	if got := manage(c, "删除预设", "p"); got != "已删除预设 p" {
		t.Fatal(got)
	}
	manage(c, "添加预设", "p different")
	_, prompt, err = snapshot(c)
	if err != nil || prompt != "" {
		t.Fatal("stale binding", prompt, err)
	}
	if got := manage(c, "设置预设", "p"); got != "本房间预设已设置为 p" {
		t.Fatal(got)
	}
	conf, prompt, err = snapshot(c)
	if err != nil || conf.Mode != "new" || prompt != "different" {
		t.Fatal(conf.Mode, prompt, err)
	}
}
