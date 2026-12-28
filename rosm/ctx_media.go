package rosm

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

// AttachmentResolver 供只有平台文件标识的适配器按需解析下载地址。
type AttachmentResolver interface {
	ResolveAttachment(*Ctx, message.MessageSegment) string
}

// ReplyResolver 按需读取直接引用的消息，引用不可用时返回 nil。
type ReplyResolver interface {
	ResolveReply(*Ctx) message.Message
}

type replyCache struct {
	once    sync.Once
	message message.Message
}

func (ctx *Ctx) replyMessage() message.Message {
	resolver, ok := ctx.Bot.(ReplyResolver)
	if ctx.ReplyMessageID == "" || !ok {
		return ctx.ReplyMessage
	}
	// 同一事件的等待规则和多次附件查询共用一次平台请求。
	var reply message.Message
	if ctx.reply == nil {
		reply = resolver.ResolveReply(ctx)
	} else {
		ctx.reply.once.Do(func() { ctx.reply.message = resolver.ResolveReply(ctx) })
		reply = ctx.reply.message
	}
	if len(reply) == 0 {
		return ctx.ReplyMessage
	}
	return reply
}

// GetReplyText 返回直接引用的正文，与附件查询共用缓存。
func (ctx *Ctx) GetReplyText() string {
	body, _ := MatchText(ctx.replyMessage(), nil)
	if body == "" {
		body, _ = MatchText(ctx.ReplyMessage, nil)
	}
	return body
}

func (ctx *Ctx) hasSegment(kinds ...string) bool {
	matches := func(seg message.MessageSegment) bool { return slices.Contains(kinds, seg.Type) }
	return slices.ContainsFunc(ctx.Message, matches) || slices.ContainsFunc(ctx.replyMessage(), matches)
}

// GetImages 依次返回正文和直接引用消息中的图片地址。无图片时返回 nil, nil。
func (ctx *Ctx) GetImages() ([]string, error) { return ctx.attachmentURLs("image") }

// GetFiles 依次返回正文和直接引用消息中的文件地址，包括上传通知中的文件。
func (ctx *Ctx) GetFiles() ([]string, error) { return ctx.attachmentURLs("file") }

// Attachment 保留上传时的类型、文件名和解析后的下载地址。
type Attachment struct {
	Kind, Name, URL string
}

// GetAttachments 依次解析正文和直接引用消息中的图片和文件，各自保留原顺序。
func (ctx *Ctx) GetAttachments() ([]Attachment, error) {
	return ctx.attachments("image", "file")
}

func (ctx *Ctx) attachmentURLs(kind string) ([]string, error) {
	parts, err := ctx.attachments(kind)
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, part := range parts {
		urls = append(urls, part.URL)
	}
	return urls, nil
}

func (ctx *Ctx) attachments(kinds ...string) ([]Attachment, error) {
	var parts []Attachment
	segments := ctx.Message
	if reply := ctx.replyMessage(); len(reply) > 0 {
		segments = slices.Concat(segments, reply)
	}
	for _, seg := range segments {
		if !slices.Contains(kinds, seg.Type) {
			continue
		}
		raw := cmp.Or(seg.Data["url"], seg.Data["file"])
		if !downloadURL(raw) {
			if resolver, ok := ctx.Bot.(AttachmentResolver); ok {
				raw = resolver.ResolveAttachment(ctx, seg)
			}
			if !downloadURL(raw) {
				return nil, errors.New("无法获取附件下载地址")
			}
		}
		name := cmp.Or(seg.Data["name"], seg.Data["file_name"], seg.Data["filename"])
		if name == "" && !downloadURL(seg.Data["file"]) {
			name = seg.Data["file"]
		}
		parts = append(parts, Attachment{Kind: seg.Type, Name: name, URL: raw})
	}
	return parts, nil
}

func downloadURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

// GetNextImage 等待同一会话的下一条图片消息。prompt 为空时不发送提示。
func (ctx *Ctx) GetNextImage(prompt string, timeout time.Duration) (*Ctx, error) {
	return ctx.waitAttachment(prompt, timeout, "image")
}

// GetNextFile 兼容文件消息和上传通知。
func (ctx *Ctx) GetNextFile(prompt string, timeout time.Duration) (*Ctx, error) {
	return ctx.waitAttachment(prompt, timeout, "file")
}

// GetNextAttachment 同时等待图片、文件消息和上传通知，命中任意一种即结束。
func (ctx *Ctx) GetNextAttachment(prompt string, timeout time.Duration) (*Ctx, error) {
	return ctx.waitAttachment(prompt, timeout, "image", "file")
}

func (ctx *Ctx) waitAttachment(prompt string, timeout time.Duration, kinds ...string) (*Ctx, error) {
	events := []EventType{AllMessage}
	if slices.Contains(kinds, "file") {
		events = append(events, "notice")
	}
	var question *string
	if prompt != "" {
		question = &prompt
	}
	return ctx.wait(question, timeout, []Rule{func(c *Ctx) bool { return c.hasSegment(kinds...) }}, events...)
}
