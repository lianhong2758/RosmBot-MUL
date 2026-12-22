package qq

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	_ "github.com/lianhong2758/RosmBot-MUL/plugins/echo"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/test"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// 从平台事件经过真实的 @回复 插件，到模拟的 QQ 发送接口。
func TestWakeReply(t *testing.T) {
	t.Chdir(t.TempDir())
	plugin := rosm.GetPlugins()["@回复"]
	if plugin == nil {
		t.Fatal("missing @回复 plugin")
	}
	// 插件注册在默认引擎，测试使用该引擎的完整匹配索引。
	app := rosm.Default
	if err := app.Init(); err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	received := make(chan H, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			fmt.Fprint(w, `{"access_token":"mock","expires_in":7200}`)
		case "/v2/groups/g/messages":
			var body H
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			received <- body
			fmt.Fprint(w, `{"id":"sent"}`)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	bot := testBot()
	bot.api.base = srv.URL
	bot.Master = []string{"owner"}
	for _, tc := range []struct {
		text         string
		image, reply bool
	}{{" ", false, true}, {" 雪儿", false, true}, {"　梦雪 ", false, true}, {" 复读hello", false, false}, {" ", true, false}} {
		d := H{"id": "msg", "group_openid": "g", "author": H{"member_openid": "member"}, "content": tc.text}
		if tc.image {
			d["attachments"] = []H{{"content_type": "image/png"}}
		}
		raw, _ := json.Marshal(d)
		ctx := bot.event(&WebsocketPayload{T: "GROUP_AT_MESSAGE_CREATE", D: raw}, "bot")
		if ctx == nil || ctx.IsMaster() {
			t.Fatal("invalid event or permission")
		}
		ctx.Dispatch()
		select {
		case body := <-received:
			if !tc.reply || body["msg_id"] != "msg" || body["msg_type"] != float64(0) || !strings.HasSuffix(fmt.Sprint(body["content"]), "不在呢~") {
				t.Errorf("%q: unexpected reply %v", tc.text, body)
			}
		default:
			if tc.reply {
				t.Errorf("%q: missing reply", tc.text)
			}
		}
	}
	owner := bot.event(&WebsocketPayload{T: "GROUP_AT_MESSAGE_CREATE", D: json.RawMessage(`{"id":"echo","group_openid":"g","author":{"member_openid":"owner"},"content":" 复读hello"}`)}, "bot")
	if owner == nil || !owner.IsMaster() {
		t.Fatal("configured owner denied")
	}
	owner.Dispatch()
	select {
	case body := <-received:
		if body["content"] != "hello" || body["msg_id"] != "echo" {
			t.Error(body)
		}
	default:
		t.Fatal("missing owner echo")
	}
}
