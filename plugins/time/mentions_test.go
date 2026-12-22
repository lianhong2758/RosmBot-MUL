package time

import (
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
	"testing"
)

func TestStoredMentions(t *testing.T) {
	ctx := rosm.NewCtx(nil, rosm.Event{GroupID: "room"})
	word := "复读[at][at]"
	key := commandKey(ctx, word, []string{"123", "456"})
	if key == commandKey(ctx, word, []string{"456", "123"}) {
		t.Fatal("target collision")
	}
	restored := new(rosm.Ctx)
	restoreCommand(restored, mode{Key: key, Word: word})
	if restored.At(0) != "123" || restored.At(1) != "456" || len(restored.Message) != 3 || restored.Message[1].AtId() != "123" {
		t.Fatal(restored.Message)
	}
	if commandKey(ctx, "old", nil) != tool.MergePadString("room", "")+"old" {
		t.Fatal("legacy key changed")
	}
}
