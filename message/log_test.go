package message

import "testing"

func TestLogString(t *testing.T) {
	msg := Message{Text("你好\n"), AT("12"), Image("base64://secret"), {Type: "unknown", Data: H{"text": "hidden"}}}
	if got := msg.LogString(100); got != "你好 @12[图片][消息段]" {
		t.Fatal(got)
	}
	if got := msg.LogString(2); got != "你好…" {
		t.Fatal(got)
	}
}
