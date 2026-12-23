package qq

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func reference(ctx *rosm.Ctx, guild bool) string {
	if guild {
		return ctx.MessageID
	}
	switch e := ctx.Raw.(type) {
	case *RawGroupMessage:
		return e.Scene.Index
	case *RawPrivateMessage:
		return e.Scene.Index
	}
	return ""
}

type outgoing struct {
	body         H
	source, name string
	fileType     int
}

func buildMessage(ctx *rosm.Ctx, guild bool, parts []message.MessageSegment) (*outgoing, error) {
	b := H{}
	m := &outgoing{body: b}
	private := ctx.PlatformType == "C2C_MESSAGE_CREATE"
	var text strings.Builder
	kind := -1
	override := false
	for _, p := range parts {
		d := p.Data
		k := p.Type
		switch k {
		case "qq.active", "qq.wakeup", "qq.event":
			if override {
				return nil, fmt.Errorf("qq: conflicting reply modes")
			}
			override = true
			if k == "qq.wakeup" {
				if !private {
					return nil, fmt.Errorf("qq: wakeup requires C2C")
				}
				b["is_wakeup"] = true
			}
			if k == "qq.event" {
				if d["id"] == "" {
					return nil, fmt.Errorf("qq: missing event ID")
				}
				b["event_id"] = d["id"]
			}
			continue
		case "text":
			text.WriteString(d["text"])
			continue
		case "link":
			text.WriteString(d["text"])
			text.WriteByte(' ')
			text.WriteString(d["url"])
			continue
		case "at":
			if !guild {
				return nil, fmt.Errorf("qq: at requires a channel")
			}
			if d["uid"] == "all" {
				text.WriteString("@everyone")
			} else {
				text.WriteString("<@!")
				text.WriteString(d["uid"])
				text.WriteByte('>')
			}
			continue
		case "reply", "replyuser":
			id := d["id"]
			if k == "replyuser" {
				id = reference(ctx, guild)
			}
			if id != "" {
				b["message_reference"] = ReferenceS{ID: id, NeedError: guild}
			}
			continue
		case "image", "video", "voice", "file":
			if kind != -1 || guild && k != "image" || d["file"] == "" {
				return nil, fmt.Errorf("qq: incompatible or empty media")
			}
			kind = 7
			m.source = d["file"]
			m.name = d["name"]
			m.fileType = map[string]int{"image": 1, "video": 2, "voice": 3, "file": 4}[k]
			text.WriteString(d["text"])
			continue
		}
		if _, ok := b[k]; ok {
			return nil, fmt.Errorf("qq: duplicate %s", k)
		}
		raw := json.RawMessage(d["json"])
		if k == "markdown" && len(raw) == 0 {
			raw, _ = json.Marshal(MarkDownS{Content: d["content"], ID: d["id"]})
		}
		if !json.Valid(raw) {
			return nil, fmt.Errorf("qq: unsupported or invalid segment %q", k)
		}
		b[k] = raw
		if k == "suggest_prompt" && private {
			if err := checkSuggestions(raw); err != nil {
				return nil, err
			}
			continue
		}
		if k == "keyboard" && !guild {
			var kb struct {
				ID      string `json:"id"`
				Content *struct {
					Rows []struct {
						Buttons []H `json:"buttons"`
					} `json:"rows"`
				} `json:"content"`
			}
			if json.Unmarshal(raw, &kb) != nil || (kb.ID != "") == (kb.Content != nil) {
				return nil, fmt.Errorf("qq: invalid keyboard")
			}
			if kb.Content != nil {
				if len(kb.Content.Rows) == 0 {
					return nil, fmt.Errorf("qq: empty keyboard")
				}
				for _, row := range kb.Content.Rows {
					if len(row.Buttons) == 0 {
						return nil, fmt.Errorf("qq: empty keyboard row")
					}
				}
			}
			continue
		}
		if kind != -1 {
			return nil, fmt.Errorf("qq: multiple message bodies")
		}
		var err error
		kind, err = structuredType(k, raw, guild, private)
		if err != nil {
			return nil, err
		}
	}
	if text.Len() > 0 {
		if kind == -1 {
			kind = 0
		} else if kind != 7 {
			return nil, fmt.Errorf("qq: incompatible text and structured message")
		}
		b["content"] = text.String()
	}
	if kind < 0 {
		return nil, fmt.Errorf("qq: empty message")
	}
	if b["suggest_prompt"] != nil && kind != 0 && kind != 2 {
		return nil, fmt.Errorf("qq: suggestions require text or Markdown")
	}
	if !guild {
		b["msg_type"] = kind
	}
	if !override && ctx.MessageID != "" {
		b["msg_id"] = ctx.MessageID
	}
	return m, nil
}

func validCard(fields H) bool {
	for key, limit := range map[string]int{"title": 50, "description": 200, "url": 1024, "pic_url": 1024} {
		v, _ := fields[key].(string)
		if limit == 1024 {
			u, err := url.Parse(v)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" {
				return false
			}
		}
		if v == "" || utf8.RuneCountInString(v) > limit {
			return false
		}
	}
	return true
}

func checkSuggestions(raw []byte) error {
	var items []map[string]string
	if json.Unmarshal(raw, &items) != nil || len(items) < 1 || len(items) > 3 {
		return fmt.Errorf("qq: expected 1-3 suggestions")
	}
	for _, item := range items {
		if s := item["text"]; strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > 20 {
			return fmt.Errorf("qq: invalid suggestion length")
		}
	}
	return nil
}

func structuredType(k string, raw json.RawMessage, guild, private bool) (int, error) {
	var obj H
	if json.Unmarshal(raw, &obj) != nil || len(obj) == 0 {
		return 0, fmt.Errorf("qq: empty %s", k)
	}
	switch {
	case k == "markdown":
		var md MarkDownS
		if json.Unmarshal(raw, &md) != nil || (md.Content != "") == (md.ID != "") {
			return 0, fmt.Errorf("qq: choose Markdown content or template")
		}
		return 2, nil
	case k == "media" && !guild && obj["file_info"] != "":
		return 7, nil
	case k == "card" && !guild:
		fields, _ := obj["content"].(map[string]any)
		if !validCard(fields) {
			return 0, fmt.Errorf("qq: invalid card text or HTTPS URLs")
		}
		return 8, nil
	case k == "input_notify" && private:
		sec, _ := obj["input_second"].(float64)
		if sec < 1 || sec > 60 {
			return 0, fmt.Errorf("qq: typing requires 1-60 seconds")
		}
		return 6, nil
	case guild && (k == "embed" || k == "ark"):
		return 3, nil
	default:
		return 0, fmt.Errorf("qq: unsupported %s for this target", k)
	}
}
