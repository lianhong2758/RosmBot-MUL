package qq

import (
	"encoding/json"
	"strings"
	"sync"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// Stream 对应一条单聊消息。每次成功后才推进分片索引。
type Stream struct {
	mu                 sync.Mutex
	ctx                *rosm.Ctx
	mode, format, id   string
	seq, index         int
	closed, suggesting bool
}

func NewStream(ctx *rosm.Ctx, mode, format string) *Stream {
	return &Stream{ctx: ctx, mode: mode, format: format}
}

func (s *Stream) WritePart(content string) rosm.H { return s.send(1, content, nil) }

func (s *Stream) BeginSuggestions() rosm.H { return s.send(11, "", nil) }

func (s *Stream) Finish(content string, suggestions ...string) rosm.H {
	if len(suggestions) > 0 {
		return s.send(20, content, suggestions)
	}
	return s.send(10, content, nil)
}

func (s *Stream) send(state int, content string, suggestions []string) rosm.H {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx := s.ctx
	c, ok := ctx.Bot.(*Bot)
	path, _ := route(ctx)
	if !ok || c == nil || path == "" || ctx.PlatformType != "C2C_MESSAGE_CREATE" {
		return failure("qq: streaming requires C2C")
	}
	if (s.mode != "append" && s.mode != "replace") || (s.format != "markdown" && s.format != "text") {
		return failure("qq: invalid stream mode or format")
	}
	if s.closed || s.suggesting && state != 20 || s.index == 0 && state != 1 {
		return failure("qq: invalid stream state")
	}
	b := H{"input_mode": s.mode, "content_type": s.format, "content_raw": content, "index": s.index, "input_state": state}
	if state == 20 {
		raw := json.RawMessage(Suggest(suggestions...).Data["json"])
		if err := checkSuggestions(raw); err != nil {
			return failure(err.Error())
		}
		b["suggest_prompt"] = raw
	}
	if ctx.MessageID != "" {
		if s.seq == 0 {
			s.seq = c.next(ctx.MessageID)
		}
		b["msg_id"] = ctx.MessageID
		b["msg_seq"] = s.seq
	}
	if s.id != "" {
		b["stream_msg_id"] = s.id
	}
	r := c.send(ctx, strings.TrimSuffix(path, "/messages")+"/stream_messages", b)
	if r["code"] == "0" {
		s.index++
		s.id = r["id"]
		s.closed = state == 10 || state == 20
		s.suggesting = state == 11
	}
	return r
}
