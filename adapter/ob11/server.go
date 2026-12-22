package ob11

import (
	"encoding/json"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
	log "github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"
)

func (c *Config) process(e *Event) {

	switch e.PostType {
	// 消息事件
	case "message", "message_sent":
		mess := c.preprocessMessageEvent(e)
		switch e.MessageType {
		// 私聊信息
		case "private":
			ctx := rosm.NewCtx(c, rosm.Event{
				AtList:  e.AtList,
				GroupID: "-" + tool.Int64ToString(e.Sender.ID),
				Text:    mess,
				User: rosm.User{
					Name: e.Sender.NickName, Role: e.Sender.Role,
					ID: tool.Int64ToString(e.Sender.ID),
				},
				MessageID: tool.BytesToString(e.RawMessageID),
				Message:   e.Message, Raw: e, Type: e.PostType, PlatformType: e.MessageType, NoticeType: e.NoticeType, ReplyID: e.ReplyMessageID,
			})
			ctx.IsAtMe = e.IsToMe
			ctx.Dispatch()
		// 群聊信息
		case "group":
			ctx := rosm.NewCtx(c, rosm.Event{
				GuildID: e.ChannelID,
				GroupID: tool.Int64ToString(e.GroupID) + e.GuildID,
				Text:    mess,
				User: rosm.User{
					Name: e.Sender.NickName, Role: e.Sender.Role,
					ID: tool.Int64ToString(e.Sender.ID),
				},
				MessageID: tool.BytesToString(e.RawMessageID),
				AtList:    e.AtList,
				Message:   e.Message, Raw: e, Type: e.PostType, PlatformType: e.MessageType, NoticeType: e.NoticeType, ReplyID: e.ReplyMessageID,
			})
			ctx.IsAtMe = e.IsToMe
			ctx.Dispatch()
		case "guild":
			log.Debug("[ob11] 未分发的频道事件")
			// if e.MessageType == "guild" {
			// 	uid = e.TinyID
			// }
			//strconv.Unquote(helper.BytesToString(event.RawMessageID))
		default:
			log.Warningf("Cannot Parse 'message' event -> %s", e.MessageType)
		}

		// 通知事件
	case "notice":
		preprocessNoticeEvent(e)
		log.Infof("[ob11] [↓][事件 %v]: %v", e.GroupID, e.NoticeType)
		//https://github.com/botuniverse/onebot-11/blob/master/event/notice.md
		ctx := rosm.NewCtx(c, rosm.Event{
			GuildID: e.ChannelID,
			GroupID: tool.Int64ToString(e.GroupID) + e.GuildID,
			User: rosm.User{
				ID: tool.Int64ToString(e.UserID),
			},
			MessageID: tool.BytesToString(e.RawMessageID),
			Message:   e.Message, Raw: e, Type: e.PostType, PlatformType: e.MessageType, NoticeType: e.NoticeType, ReplyID: e.ReplyMessageID,
		})

		ctx.RunEvent("notice")
	case "request": //好有请求
		ctx := rosm.NewCtx(c, rosm.Event{
			User: rosm.User{
				ID: tool.Int64ToString(e.UserID),
			},
			Message: e.Message, Raw: e, Type: e.PostType, PlatformType: e.MessageType, NoticeType: e.NoticeType, ReplyID: e.ReplyMessageID,
		})

		ctx.RunEvent("request")
	default:
		log.Warningf("Cannot Parse 'message' event -> %s", e.PostType)
	}
}

func (c *Config) processEvent(response []byte, caller APICaller) {
	var event Event
	_ = json.Unmarshal(response, &event)
	event.RawEvent = gjson.Parse(tool.BytesToString(response))
	go c.process(&event)
}

// preprocessNoticeEvent 更新事件
func preprocessNoticeEvent(e *Event) {
	if e.SubType == "poke" || e.SubType == "lucky_king" {
		e.IsToMe = e.TargetID == e.SelfID
	} else {
		e.IsToMe = e.UserID == e.SelfID
	}
}
