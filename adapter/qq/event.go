package qq

import (
	"cmp"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func (c *Bot) event(p *WebsocketPayload, self string) *rosm.Ctx {
	e := rosm.Event{PlatformType: p.T}
	var attachments []attachment
	switch p.T {
	case "C2C_MESSAGE_CREATE":
		r := new(RawPrivateMessage)
		if json.Unmarshal(p.D, r) != nil {
			return nil
		}
		e.Raw = r
		attachments = r.Attachments
		e.ReplyMessageID, e.ReplyMessage = quotedMessage(r.Scene.RefIndex, r.MessageType, r.Elements)
		e.User.ID = cmp.Or(r.Author.UserOpenid, r.Author.ID)
		e.GroupID = e.User.ID
		e.IsPrivate = true
		e.IsAtMe = true
		e.MessageID = r.ID
		e.Message, _ = rosm.StripBotPrefix(message.Message{message.Text(strings.TrimSpace(r.Content))}, "", rosm.GetRosmConfig().BotName)
	case "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE":
		r := new(RawGroupMessage)
		if json.Unmarshal(p.D, r) != nil {
			return nil
		}
		e.Raw = r
		attachments = r.Attachments
		e.ReplyMessageID, e.ReplyMessage = quotedMessage(r.Scene.RefIndex, r.MessageType, r.Elements)
		e.GroupID = cmp.Or(r.GroupOpenid, r.GroupID)
		e.User.ID = cmp.Or(r.Author.MemberOpenid, r.Author.ID)
		e.User.Name = e.User.ID[max(0, len(e.User.ID)-8):]
		e.MessageID = r.ID
		for _, m := range r.Mentions {
			if m.IsYou {
				self = cmp.Or(m.MemberOpenid, m.ID)
			}
		}
		e.Message = segments(r.Content, r.Mentions, true)
		if p.T == "GROUP_AT_MESSAGE_CREATE" {
			// 群 @ 事件已移除唤醒 At，保留正文中的重复 At，仅清理空白和昵称。
			e.Message, _ = rosm.StripBotPrefix(e.Message, "", rosm.GetRosmConfig().BotName)
			e.IsAtMe = true
		} else {
			e.Message, e.IsAtMe = rosm.StripBotPrefix(e.Message, self, rosm.GetRosmConfig().BotName)
		}
	case "DIRECT_MESSAGE_CREATE", "AT_MESSAGE_CREATE", "MESSAGE_CREATE":
		r := new(RawGuildMessage)
		if json.Unmarshal(p.D, r) != nil || r.Author == nil || r.Author.ID == self {
			return nil
		}
		e.Raw = r
		attachments = r.Attachments
		e.GroupID = r.ChannelID
		e.GuildID = r.GuildID
		e.User.ID = r.Author.ID
		e.User.Name = r.Author.Username
		e.MessageID = r.ID
		e.ReplyMessageID = r.MessageReference.MessageID
		e.IsPrivate = p.T == "DIRECT_MESSAGE_CREATE"
		e.Message, e.IsAtMe = guildMessage(r, self)
	default:
		return nil
	}
	if e.GroupID == "" || e.User.ID == "" || e.MessageID == "" {
		return nil
	}
	// 附件也属于正文，避免将纯图片消息识别成单独唤醒。
	e.Message = appendAttachments(e.Message, attachments)
	e.Text, e.AtList = rosm.MatchText(e.Message, nil)
	return rosm.NewCtx(c, e)
}

// 群聊和单聊优先按引用索引匹配。单条引用有时只有类型标记，没有可匹配的索引。
func quotedMessage(index string, kind int, elements []messageElement) (string, message.Message) {
	const quote = 103
	for _, elem := range elements {
		matched := index != "" && elem.Index == index
		singleQuote := len(elements) == 1 && (kind == quote || elem.MessageType == quote || (index != "" && elem.Index == ""))
		if !matched && !singleQuote {
			continue
		}
		var body message.Message
		if elem.Content != "" {
			body = append(body, message.Text(elem.Content))
		}
		return cmp.Or(index, elem.Index), appendAttachments(body, elem.Attachments)
	}
	return index, nil
}

// ResolveReply 频道消息通过当前频道的消息接口读取正文和附件。
func (c *Bot) ResolveReply(ctx *rosm.Ctx) message.Message {
	if ctx.GuildID == "" {
		return nil
	}
	path := "/channels/" + url.PathEscape(ctx.GroupID) + "/messages/" + url.PathEscape(ctx.ReplyMessageID)
	var raw RawGuildMessage
	if c.call(ctx.Context(), "GET", path, nil, &raw) != nil {
		return nil
	}
	return appendAttachments(segments(raw.Content, raw.Mentions, false), raw.Attachments)
}

func appendAttachments(body message.Message, attachments []attachment) message.Message {
	for _, a := range attachments {
		kind := "file"
		if strings.HasPrefix(strings.ToLower(a.ContentType), "image/") {
			kind = "image"
		}
		address := strings.TrimSpace(a.URL)
		if strings.HasPrefix(address, "//") {
			address = "https:" + address
		} else if address != "" && !strings.Contains(address, ":") {
			address = "https://" + address
		}
		body = append(body, message.MessageSegment{Type: kind, Data: message.H{"url": address, "file": address, "name": a.Filename}})
	}
	return body
}

func guildMessage(raw *RawGuildMessage, self string) (message.Message, bool) {
	return rosm.StripBotPrefix(segments(raw.Content, raw.Mentions, false), self, rosm.GetRosmConfig().BotName)
}

// 只识别平台声明的目标，按正文顺序保留重复 At。
var guildAt = regexp.MustCompile("<@!?([^<>[:space:]]+)>")

func segments(content string, mentions []Mention, group bool) message.Message {
	known := make(map[string]bool, len(mentions))
	for _, target := range mentions {
		known[cmp.Or(target.MemberOpenid, target.ID)] = true
	}
	var msg message.Message
	start := 0
	for _, pos := range guildAt.FindAllStringSubmatchIndex(content, -1) {
		id := content[pos[2]:pos[3]]
		if !known[id] && (!group || id != "all") {
			continue
		}
		if pos[0] > start {
			msg = append(msg, message.Text(content[start:pos[0]]))
		}
		msg = append(msg, message.AT(id))
		start = pos[1]
	}
	if start < len(content) {
		msg = append(msg, message.Text(content[start:]))
	}
	return msg
}
