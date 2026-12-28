package ob11

import (
	"strconv"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// preprocessMessageEvent 对 CQ 字符串和消息数组使用相同的预处理流程。
func preprocessMessageEvent(e *Event) string {
	segments := ParseMessage(e.NativeMessage)
	body := segments[:0]
	e.ReplyMessageID, e.ReplyMessage = "", nil
	for _, seg := range segments {
		if seg.Type == "reply" {
			e.ReplyMessageID, e.ReplyMessage = seg.Data["id"], nil
			if text := seg.Data["text"]; text != "" {
				e.ReplyMessage = message.Message{message.Text(text)}
			}
			continue
		}
		if seg.Type == "at" {
			seg = message.AT(seg.AtId())
		}
		body = append(body, seg)
	}
	self := strconv.FormatInt(e.SelfID, 10)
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
