package rosm

import "github.com/lianhong2758/RosmBot-MUL/message"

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
