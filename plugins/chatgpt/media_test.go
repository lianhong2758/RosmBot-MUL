package chatgpt

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type uploadBot struct {
	rosm.Bot
	rosm.Binding
	prompt func(string)
}

func (*uploadBot) Card() *rosm.BotCard { return &rosm.BotCard{} }
func (b *uploadBot) BotSend(_ *rosm.Ctx, parts ...message.MessageSegment) rosm.H {
	b.prompt(parts[0].Data["text"])
	return rosm.H{"code": "0"}
}
func TestCollectUpload(t *testing.T) {
	for _, kind := range []string{"image", "file"} {
		t.Run(kind, func(t *testing.T) {
			b := new(uploadBot)
			b.BindEngine(rosm.NewEngine())
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			c := rosm.NewCtx(b, rosm.Event{GroupID: "room", User: rosm.User{ID: "me"}}).WithContext(ctx)
			cmd := "图片"
			eventType := "message"
			if kind == "file" {
				cmd = "文件"
				eventType = "notice"
			}
			b.prompt = func(s string) {
				if s != "请发送文件/图片继续" {
					t.Fatal(s)
				}
				send := func(room, user, typ string) {
					rosm.NewCtx(b, rosm.Event{Type: eventType, GroupID: room, User: rosm.User{ID: user}, Message: message.Message{message.Text("补充"), {Type: typ, Data: message.H{"url": "https://example.org/" + room + "/" + user}}}}).Dispatch()
				}
				send("other", "me", kind)
				send("room", "other", kind)
				send("room", "me", "text")
				send("room", "me", kind)
			}
			m, err := collectInput(c, cmd+"分析")
			if err != nil || m.Content != "分析\n补充" || len(m.Attachments) != 1 {
				t.Fatal(m, err)
			}
			p := m.Attachments[0]
			if p.Type != "input_"+kind || p.ImageURL+p.FileURL != "https://example.org/room/me" {
				t.Fatal(p)
			}
		})
	}
}

func TestMultimodalHistory(t *testing.T) {
	c := rosm.NewCtx(nil, rosm.Event{Text: "//描述[CQ:image,file=x]", Message: message.Message{
		message.Text("//描述"),
		{Type: "image", Data: message.H{"url": "https://example.org/x"}},
		{Type: "image", Data: message.H{"url": "https://example.org/y"}},
	}})
	q, err := collectInput(c, question(c))
	if err != nil || q.Content != "描述" || len(q.Attachments) != 2 {
		t.Fatal(q, err)
	}
	q.Attachments = append(q.Attachments, inputPart{Type: "input_file", FileURL: "https://example.org/z"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Input []json.RawMessage }
		var first struct {
			Role    string
			Content []map[string]string
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Input) == 0 || json.Unmarshal(body.Input[0], &first) != nil ||
			first.Role != "user" || len(first.Content) != 4 || first.Content[0]["text"] != "描述" ||
			first.Content[1]["image_url"] != "https://example.org/x" || first.Content[2]["image_url"] != "https://example.org/y" ||
			first.Content[3]["file_url"] != "https://example.org/z" {
			t.Error("unexpected input", first)
		}
		fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}]}`)
	}))
	defer server.Close()
	var s session
	for _, m := range []msg{q, text("user", "继续")} {
		if _, err := s.turn(t.Context(), config{ProxyURL: server.URL, Apikey: "test", ContextBytes: 4096}, nil, m, false); err != nil {
			t.Fatal(err)
		}
	}
}
