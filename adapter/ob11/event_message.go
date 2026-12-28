package ob11

import (
	"strconv"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func convertMessage(e *Event, event rosm.Event) (rosm.Event, bool) {
	if e.Sender != nil {
		if e.Sender.ID != 0 {
			event.User.ID = strconv.FormatInt(e.Sender.ID, 10)
		}
		event.User.Name = e.Sender.NickName
		event.User.Role = e.Sender.Role
	}
	switch e.MessageType {
	case "private":
		if event.User.ID == "" {
			return event, false
		}
		event.IsPrivate = true
		event.GroupID = "-" + event.User.ID
	case "group":
		if event.GroupID == "" {
			return event, false
		}
	case "guild":
		if e.GuildID == "" || e.ChannelID == "" {
			return event, false
		}
		event.GroupID = e.ChannelID
		if e.Sender != nil && e.Sender.TinyID != "" {
			event.User.ID = e.Sender.TinyID
		}
	default:
		return event, false
	}
	event.PlatformType = e.MessageType
	event.Text = preprocessMessageEvent(e)
	event.Message = e.Message
	event.AtList = e.AtList
	event.IsAtMe = e.IsToMe
	event.ReplyMessageID = e.ReplyMessageID
	event.ReplyMessage = e.ReplyMessage
	return event, true
}
