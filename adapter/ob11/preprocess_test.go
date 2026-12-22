package ob11

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func TestMentionPreprocessing(t *testing.T) {
	cfg := rosm.GetRosmConfig()
	old := cfg.BotName
	cfg.BotName = []string{"雪", "雪儿"}
	defer func() { cfg.BotName = old }()
	cases := []struct {
		name, raw, text string
		atMe            bool
		ids             []string
		reply           string
	}{
		{"prefix", `"[CQ:at,qq=42] 禁言 [CQ:at,qq=7] 60"`, "禁言 [at] 60", true, []string{"7"}, ""},
		{"array", `[{"type":"reply","data":{"id":"8"}},{"type":"at","data":{"qq":42}},{"type":"text","data":{"text":"　禁言 "}},{"type":"at","data":{"qq":"7"}},{"type":"text","data":{"text":" 60"}}]`, "禁言 [at] 60", true, []string{"7"}, "8"},
		{"nickname", `" 雪儿  查 [CQ:at,qq=42]"`, "查 [at]", true, []string{"42"}, ""},
		{"middle", `"查[CQ:at,qq=42]"`, "查[at]", false, []string{"42"}, ""},
		{"other first", `"[CQ:at,qq=7][CQ:at,qq=42]"`, "[at][at]", false, []string{"7", "42"}, ""},
		{"repeat", `"[CQ:at,qq=42][CQ:at,qq=42][CQ:at,qq=7][CQ:at,qq=7]"`, "[at][at][at]", true, []string{"42", "7", "7"}, ""},
		{"all", `"[CQ:at,qq=all]"`, "[at]", false, []string{"all"}, ""},
		{"only", `" [CQ:at,qq=42]  "`, "", true, nil, ""},
		{"media", `"[CQ:image,file=a][CQ:at,qq=42]"`, "[CQ:image,file=a][at]", false, []string{"42"}, ""},
		{"literal", `"[at][CQ:at,qq=7]"`, "&#91;at&#93;[at]", false, []string{"7"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := Event{SelfID: 42, NativeMessage: json.RawMessage(tc.raw)}
			text := new(Config).preprocessMessageEvent(&e)
			if text != tc.text || e.IsToMe != tc.atMe || !slices.Equal(e.AtList, tc.ids) || e.ReplyMessageID != tc.reply {
				t.Fatalf("text=%q atMe=%t ids=%v reply=%q", text, e.IsToMe, e.AtList, e.ReplyMessageID)
			}
		})
	}
}
