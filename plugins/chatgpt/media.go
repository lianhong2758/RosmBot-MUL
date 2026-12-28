package chatgpt

import (
	"errors"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// OB11 的匹配文本含 CQ 图片段，直接从消息段还原提问，避免将附件地址写入正文。
func question(c *rosm.Ctx) string {
	body, _ := rosm.MatchText(c.Message, nil)
	if q, ok := strings.CutPrefix(strings.TrimSpace(body), "//"); ok {
		return q
	}
	return c.Arg(1)
}

// 先解析本条消息的命令，再追加引用，避免引用内容触发搜索或上传。
func withQuote(c *rosm.Ctx, body string) string {
	if quote := strings.TrimSpace(c.GetReplyText()); quote != "" {
		return strings.TrimSpace(body + "\n引用: " + quote)
	}
	return body
}

func collectInput(c *rosm.Ctx, raw string) (msg, error) {
	q := strings.TrimSpace(raw)
	const prompt = "请发送文件/图片继续"
	const timeout = 5 * time.Minute
	attachments, err := c.GetAttachments()
	if err != nil {
		return msg{}, err
	}
	q, upload := strings.CutPrefix(q, "图片")
	if !upload {
		q, upload = strings.CutPrefix(q, "文件")
	}
	m := text("user", withQuote(c, strings.TrimSpace(q)))
	// 只匹配原始指令，避免上传说明或附件文字触发搜索。
	m.Search = strings.HasPrefix(raw, "搜索")
	m.addAttachments(attachments)
	if upload {
		next, err := c.GetNextAttachment(prompt, timeout)
		if err != nil {
			return msg{}, err
		}
		next = next.WithContext(c.Context())
		attachments, err := next.GetAttachments()
		if err != nil {
			return msg{}, err
		}
		m.addAttachments(attachments)
		caption, _ := rosm.MatchText(next.Message, nil)
		m.Content = strings.TrimSpace(m.Content + "\n" + withQuote(next, strings.TrimSpace(caption)))
	}
	if m.Content == "" && len(m.Attachments) == 0 {
		if c.ReplyMessageID != "" || len(c.ReplyMessage) > 0 {
			return msg{}, errors.New("未能读取引用消息的文字或附件，请重新引用或直接发送内容")
		}
		return msg{}, errors.New("请在 // 后输入内容")
	}
	return m, nil
}

func (m *msg) addAttachments(attachments []rosm.Attachment) {
	for _, a := range attachments {
		if a.Kind == "image" || imageFile(a) {
			m.Attachments = append(m.Attachments, inputPart{Type: "input_image", ImageURL: a.URL})
		} else {
			m.Attachments = append(m.Attachments, inputPart{Type: "input_file", FileURL: a.URL})
		}
	}
}

// 平台可能将原图作为普通文件上传。优先使用文件名，缺少扩展名时再看下载路径。
func imageFile(a rosm.Attachment) bool {
	ext := path.Ext(a.Name)
	if ext == "" {
		if u, err := url.Parse(a.URL); err == nil {
			ext = path.Ext(u.Path)
		}
	}
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}
