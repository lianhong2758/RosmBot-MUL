package echo

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type renderConfig struct {
	Font  string
	Width int
}

func init() {
	defaults := renderConfig{Font: MaokenFontFile, Width: 850}
	render := defaults
	en := rosm.Register(rosm.Plugin{
		Name:        "复读",
		Description: "复读消息，或将 Markdown 排版成图片",
		Config:      &render,
		DataFolder:  "echo",
	})
	registerFunctions(&render, en.Folder())
	en.OnStart(func() error {
		if render.Width <= 0 {
			render.Width = defaults.Width
		}
		if render.Font == "" {
			render.Font = defaults.Font
		}
		return nil
	})
	en.OnRex(`^复读([\s\S]*)`).Require(rosm.Master).Suggest("复读").Usage("<消息>").Handle(func(ctx *rosm.Ctx) {
		segments := ctx.AtSegments(ctx.Arg(1))
		// 复读不触发全体通知。
		for i, seg := range segments {
			if seg.Type == "at" && seg.AtId() == "all" {
				segments[i] = message.Text("@全体成员")
			}
		}
		ctx.Send(segments...)
	})
	en.OnRex("^复纯(.*)").NoAt().Handle(func(ctx *rosm.Ctx) {
		ctx.Send(message.Image("url://" + ctx.Arg(1)))
	})
	en.OnRex(`^解析([\s\S]*)$`).NoAt().Handle(func(ctx *rosm.Ctx) {
		m := ctx.SendCustom(ctx.Arg(1))
		if m["code"] != "0" {
			ctx.Send(message.Text("发送失败: ", m["state"]))
		}
	})
	en.OnRex(`^用markdown渲染([\s\S]+)$`).Suggest("用markdown渲染").Usage("<正文>").Handle(func(ctx *rosm.Ctx) {
		md := ctx.AtText(ctx.Arg(1))
		if !ctx.SendMarkdownImage(md) {
			ctx.Send(message.Text(md))
		}
	})
}
