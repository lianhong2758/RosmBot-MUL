package rosm

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

// AtPlaceholder 对应 AtList 中的一个元素。不要从正文解析用户 ID。
const AtPlaceholder = "[at]"

// At 按出现顺序获取正文中的目标。下标从 0 开始，越界返回空字符串。
func (ctx *Ctx) At(i int) string {
	if i < 0 || i >= len(ctx.AtList) {
		return ""
	}
	return ctx.AtList[i]
}

func (ctx *Ctx) HasAt() bool  { return len(ctx.AtList) > 0 }
func (ctx *Ctx) AtCount() int { return len(ctx.AtList) }

// StripBotPrefix 移除开头至多一次的机器人 At 或昵称。调用前应先提取回复段。
// 不修改原始消息，正文中再次出现的机器人 At 仍是普通目标。
func StripBotPrefix(msg message.Message, self string, names []string) (message.Message, bool) {
	addressed := false
	for len(msg) > 0 {
		seg := msg[0]
		if !addressed && self != "" && seg.Type == "at" && seg.AtId() == self {
			addressed = true
			msg = msg[1:]
			continue
		}
		if seg.Type != "text" {
			break
		}
		original := seg.Data["text"]
		text := strings.TrimLeftFunc(original, unicode.IsSpace)
		if !addressed && text != "" {
			var prefix string
			for _, name := range names {
				if len(name) > len(prefix) && strings.HasPrefix(text, name) {
					prefix = name
				}
			}
			if prefix != "" {
				addressed = true
				text = strings.TrimLeftFunc(text[len(prefix):], unicode.IsSpace)
			}
		}
		if text == "" {
			msg = msg[1:]
			continue
		}
		if text != original {
			msg = append(message.Message{message.Text(text)}, msg[1:]...)
		}
		break
	}
	return msg, addressed
}

// MatchText 同步生成匹配文本和目标列表。render 可保留适配器原有的非 At 段格式。
// 同一目标多次出现时保留重复项。普通文本中的占位符字面量不产生目标。
func MatchText(msg message.Message, render func(message.MessageSegment) string) (string, []string) {
	var out, plain strings.Builder
	var ids []string
	flush := func() {
		if plain.Len() > 0 {
			out.WriteString(strings.ReplaceAll(plain.String(), AtPlaceholder, "&#91;at&#93;"))
			plain.Reset()
		}
	}
	for _, seg := range msg {
		if seg.Type == "at" {
			flush()
			id := seg.AtId()
			if id == "" {
				out.WriteString("[invalid-at]")
				continue
			}
			ids = append(ids, id)
			out.WriteString(AtPlaceholder)
		} else if render != nil {
			plain.WriteString(render(seg))
		} else if seg.Type == "text" {
			plain.WriteString(seg.Data["text"])
		}
	}
	flush()
	return out.String(), ids
}

// AtSegments 还原包含全部正文 At 的指令参数。数量不符时只返回文本，避免误提及。
func (ctx *Ctx) AtSegments(text string) message.Message {
	if !ctx.HasAt() || strings.Count(text, AtPlaceholder) != ctx.AtCount() {
		return message.Message{message.Text(text)}
	}
	out := make(message.Message, 0, 2*ctx.AtCount()+1)
	for _, id := range ctx.AtList {
		before, rest, _ := strings.Cut(text, AtPlaceholder)
		if before != "" {
			out = append(out, message.Text(before))
		}
		out = append(out, message.AT(id))
		text = rest
	}
	if text != "" {
		out = append(out, message.Text(text))
	}
	return out
}

// AtText 在纯文本输出中区分目标，不暴露平台账号。编号只在当前消息内有效。
func (ctx *Ctx) AtText(text string) string {
	if !ctx.HasAt() {
		return text
	}
	var out strings.Builder
	labels := make(map[string]string)
	for _, s := range ctx.AtSegments(text) {
		if s.Type == "text" {
			out.WriteString(s.Data["text"])
			continue
		}
		id := s.AtId()
		if id == "all" {
			out.WriteString("@全体成员")
			continue
		}
		if labels[id] == "" {
			labels[id] = "@用户" + strconv.Itoa(len(labels)+1)
		}
		out.WriteString(labels[id])
	}
	return out.String()
}
