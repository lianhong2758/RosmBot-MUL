package chatgpt

import (
	"errors"
	"strings"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// OB11 的匹配文本含 CQ 图片段，直接从消息段还原提问，避免将附件地址写入正文。
func question(c *rosm.Ctx) string {
	body, _ := rosm.MatchText(c.Message, nil)
	if q, ok := strings.CutPrefix(strings.TrimSpace(body), "//"); ok {
		return strings.TrimSpace(q)
	}
	return strings.TrimSpace(c.Arg(1))
}

func collectInput(c *rosm.Ctx, q string) (msg, error) {
	const prompt = "请发送文件/图片继续"
	const timeout = 5 * time.Minute
	images, err := c.GetImages()
	if err != nil {
		return msg{}, err
	}
	var files []string
	var next *rosm.Ctx
	switch {
	case strings.HasPrefix(q, "图片"):
		q = strings.TrimSpace(strings.TrimPrefix(q, "图片"))
		next, err = c.GetNextImage(prompt, timeout)
	case strings.HasPrefix(q, "文件"):
		q = strings.TrimSpace(strings.TrimPrefix(q, "文件"))
		next, err = c.GetNextFile(prompt, timeout)
	}
	if err != nil {
		return msg{}, err
	}
	if next != nil {
		next = next.WithContext(c.Context())
		more, err := next.GetImages()
		if err != nil {
			return msg{}, err
		}
		images = append(images, more...)
		files, err = next.GetFiles()
		if err != nil {
			return msg{}, err
		}
		caption, _ := rosm.MatchText(next.Message, nil)
		q = strings.TrimSpace(q + "\n" + strings.TrimSpace(caption))
	}
	m := text("user", q)
	for _, address := range images {
		m.Attachments = append(m.Attachments, inputPart{Type: "input_image", ImageURL: address})
	}
	for _, address := range files {
		m.Attachments = append(m.Attachments, inputPart{Type: "input_file", FileURL: address})
	}
	if q == "" && len(m.Attachments) == 0 {
		return msg{}, errors.New("请在 // 后输入内容")
	}
	return m, nil
}
