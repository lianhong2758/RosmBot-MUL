package rosm

import (
	"reflect"
	"testing"
)

func TestUsageVariants(t *testing.T) {
	m := new(Matcher).Usage("// <内容>", "//reset").Description("与 AI 对话").UsageFor(Master, "//工具")
	p := &PluginNode{matchers: []*Matcher{m, new(Matcher).Usage("设置").Require(Master)}}
	want := []CommandInfo{
		{Usage: "// <内容>", Description: "与 AI 对话"},
		{Usage: "设置", Permission: Master},
		{Usage: "//reset"},
		{Usage: "//工具", Permission: Master},
	}
	if got := p.Commands(); !reflect.DeepEqual(got, want) {
		t.Fatalf("commands = %#v", got)
	}
	m.Require(Administrator)
	if got := p.Commands(); got[2].Permission != Administrator || got[3].Permission != Master {
		t.Fatalf("permissions = %#v", got)
	}
	m.Hidden()
	if got := p.Commands(); len(got) != 1 || got[0].Usage != "设置" {
		t.Fatalf("hidden commands = %#v", got)
	}
}
