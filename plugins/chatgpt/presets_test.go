package chatgpt

import (
	"strings"
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func TestPresetContent(t *testing.T) {
	for _, tc := range []struct{ command, args, want string }{
		{"添加预设", " 助手  第一行  正文\n  第二行  ", "第一行  正文\n  第二行  "},
		{"/添加预设", "\t助手\n助手  hello", "助手  hello"},
		{"添加预设", " 助手", ""},
		{"添加预设", "", ""},
	} {
		c := &rosm.Ctx{}
		c.Keyword = tc.command
		c.Text = tc.command + tc.args
		c.Match = append([]string{c.Text}, strings.Fields(tc.args)...)
		if got := presetContent(c); got != tc.want {
			t.Errorf("%q: got %q want %q", c.Text, got, tc.want)
		}
	}
}
