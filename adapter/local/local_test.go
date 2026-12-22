package local

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/adapter"
	"github.com/lianhong2758/RosmBot-MUL/message"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/test"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

var testConfig Config

func TestMain(main *testing.M) {
	plugin := rosm.Register(&rosm.PluginData{Name: "local-test"})
	plugin.OnRex(`^local-echo (.*)$`).Handle(func(ctx *rosm.Ctx) { ctx.Send(message.Reply(), message.Text(ctx.Arg(1))) })
	plugin.OnWord("local-master").SetRule(rosm.OnlyMaster()).Handle(func(ctx *rosm.Ctx) { ctx.Send(message.Text("master")) })
	plugin.OnWord("local-context").Handle(func(ctx *rosm.Ctx) {
		data, _ := json.Marshal(map[string]any{"user": ctx.User, "group": ctx.GroupID, "guild": ctx.GuildID, "at": ctx.IsAtMe, "admin": ctx.Bot.OnlyOverAdministrator(ctx), "owner": ctx.Bot.OnlyOverHost(ctx), "reply": ctx.Bot.OnlyReply(ctx), "segments": ctx.Message})
		ctx.Send(message.Text(string(data)))
	})
	if err := rosm.Default.Init(); err != nil {
		panic(err)
	}
	testConfig = DefaultConfig()
	testConfig.Address = "127.0.0.1:0"
	code := main.Run()
	if err := rosm.Default.Close(); err != nil {
		panic(err)
	}
	os.Exit(code)
}

func startBot(t *testing.T) *Service {
	t.Helper()
	bot, err := New(testConfig)
	if err != nil {
		t.Fatal(err)
	}
	if err := bot.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bot.Close() })
	return bot
}

func openEvents(t *testing.T, bot *Service, after string) <-chan packet {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, bot.URL()+"/api/events", nil)
	req.Header.Set("Last-Event-ID", after)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 {
		t.Fatal(response.Status)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	channel := make(chan packet, 40)
	go func() {
		defer close(channel)
		scanner := bufio.NewScanner(response.Body)
		scanner.Buffer(make([]byte, 4096), 1<<20)
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "data: ") {
				var event packet
				if json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &event) == nil {
					select {
					case channel <- event:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()
	return channel
}

func awaitEvent(t *testing.T, events <-chan packet, match func(packet) bool) packet {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			t.Fatal("timed out waiting for browser event")
			return packet{}
		case event, ok := <-events:
			if !ok {
				t.Fatal("event stream closed")
				return packet{}
			}
			if match(event) {
				return event
			}
		}
	}
}

func postMessage(t *testing.T, bot *Service, input Incoming) string {
	t.Helper()
	data, _ := json.Marshal(input)
	response, err := http.Post(bot.URL()+"/api/messages", "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("message rejected: %s %s", response.Status, body)
	}
	var result map[string]string
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result["id"]
}

func incoming(text string) Incoming {
	return Incoming{Text: text, UserID: "10000", UserName: "测试用户", GroupID: "local-room", Role: "member", AtMe: true}
}

func TestBrowserMessagePipeline(t *testing.T) {
	bot := startBot(t)
	if adapter.FindBoter(BotType, bot.card.BotID) != bot.Bot {
		t.Fatal("adapter not registered")
	}
	events := openEvents(t, bot, "")
	id := postMessage(t, bot, incoming("local-echo hello 浏览器"))
	response := awaitEvent(t, events, func(event packet) bool { return event.Kind == "message" && event.Message.Direction == "bot" })
	if response.Message.ReplyTo != id || response.Message.Segments[0].Type != "reply" || response.Message.Segments[1].Data["text"] != "hello 浏览器" {
		t.Fatalf("reply did not traverse plugin pipeline: %+v", response.Message)
	}
	awaitEvent(t, events, func(event packet) bool { return event.Kind == "done" && event.MessageID == id })
	if len(rosm.GetMessageIDFormMapCache(id)) != 1 {
		t.Fatal("message ID not recorded by framework")
	}
	// 重连游标之后仅重放尚未收到的事件。
	bot.BotSend(&rosm.Ctx{Event: rosm.Event{GroupID: "other-room"}}, message.Text("delayed"))
	reconnected := openEvents(t, bot, fmtSeq(response.Seq))
	event := awaitEvent(t, reconnected, func(event packet) bool { return event.Kind == "message" })
	if event.Message.Segments[0].Data["text"] != "delayed" || event.Message.GroupID != "other-room" {
		t.Fatal("asynchronous delivery or reconnect replay failed")
	}
}

func fmtSeq(sequence uint64) string { data, _ := json.Marshal(sequence); return string(data) }

func TestIdentityPermissionsAndContext(t *testing.T) {
	bot := startBot(t)
	events := openEvents(t, bot, "")
	input := incoming("local-master")
	input.UserID = "20000"
	id := postMessage(t, bot, input)
	// 不应有机器人回复，但仍应有消息处理完成事件。
	for {
		event := awaitEvent(t, events, func(packet) bool { return true })
		if event.Kind == "message" && event.Message.Direction == "bot" {
			t.Fatal("member passed master permission")
		}
		if event.Kind == "done" && event.MessageID == id {
			break
		}
	}
	postMessage(t, bot, incoming("local-master"))
	awaitEvent(t, events, func(event packet) bool { return event.Kind == "message" && event.Message.Direction == "bot" })
	input = incoming("local-context")
	input.UserID = "20000"
	input.Role = "owner"
	input.GroupID = "room-two"
	input.GuildID = "guild"
	input.ReplyTo = "previous-id"
	postMessage(t, bot, input)
	event := awaitEvent(t, events, func(event packet) bool { return event.Kind == "message" && event.Message.Direction == "bot" })
	var info map[string]any
	if err := json.Unmarshal([]byte(event.Message.Segments[0].Data["text"]), &info); err != nil {
		t.Fatal(err)
	}
	if info["group"] != "room-two" || info["guild"] != "guild" || info["at"] != true || info["admin"] != true || info["owner"] != true || info["reply"] != true || len(info["segments"].([]any)) != 1 {
		t.Fatalf("context mismatch: %v", info)
	}
	input = incoming("local-context")
	input.GroupID = "-20000"
	input.UserID = "20000"
	input.AtMe = false
	postMessage(t, bot, input)
	event = awaitEvent(t, events, func(event packet) bool { return event.Kind == "message" && event.Message.Direction == "bot" })
	if err := json.Unmarshal([]byte(event.Message.Segments[0].Data["text"]), &info); err != nil {
		t.Fatal(err)
	}
	if info["at"] != true {
		t.Fatal("private message was not directed to bot")
	}
}

func pngData(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestMediaAndWebAssets(t *testing.T) {
	bot := startBot(t)
	for _, path := range []string{"/", "/app.js", "/style.css", "/api/config", "/avatar.png"} {
		response, err := http.Get(bot.URL() + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != 200 || len(body) == 0 {
			t.Fatalf("web asset %s: %s", path, response.Status)
		}
	}
	events := openEvents(t, bot, "")
	data := pngData(t)
	input := incoming("local-context")
	input.Images = []string{"data:image/png;base64," + base64.StdEncoding.EncodeToString(data)}
	postMessage(t, bot, input)
	request := awaitEvent(t, events, func(event packet) bool { return event.Kind == "message" && event.Message.Direction == "user" })
	if len(request.Message.Segments) != 3 {
		t.Fatal("upload not preserved")
	}
	uri := request.Message.Segments[2].Data["url"]
	response, err := http.Get(uri)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if !bytes.Equal(data, got) {
		t.Fatal("uploaded media changed")
	}
	file := filepath.Join(t.TempDir(), "test.png")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := &rosm.Ctx{Event: rosm.Event{GroupID: "local-room"}}
	result := bot.BotSend(ctx, message.ImageByte(data), message.Image("file://"+filepath.ToSlash(file)))
	if result["code"] != "0" {
		t.Fatal(result)
	}
	output := awaitEvent(t, events, func(event packet) bool { return event.Kind == "message" && event.Message.ID == result["id"] })
	for _, segment := range output.Message.Segments {
		if !strings.HasPrefix(segment.Data["file"], "/media/") {
			t.Fatal("local filesystem source leaked to browser")
		}
	}
	if _, err := decodeImage("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg/>"))); err == nil {
		t.Fatal("active content accepted as image")
	}
	if _, err := bot.mediaURI("file://missing.png", "image"); err == nil {
		t.Fatal("missing file accepted")
	}
}

func TestHTTPValidationAndShutdown(t *testing.T) {
	bot := startBot(t)
	for _, test := range []struct {
		body, contentType, origin, host string
		status                          int
	}{
		{body: `{}`, contentType: "text/plain", status: 415},
		{body: `{}`, contentType: "application/json", status: 400},
		{body: `{}`, contentType: "application/json", origin: "https://other.example", status: 403},
		{body: `{}`, contentType: "application/json", host: "attacker.example:8080", status: 403},
	} {
		req, _ := http.NewRequest(http.MethodPost, bot.URL()+"/api/messages", strings.NewReader(test.body))
		req.Header.Set("Content-Type", test.contentType)
		req.Header.Set("Origin", test.origin)
		if test.host != "" {
			req.Host = test.host
		}
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != test.status {
			t.Fatalf("validation: got %d want %d", response.StatusCode, test.status)
		}
	}
	events := openEvents(t, bot, "")
	if err := bot.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("stream did not close")
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown left SSE connection open")
	}
	if err := bot.Close(); err != nil {
		t.Fatal("close not idempotent")
	}
	if adapter.FindBoter(BotType, bot.card.BotID) != nil {
		t.Fatal("closed bot remained registered")
	}
	if err := bot.Start(); err == nil {
		t.Fatal("closed bot restarted")
	}
	cfg := testConfig
	cfg.Address = "0.0.0.0:8080"
	if _, err := New(cfg); err == nil {
		t.Fatal("non-loopback listener allowed")
	}
}

func TestLocalWakeReply(t *testing.T) {
	bot := startBot(t)
	events := openEvents(t, bot, "")
	for _, at := range []bool{false, true} {
		input := incoming("雪儿")
		input.AtMe = at
		if at {
			input.Text = " "
		}
		id := postMessage(t, bot, input)
		response := awaitEvent(t, events, func(event packet) bool {
			return event.Kind == "message" && event.Message.Direction == "bot" && event.Message.ReplyTo == id
		})
		if !strings.HasSuffix(response.Message.Segments[0].Data["text"], "不在呢~") {
			t.Fatal("missing wake reply")
		}
	}
}
