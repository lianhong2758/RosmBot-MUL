package local

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type Entry struct {
	ID        string          `json:"id"`
	Direction string          `json:"direction"`
	Time      time.Time       `json:"time"`
	UserID    string          `json:"user_id"`
	UserName  string          `json:"user_name"`
	GroupID   string          `json:"group_id"`
	GuildID   string          `json:"guild_id"`
	ReplyTo   string          `json:"reply_to,omitempty"`
	Segments  message.Message `json:"segments"`
}

type packet struct {
	Seq       uint64 `json:"seq"`
	Kind      string `json:"kind"`
	Message   *Entry `json:"message,omitempty"`
	MessageID string `json:"message_id,omitempty"`
}

type wireEvent struct {
	id   string
	seq  uint64
	data []byte
}

type eventHub struct {
	sync.Mutex
	sequence uint64
	history  []wireEvent
	bytes    int
	clients  map[chan wireEvent]struct{}
}

func (hub *eventHub) publish(event packet) {
	hub.Lock()
	defer hub.Unlock()
	hub.sequence++
	event.Seq = hub.sequence
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	wire := wireEvent{seq: event.Seq, data: data}
	if event.Message != nil {
		wire.id = event.Message.ID
	}
	hub.history = append(hub.history, wire)
	hub.bytes += len(data)
	for len(hub.history) > 300 || hub.bytes > 8<<20 {
		hub.bytes -= len(hub.history[0].data)
		hub.history[0] = wireEvent{}
		hub.history = hub.history[1:]
	}
	for client := range hub.clients {
		select {
		case client <- wire:
		default:
			close(client)
			delete(hub.clients, client)
		}
	}
}

// 在同一锁内取得历史和订阅，避免实时消息落在二者之间而丢失。
func (hub *eventHub) subscribe(after uint64) ([]wireEvent, chan wireEvent, func()) {
	hub.Lock()
	defer hub.Unlock()
	if hub.clients == nil {
		hub.clients = make(map[chan wireEvent]struct{})
	}
	client := make(chan wireEvent, 32)
	hub.clients[client] = struct{}{}
	history := make([]wireEvent, 0, len(hub.history))
	// 服务重启后浏览器可能携带上个进程的游标。
	if after > hub.sequence {
		after = 0
	}
	for _, event := range hub.history {
		if event.seq > after {
			history = append(history, event)
		}
	}
	return history, client, func() { hub.Lock(); defer hub.Unlock(); delete(hub.clients, client) }
}

// ResolveReply 从本地事件历史中读取同一会话的引用。
func (bot *Bot) ResolveReply(ctx *rosm.Ctx) message.Message {
	hub := &bot.hub
	hub.Lock()
	var data []byte
	for i := len(hub.history) - 1; i >= 0; i-- {
		if hub.history[i].id == ctx.ReplyMessageID {
			data = hub.history[i].data
			break
		}
	}
	hub.Unlock()
	var event packet
	if json.Unmarshal(data, &event) != nil || event.Message == nil {
		return nil
	}
	entry := event.Message
	if entry.GroupID != ctx.GroupID || entry.GuildID != ctx.GuildID {
		return nil
	}
	return entry.Segments
}
