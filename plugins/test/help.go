package test

import (
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	en := rosm.Register(&rosm.PluginData{
		Name: "帮助菜单",
		Help: "- /help\n",
	})
	en.OnWord("/help", "/帮助").SetRule(rosm.NoAtForOther(), func(ctx *rosm.Ctx) bool { return ctx.IsPrivate || ctx.IsAtMe }).Handle(func(ctx *rosm.Ctx) {
		var msg strings.Builder
		msg.WriteString("****RosmBot菜单*****")
		for _, v := range rosm.GetPlugins() {
			msg.WriteString("\n")
			msg.WriteString("#")
			msg.WriteString(v.Name)
			msg.WriteString("\n")
			msg.WriteString(v.Help)
			msg.WriteString("\n")
		}
		msg.WriteString("*******************")
		//ctx.Send(message.Text(msg.String()))
		r, err := rosm.CallFunc("echo.draw.md", msg.String())
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Image("file://" + r[0].(string)))
	})
}
