package ob11

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"
)

func (b *Bot) dispatch(data []byte) {
	var e Event
	if err := json.Unmarshal(data, &e); err != nil {
		log.Warn("[ob11] 无效事件: ", err)
		return
	}
	switch e.PostType {
	case "message", "notice", "request":
	default:
		return
	}
	e.SelfID = b.selfID
	e.RawEvent = gjson.ParseBytes(data)
	if b.conn.ctx.Err() != nil {
		return
	}
	go func() {

		event, ok := b.convertEvent(&e)
		if !ok {
			return
		}
		ctx := rosm.NewCtx(b, event).WithContext(b.conn.ctx)
		ctx.Dispatch()
	}()
}

func (b *Bot) convertEvent(e *Event) (rosm.Event, bool) {
	event := rosm.Event{Type: e.PostType, Raw: e, MessageID: gjson.ParseBytes(e.RawMessageID).String(), GuildID: e.GuildID}
	if e.Time > 0 {
		event.Time = time.Unix(e.Time, 0)
	}
	if e.UserID != 0 {
		event.User.ID = strconv.FormatInt(e.UserID, 10)
	}
	if e.GroupID != 0 {
		event.GroupID = strconv.FormatInt(e.GroupID, 10)
	}
	switch e.PostType {
	case "message":
		return convertMessage(e, event)
	case "notice":
		preprocessNoticeEvent(e)
		event.NoticeType = e.NoticeType
		if (e.NoticeType == rosm.UpFile || e.NoticeType == "offline_file") && e.File != nil {
			if e.NoticeType == "offline_file" {
				event.IsPrivate = true
				event.GroupID = "-" + event.User.ID
			}
			event.Message = message.Message{{Type: "file", Data: message.H{
				"file_id": e.File.ID, "name": e.File.Name,
				"url": e.File.URL, "busid": strconv.FormatInt(e.File.BusID, 10),
			}}}
		}
		event.IsAtMe = e.IsToMe
		event.PlatformType = e.NoticeType
	case "request":
		event.PlatformType = e.RequestType
	default:
		return event, false
	}
	return event, true
}

func preprocessNoticeEvent(e *Event) {
	if e.SubType == "poke" || e.SubType == "lucky_king" {
		e.IsToMe = e.TargetID == e.SelfID
	} else {
		e.IsToMe = e.UserID == e.SelfID
	}
}
