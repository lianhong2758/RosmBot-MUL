package qq

import (
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"testing"
)

func TestGuildMentions(t *testing.T) {
	raw := &RawGuildMessage{Content: "<@!bot> 复读<@b><@!a><@b><@unknown>", Mentions: []Mention{{ID: "a"}, {ID: "bot"}, {ID: "b"}}}
	msg, atme := guildMessage(raw, "bot")
	text, ids := rosm.MatchText(msg, nil)
	if !atme || text != "复读[at][at][at]<@unknown>" || len(ids) != 3 || ids[0] != "b" || ids[1] != "a" || ids[2] != "b" {
		t.Fatal(text, ids)
	}
}
