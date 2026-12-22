package qq

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type replySeq struct {
	n     int
	until time.Time
}

func (c *Bot) next(id string) int {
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
	r.until = now.Add(time.Hour)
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

func (c *Bot) BotSend(ctx *rosm.Ctx, msg ...message.MessageSegment) rosm.H {
	path, file := route(ctx)
	if path == "" {
		return failure("qq: invalid target")
	}
	m, err := buildMessage(ctx, file == "", msg)
	if err != nil {
		return failure(err.Error())
	}
	if file == "" {
		return c.sendGuild(ctx, path, m)
	}
	if m.source != "" {
		r, err := c.upload(ctx.Context(), file, m.source, m.name, m.fileType)
		if err != nil {
			return failure(err.Error())
		}
		m.body["media"] = Media{r.FileINFO}
	}
	if m.body["msg_id"] != nil {
		m.body["msg_seq"] = c.next(ctx.MessageID)
	}
	return c.send(ctx, path, m.body)
}

func (c *Bot) sendGuild(ctx *rosm.Ctx, path string, m *outgoing) rosm.H {
	if m.source == "" {
		return c.send(ctx, path, m.body)
	}
	src, err := readSource(m.source, m.name, 1, 10<<20)
	if err != nil {
		return failure(err.Error())
	}
	if src.url != "" {
		m.body["image"] = src.url
		return c.send(ctx, path, m.body)
	}
	if ctx.PlatformType == "DIRECT_MESSAGE_CREATE" {
		return failure("qq: DM images require URLs")
	}
	return c.sendImage(ctx, path, m.body, src)
}

func (c *Bot) BotSendCustom(ctx *rosm.Ctx, v any) rosm.H {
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

func (c *Bot) send(ctx *rosm.Ctx, path string, v any) rosm.H {
	var r sendResult
	err := c.call(ctx.Context(), "POST", path, v, &r)
	return r.result(err)
}

type sendResult struct {
	ID  string `json:"id"`
	Ext struct {
		Index string `json:"ref_idx"`
	} `json:"ext_info"`
}

func (r *sendResult) result(err error) rosm.H {
	if err != nil {
		return failure(err.Error())
	}
	if r.ID == "" {
		return failure("qq: missing message id")
	}
	h := rosm.H{"code": "0", "id": r.ID}
	if r.Ext.Index != "" {
		h["ref_idx"] = r.Ext.Index
	}
	return h
}

func (c *Bot) GetPortraitURI(ctx *rosm.Ctx) string {
	if r, ok := rosm.RawEvent[*RawGuildMessage](ctx); ok && r != nil && r.Author != nil {
		return r.Author.Avatar
	}
	return ""
}
