package rosm

import (
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	log "github.com/sirupsen/logrus"
)

// Dispatch 仅用于适配器收到的新消息。内部重放仍使用 RunWord。
func (ctx *Ctx) Dispatch() { ctx.engineOf().Dispatch(ctx) }

func (ctx *Ctx) logReceived() {
	if config.LogReceive && log.IsLevelEnabled(log.InfoLevel) {
		msg := ctx.Message
		if len(msg) == 0 && config.LogMessageContent {
			msg = message.Message{message.Text(ctx.Text)}
		}
		log.Infof("[%s] ← %s %s", ctx.Bot.Card().BotType, ctx.logPeer(true), logBody(msg))
	}
}

func logBody(msg message.Message) string {
	if !config.LogMessageContent {
		return "[正文已隐藏]"
	}
	if msg == nil {
		return "[自定义消息]"
	}
	limit := config.LogMaxLength
	if limit <= 0 {
		limit = 200
	}
	return msg.LogString(limit)
}

func (ctx *Ctx) logPeer(incoming bool) string {
	b := &ctx.Event

	peer := "[群:" + b.GroupID + "]"
	if strings.HasPrefix(b.GroupID, "-") || b.GroupID == "" || b.IsPrivate {
		id := strings.TrimPrefix(b.GroupID, "-")
		if b.User.ID != "" {
			id = b.User.ID
		}
		peer = "[私聊:" + id + "]"
	} else if b.GuildID != "" {
		peer = "[频道:" + b.GuildID + "/" + b.GroupID + "]"
	}
	if incoming && b.User.ID != "" {
		peer += " " + b.User.Name + "(" + b.User.ID + ")"
	}
	return message.Message{message.Text(peer)}.LogString(180)
}

func (ctx *Ctx) logSent(result H, msg message.Message) {
	if result["code"] != "0" {
		log.Errorf("[%s] → %s 发送失败 code=%q", ctx.Bot.Card().BotType, ctx.logPeer(false), result["code"])
	} else if config.LogSend && log.IsLevelEnabled(log.InfoLevel) {
		log.Infof("[%s] → %s %s", ctx.Bot.Card().BotType, ctx.logPeer(false), logBody(msg))
	}
}
