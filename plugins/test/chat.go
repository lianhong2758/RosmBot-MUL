package test

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	en := rosm.Register(&rosm.PluginData{
		Name: "@回复",
		Help: "- @机器人",
	})
	// 单独唤醒不依赖命令前缀，也不应拦截图片等非文本消息。
	onlyWake := func(ctx *rosm.Ctx) bool {
		return ctx.Text == "" && len(ctx.Message) == 0 && !ctx.HasAt()
	}
	en.OnMessage().SetRule(rosm.OnlyAtMe(), onlyWake).Handle(func(ctx *rosm.Ctx) {
		ctx.Send(message.Text(rosm.GetRandBotName(), "不在呢~"))
	})
}
