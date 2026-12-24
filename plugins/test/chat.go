package test

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	en := rosm.Register(rosm.Plugin{
		Name:        "@回复",
		Description: "单独提及机器人时，收到一句简短回应",
		Help:        "- @机器人",
	})
	// 单独唤醒不依赖命令前缀，也不应拦截图片等非文本消息。
	onlyWake := func(ctx *rosm.Ctx) bool {
		return ctx.Text == "" && len(ctx.Message) == 0 && !ctx.HasAt()
	}
	en.OnMessage().AtMe().Guard(onlyWake).Handle(func(ctx *rosm.Ctx) {
		ctx.Send(message.Text(rosm.GetRandBotName(), "不在呢~"))
	})
}
