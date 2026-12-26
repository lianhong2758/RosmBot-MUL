package rosm

import (
	"slices"
	"testing"
)

func TestSuggestionsWithUsageVariants(t *testing.T) {
	r := NewRegistry()
	p := r.Register(Plugin{Name: "测试"})
	p.bypass = true
	handle := func(*Ctx) {}
	p.OnCommand("查看模型", "模型列表").Usage("<名称>").Description("查看").UsageFor(Master, "重置模型").Description("重置").Handle(handle)
	p.OnCommand("设置权限").Require(Master).UsageFor(Owner, "<成员>").Handle(handle)
	p.OnWord("隐藏命令").Hidden().Handle(handle)
	p.OnWord("帮助菜单").Handle(handle)
	p.OnRex("^渲染消息").Suggest("渲染消息").Usage("<内容>").Handle(handle)
	if err := r.build([]string{"/", ""}); err != nil {
		t.Fatal(err)
	}
	_ = p.Commands()
	for input, want := range map[string][]string{
		"/查看模": {"/查看模型"}, "查看型模 参数": {"查看模型"}, "/模型列标": {"/模型列表"},
		"帮助菜": {"帮助菜单"}, "渲染消": {"渲染消息"}, "/查看模型": nil,
		"/设置权": nil, "/隐藏命": nil, "/重置模": nil, "//查看模": nil,
	} {
		ctx := &Ctx{Event: Event{Text: input, IsPrivate: true}}
		if got := r.suggest(ctx); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", input, got, want)
		}
	}
}
