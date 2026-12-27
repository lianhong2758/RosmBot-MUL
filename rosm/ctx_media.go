package rosm

import (
	"cmp"
	"errors"
	"net/url"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

// AttachmentResolver 供只有平台文件标识的适配器按需解析下载地址。
type AttachmentResolver interface {
	ResolveAttachment(*Ctx, message.MessageSegment) string
}

func (ctx *Ctx) hasSegment(kind string) bool {
	for _, seg := range ctx.Message {
		if seg.Type == kind {
			return true
		}
	}
	return false
}

// GetImages 按正文顺序返回全部图片地址。无图片时返回 nil, nil。
func (ctx *Ctx) GetImages() ([]string, error) { return ctx.attachmentURLs("image") }

// GetFiles 按正文顺序返回全部文件地址，包括上传通知中的文件。
func (ctx *Ctx) GetFiles() ([]string, error) { return ctx.attachmentURLs("file") }

func (ctx *Ctx) attachmentURLs(kind string) ([]string, error) {
	var urls []string
	for _, seg := range ctx.Message {
		if seg.Type != kind {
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
		urls = append(urls, raw)
	}
	return urls, nil
}

func downloadURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

// GetNextImage 等待同一会话的下一条图片消息。prompt 为空时不发送提示。
func (ctx *Ctx) GetNextImage(prompt string, timeout time.Duration) (*Ctx, error) {
	return ctx.waitAttachment("image", prompt, timeout, AllMessage)
}

// GetNextFile 兼容文件消息和上传通知。
func (ctx *Ctx) GetNextFile(prompt string, timeout time.Duration) (*Ctx, error) {
	return ctx.waitAttachment("file", prompt, timeout, AllMessage, "notice")
}

func (ctx *Ctx) waitAttachment(kind, prompt string, timeout time.Duration, kinds ...EventType) (*Ctx, error) {
	var question *string
	if prompt != "" {
		question = &prompt
	}
	return ctx.wait(question, timeout, []Rule{func(c *Ctx) bool { return c.hasSegment(kind) }}, kinds...)
}
