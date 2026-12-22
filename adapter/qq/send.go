package qq

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/adapter/qq/qqmsg"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type replySeq struct {
	n     int
	until time.Time
}

func (c *Config) next(id string) int {
	if id == "" {
		return 1
	}
	c.seqMu.Lock()
	defer c.seqMu.Unlock()
	now := time.Now()
	if c.replies == nil {
		c.replies = make(map[string]replySeq)
	}
	if now.After(c.sweep) {
		for k, r := range c.replies {
			if now.After(r.until) {
				delete(c.replies, k)
			}
		}
		c.sweep = now.Add(time.Minute)
	}
	r := c.replies[id]
	if now.After(r.until) {
		r.n = 0
	}
	r.n++
	r.until = now.Add(5 * time.Minute)
	c.replies[id] = r
	return r.n
}

func route(ctx *rosm.Ctx) (string, string) {
	var id, path, file string
	switch ctx.PlatformType {
	case "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE":
		id, path, file = ctx.GroupID, urlSendGroup, urlUPFileGroup
	case "C2C_MESSAGE_CREATE":
		id, path, file = ctx.User.ID, urlSendPrivate, urlUPFilePrivate
	case "AT_MESSAGE_CREATE", "MESSAGE_CREATE":
		id, path = ctx.GroupID, urlSendGuild
	case "DIRECT_MESSAGE_CREATE":
		id, path = ctx.GuildID, urlSendGuildPrivate
	}
	if id == "" {
		return "", ""
	}
	id = url.PathEscape(id)
	if file != "" {
		file = fmt.Sprintf(file, id)
	}
	return fmt.Sprintf(path, id), file
}

func failure(reason string) rosm.H { return rosm.H{"code": "1", "state": reason} }

func (c *Config) BotSend(ctx *rosm.Ctx, msg ...message.MessageSegment) rosm.H {
	path, file := route(ctx)
	if path == "" {
		return failure("qq: invalid target")
	}
	if file == "" {
		return c.send(ctx, path, qqmsg.GuildMsgContent(ctx, msg...))
	}
	m := qqmsg.GroupMsgContent(ctx, msg...)
	if m.Image != "" {
		r, err := UpFile(ctx, m.Image, 1)
		if err != nil {
			return failure(err.Error())
		}
		m.Image = ""
		m.Types = 7
		m.Media = &qqmsg.Media{FileInfo: r.FileINFO}
	} else if m.MarkDown != nil {
		m.Types = 2
	} else {
		m.Types = 0
	}
	m.MsgSeq = c.next(m.MsgID)
	return c.send(ctx, path, struct {
		*qqmsg.Content
		Type int `json:"msg_type"`
	}{m, m.Types})
}

func (c *Config) BotSendCustom(ctx *rosm.Ctx, v any) rosm.H {
	path, _ := route(ctx)
	if path == "" {
		return failure("qq: invalid target")
	}
	switch b := v.(type) {
	case string:
		v = json.RawMessage(b)
	case []byte:
		v = json.RawMessage(b)
	}
	return c.send(ctx, path, v)
}

func (c *Config) send(ctx *rosm.Ctx, path string, v any) rosm.H {
	var r struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx.Context(), "POST", path, v, &r); err != nil {
		return failure(err.Error())
	}
	if r.ID == "" {
		return failure("qq: missing message id")
	}
	return rosm.H{"code": "0", "id": r.ID}
}

func (c *Config) GetPortraitURI(ctx *rosm.Ctx) string {
	if r, ok := rosm.RawEvent[*RawGuildMessage](ctx); ok && r != nil && r.Author != nil {
		return r.Author.Avatar
	}
	return ""
}
