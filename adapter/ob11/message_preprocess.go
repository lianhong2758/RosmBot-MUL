package ob11

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
)

// preprocessMessageEvent 对 CQ 字符串和消息数组使用相同的预处理流程。
func preprocessMessageEvent(e *Event) string {
	segments := ParseMessage(e.NativeMessage)
	body := segments[:0]
	e.ReplyMessageID = ""
	for _, seg := range segments {
		if seg.Type == "reply" {
			e.ReplyMessageID = seg.Data["id"]
			continue
		}
		if seg.Type == "at" {
			seg = message.AT(seg.AtId())
		}
		body = append(body, seg)
	}
	self := tool.Int64ToString(e.SelfID)
	if e.MessageType == "guild" && e.SelfTinyID != "" {
		self = e.SelfTinyID
	}
	e.Message, e.IsToMe = rosm.StripBotPrefix(body, self, rosm.GetRosmConfig().BotName)
	var text string
	text, e.AtList = rosm.MatchText(e.Message, func(seg message.MessageSegment) string {
		if seg.Type == "text" {
			return EscapeCQText(seg.Data["text"])
		}
		return MessageSegment(seg).String()
	})
	return text
}
