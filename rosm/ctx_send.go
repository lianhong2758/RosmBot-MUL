package rosm

import (
	"strconv"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

// 快捷发送消息
func (ctx *Ctx) Send(m ...message.MessageSegment) H {
	h := ctx.Bot.BotSend(ctx, m...)
	ctx.logSent(h, m)
	if h["id"] != "" && ctx.MessageID != "" {
		MessagesMu.Lock()
		defer MessagesMu.Unlock()
		MessagesMapCache.Set(ctx.MessageID, append([]string{h["id"]}, MessagesMapCache.Get(ctx.MessageID)...))
	}
	return h
}

// 通过记录的回复id查找触发id
func GetMessageIDFormMapCache(id string) []string {
	MessagesMu.Lock()
	defer MessagesMu.Unlock()
	return MessagesMapCache.Get(id)
}

// SendCustom 不展开平台特有的原始请求体。
func (ctx *Ctx) SendCustom(value any) H {
	result := ctx.Bot.BotSendCustom(ctx, value)
	ctx.logSent(result, nil)
	return result
}

// SendMarkdownImage 尝试通过 echo.draw.mdnf 绘制并发送，失败时由调用者选择文本回退。
func (ctx *Ctx) SendMarkdownImage(md string, prefix ...message.MessageSegment) bool {
	return ctx.sendMarkdownImage(prefix, md)
}

// SendMarkdownImageWidth 仅覆盖本次消息的绘图宽度。
func (ctx *Ctx) SendMarkdownImageWidth(md string, width int, prefix ...message.MessageSegment) bool {
	return ctx.sendMarkdownImage(prefix, md, strconv.Itoa(width))
}

func (ctx *Ctx) sendMarkdownImage(prefix []message.MessageSegment, args ...string) bool {
	result, err := CallFunc("echo.draw.mdnf", args...)
	if err != nil || len(result) == 0 {
		return false
	}
	data, ok := result[0].([]byte)
	return ok && len(data) > 0 && ctx.Send(append(prefix, message.ImageByte(data))...)["code"] == "0"
}
