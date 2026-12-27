package ob11

import (
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func TestMediaEvents(t *testing.T) {
	b := new(Bot)
	e, ok := b.convertEvent(&Event{PostType: "message", MessageType: "group", GroupID: 1, UserID: 2, NativeMessage: []byte(`"//问题[CQ:image,file=x,url=https://example.org/a]"`)})
	images, err := rosm.NewCtx(b, e).GetImages()
	if !ok || err != nil || len(images) != 1 || images[0] != "https://example.org/a" {
		t.Fatal(images, err)
	}
	for _, kind := range []string{rosm.UpFile, "offline_file"} {
		n, ok := b.convertEvent(&Event{PostType: "notice", NoticeType: kind, GroupID: 1, UserID: 2, File: &File{ID: "x", URL: "https://example.org/b"}})
		files, err := rosm.NewCtx(b, n).GetFiles()
		if !ok || err != nil || len(files) != 1 || files[0] != "https://example.org/b" || n.IsPrivate != (kind == "offline_file") {
			t.Fatal(n, err)
		}
	}
}
