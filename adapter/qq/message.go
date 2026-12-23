package qq

import (
	"encoding/json"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func segment(kind string, v any) message.MessageSegment {
	b, err := json.Marshal(v)
	if err != nil {
		return message.MessageSegment{Type: kind}
	}
	return message.MessageSegment{Type: kind, Data: message.H{"json": string(b)}}
}

func Markdown(content string) message.MessageSegment {
	return segment("markdown", MarkDownS{Content: content})
}

func MarkdownTemplate(id string, params ...KV) message.MessageSegment {
	return segment("markdown", MarkDownS{ID: id, Params: params})
}

// Deprecated: 请使用 Markdown 或 MarkdownTemplate。
func ImageByte(_ *rosm.Ctx, content, id string, params []KV) message.MessageSegment {
	if id != "" {
		return MarkdownTemplate(id, params...)
	}
	return Markdown(content)
}

func Keyboard(id string) message.MessageSegment { return segment("keyboard", H{"id": id}) }

func Buttons(rows ...[]H) message.MessageSegment {
	var layout []H
	for _, row := range rows {
		layout = append(layout, H{"buttons": row})
	}
	return segment("keyboard", H{"content": H{"rows": layout}})
}

func CommandButton(label, command string) H {
	return H{"render_data": H{"label": label, "visited_label": label, "style": 1}, "action": H{"type": 2, "permission": H{"type": 2}, "data": command, "enter": true, "unsupport_tips": "请升级 QQ"}}
}

func Card(title, description, link, picture string) message.MessageSegment {
	return segment("card", H{"type": "tuwen", "content": H{"title": title, "description": description, "url": link, "pic_url": picture}})
}

func Typing(seconds int) message.MessageSegment {
	return segment("input_notify", H{"input_type": 1, "input_second": seconds})
}

func Suggest(text ...string) message.MessageSegment {
	var items []H
	for _, v := range text {
		items = append(items, H{"text": v})
	}
	return segment("suggest_prompt", items)
}

func Voice(src string) message.MessageSegment {
	return message.MessageSegment{Type: "voice", Data: message.H{"file": src}}
}

func File(src, name string) message.MessageSegment {
	return message.MessageSegment{Type: "file", Data: message.H{"file": src, "name": name}}
}

func Uploaded(info string) message.MessageSegment { return segment("media", Media{info}) }

func GuildEmbed(title, prompt, thumbnail string, fields ...string) message.MessageSegment {
	e := H{"title": title, "prompt": prompt}
	if thumbnail != "" {
		e["thumbnail"] = H{"url": thumbnail}
	}
	var items []H
	for _, s := range fields {
		items = append(items, H{"name": s})
	}
	if len(items) > 0 {
		e["fields"] = items
	}
	return segment("embed", e)
}

func Ark(template int, kv ...H) message.MessageSegment {
	return segment("ark", H{"template_id": template, "kv": kv})
}

// Active 不使用当前消息的被动回复额度。
func Active() message.MessageSegment { return message.MessageSegment{Type: "qq.active"} }

func Wakeup() message.MessageSegment { return message.MessageSegment{Type: "qq.wakeup"} }

func EventReply(id string) message.MessageSegment {
	return message.MessageSegment{Type: "qq.event", Data: message.H{"id": id}}
}

func MarkdownWithOptions(md MarkDownS) message.MessageSegment { return segment("markdown", md) }
