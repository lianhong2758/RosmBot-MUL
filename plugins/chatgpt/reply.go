package chatgpt

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func sendAnswer(ctx *rosm.Ctx, reply, usage string) {
	if !ctx.SendMarkdownImage(reply+"\n\n---\n\n"+usage, message.Reply()) {
		ctx.Send(message.Reply(), message.Text("回答图片生成或发送失败，请稍后重试。"))
	}
}
