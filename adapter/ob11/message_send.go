package ob11

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func (b *Bot) BotSend(ctx *rosm.Ctx, msg ...message.MessageSegment) rosm.H {
	if len(msg) == 0 {
		return rosm.H{"code": "1", "state": "empty message"}
	}
	if len(msg) == 1 && msg[0].Type == "file" && strings.HasPrefix(msg[0].Data["file"], "base64://") {
		return uploadAttachment(ctx, msg[0])
	}
	return b.send(ctx, MakeMsgContent(ctx, msg...), msg[0].Type == "node")
}

func (b *Bot) BotSendCustom(ctx *rosm.Ctx, value any) rosm.H {
	switch v := value.(type) {
	case string:
		return b.send(ctx, UnescapeCQCodeText(v), false)
	case message.Message:
		return b.BotSend(ctx, v...)
	case []message.MessageSegment:
		return b.BotSend(ctx, v...)
	}
	return rosm.H{"code": "1", "state": "unsupported message"}
}

func (b *Bot) send(ctx *rosm.Ctx, body any, forward bool) rosm.H {
	params := Params{"message": body}
	action := "send_group_msg"
	if ctx.IsPrivate || strings.HasPrefix(ctx.GroupID, "-") {
		target := ctx.User.ID
		if target == "" {
			target = strings.TrimPrefix(ctx.GroupID, "-")
		}
		uid, err := strconv.ParseInt(target, 10, 64)
		if err != nil || uid <= 0 {
			return rosm.H{"code": "1", "state": "invalid user"}
		}
		params["user_id"] = uid
		action = "send_private_msg"
	} else if ctx.GuildID != "" && ctx.GroupID != "" {
		if forward {
			return rosm.H{"code": "1", "state": "unsupported guild forward"}
		}
		params["guild_id"] = ctx.GuildID
		params["channel_id"] = ctx.GroupID
		action = "send_guild_channel_msg"
	} else {
		gid, err := strconv.ParseInt(ctx.GroupID, 10, 64)
		if err != nil || gid <= 0 {
			return rosm.H{"code": "1", "state": "invalid group"}
		}
		params["group_id"] = gid
	}
	if forward {
		action = strings.TrimSuffix(action, "_msg") + "_forward_msg"
		delete(params, "message")
		params["messages"] = body
	}
	rsp, err := Call(ctx, action, params)
	if err != nil {
		return rosm.H{"code": "1", "state": err.Error()}
	}
	return sendResult(rsp.Data.Get("message_id").String())
}

// 转为符合ob11的map[string]string,但需要再调用custom消息除外
func MakeMsgContent(ctx *rosm.Ctx, msg ...message.MessageSegment) message.Message {
	msg = slices.Clone(msg)
	for k, message := range msg {
		switch message.Type {
		default:
			continue
		case "text", "video", "node", "reply":
			continue
		case "at":

			msg[k].Data = rosm.H{"qq": message.AtId()}
		case "image":
			msg[k].Data = rosm.H{"file": ImageAnalysis(message.Data["file"])}
		case "replyuser":
			msg[k].Type = "reply"
			msg[k].Data = rosm.H{"id": ctx.MessageID}
		case "link":
			msg[k].Type = "text"
			msg[k].Data = rosm.H{"text": fmt.Sprintf("%s:\n%s", message.Data["text"], message.Data["url"])}
		}
	}
	return msg
}

// 解析base64等data
func ImageAnalysis(data string) (url string) {
	prefix, value, ok := strings.Cut(data, "://")
	if !ok {
		return ""
	}
	switch prefix {
	case "base64", "file", "http", "https":
		return data
	case "url", "consturl":
		return value

	}
	return ""
}

func (c *Bot) GetPortraitURI(ctx *rosm.Ctx) string {
	return "http://q4.qlogo.cn/g?b=qq&nk=" + ctx.User.ID + "&s=640"
}

func sendResult(id string) rosm.H {
	if id == "" || id == "0" {
		return rosm.H{"code": "1"}
	}
	return rosm.H{"id": id, "code": "0"}
}
