package message

import (
	"cmp"
	"strings"
	"unicode"
)

// LogString 只显示允许的字段，避免输出媒体数据和原始协议内容。
func (m Message) LogString(limit int) string {
	if limit <= 0 {
		return ""
	}
	var out strings.Builder
	n := 0
	for _, s := range m {
		d := s.Data
		var text string
		switch s.Type {
		case "text":
			text = d["text"]
		case "image":
			text = "[图片]"
		case "audio", "voice", "record":
			text = "[语音]"
		case "video":
			text = "[视频]"
		case "file":
			text = "[文件]"
		case "link":
			text = "[链接]"
		case "node", "forward":
			text = "[转发]"
		case "at":
			text = "@" + cmp.Or(d["uid"], d["qq"])
		case "replyuser":
			text = "[回复]"
		case "reply":
			text = "[回复:" + d["id"] + "]"
		case "face", "emoji":
			text = "[表情:" + d["id"] + "]"
		default:
			text = "[消息段]"
		}
		for _, r := range text {
			if n == limit {
				return out.String() + "…"
			}
			if unicode.IsControl(r) || r == 0x2028 || r == 0x2029 {
				r = ' '
			}
			out.WriteRune(r)
			n++
		}
	}
	return out.String()
}
