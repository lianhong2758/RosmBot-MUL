package tools

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

func TestSendMedia(t *testing.T) {
	dir := t.TempDir()
	reg, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"报告.txt": []byte("hello"), "chart.png": buf.Bytes(), "large": make([]byte, (8<<20)+1)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var sent message.Message
	success := true
	ctx := WithSender(t.Context(), func(_ context.Context, p message.MessageSegment) bool { sent = append(sent, p); return success })
	const file = `{"kind":"file","file_path":"报告.txt"}`
	const pic = `{"kind":"image","file_path":"chart.png"}`
	allow := func(_ context.Context, detail string) error {
		if !strings.Contains(detail, "当前会话") {
			t.Error(detail)
		}
		return nil
	}
	reject := errors.New("拒绝")
	if _, err := reg.Execute(ctx, "SendMedia", file, func(context.Context, string) error { return reject }); !errors.Is(err, reject) {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"kind":"file","file_path":"../outside"}`,
		`{"kind":"image","file_path":"报告.txt"}`,
		`{"kind":"file","file_path":"large"}`,
		`{"kind":"text","file_path":"chart.png"}`,
	} {
		_, _ = reg.Execute(ctx, "SendMedia", bad, allow)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	_, _ = reg.Execute(stopped, "SendMedia", file, allow)
	if len(sent) != 0 {
		t.Fatal("unexpected delivery")
	}
	for _, args := range []string{file, pic} {
		out, err := reg.Execute(ctx, "SendMedia", args, allow)
		if err != nil || !strings.Contains(out, "已发送到当前会话") {
			t.Fatal(out, err)
		}
	}
	if !reflect.DeepEqual(sent, message.Message{message.FileByte("报告.txt", []byte("hello")), message.ImageByte(buf.Bytes())}) {
		t.Fatal(sent)
	}
	success = false
	out, err := reg.Execute(ctx, "SendMedia", file, allow)
	if err != nil || !strings.Contains(out, "未确认") || len(sent) != 3 {
		t.Fatal(out, err)
	}
}
