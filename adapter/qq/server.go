package qq

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
)

func (c *Config) process(playload *WebsocketPayload) {
	switch playload.T {
	//私聊
	case "C2C_MESSAGE_CREATE":
		raw := new(RawPrivateMessage)
		err := json.Unmarshal(playload.D, raw)
		if err != nil {
			log.Errorln("[qq-err]", err)
			return
		}
		word := strings.TrimSpace(raw.Content)
		ctx := rosm.NewCtx(c, rosm.Event{
			IsPrivate: true,
			GroupID:   raw.Author.UserOpenid,
			User: rosm.User{
				ID: raw.Author.UserOpenid,
			},
			MessageID: raw.ID,
			Message:   message.Message{message.Text(word)}, Raw: raw, PlatformType: playload.T,
		})
		//判断@
		ctx.IsAtMe = true
		ctx.Text = word
		ctx.Dispatch()
		//群聊
	case "GROUP_AT_MESSAGE_CREATE":
		raw := new(RawGroupMessage)
		err := json.Unmarshal(playload.D, raw)
		if err != nil {
			log.Errorln("[qq-err]", err)
			return
		}
		word := strings.TrimSpace(raw.Content)
		ctx := rosm.NewCtx(c, rosm.Event{
			GroupID: raw.GroupID,
			User: rosm.User{
				ID:   raw.Author.ID,
				Name: raw.Author.ID[max(0, len(raw.Author.ID)-8):],
			},
			MessageID: raw.ID,
			Message:   message.Message{message.Text(word)}, Raw: raw, PlatformType: playload.T,
		})

		//判断@
		ctx.IsAtMe = true
		ctx.Text = strings.TrimSpace(word)
		ctx.Dispatch()
		//频道私聊
		//文字子频道@机器人
		//文字子频道全量消息（私域）
	case "DIRECT_MESSAGE_CREATE", "AT_MESSAGE_CREATE", "MESSAGE_CREATE":
		raw := new(RawGuildMessage)
		err := json.Unmarshal(playload.D, raw)
		if err != nil {
			log.Errorln("[info]", err)
			return
		}
		msg, atme := guildMessage(raw, c.Ready.User.ID)
		word, at := rosm.MatchText(msg, nil)
		ctx := rosm.NewCtx(c, rosm.Event{
			IsPrivate: playload.T == "DIRECT_MESSAGE_CREATE",
			GroupID:   raw.ChannelID,
			GuildID:   raw.GuildID,
			AtList:    at,
			User: rosm.User{
				Name: raw.Author.Username,
				ID:   raw.Author.ID,
			},
			Text:      word,
			IsAtMe:    atme,
			MessageID: raw.ID,
			Message:   msg, Raw: raw, PlatformType: playload.T, ReplyID: raw.MessageReference.MessageID,
		})
		ctx.Dispatch()
	}
}

// 只识别平台声明的目标，按正文顺序保留重复 At。
var guildAt = regexp.MustCompile("<@!?([^<>[:space:]]+)>")

func guildMessage(raw *RawGuildMessage, self string) (message.Message, bool) {
	known := make(map[string]bool, len(raw.Mentions))
	for _, target := range raw.Mentions {
		known[target.ID] = true
	}
	var msg message.Message
	start := 0
	for _, pos := range guildAt.FindAllStringSubmatchIndex(raw.Content, -1) {
		id := raw.Content[pos[2]:pos[3]]
		if !known[id] {
			continue
		}
		if pos[0] > start {
			msg = append(msg, message.Text(raw.Content[start:pos[0]]))
		}
		msg = append(msg, message.AT(id))
		start = pos[1]
	}
	if start < len(raw.Content) {
		msg = append(msg, message.Text(raw.Content[start:]))
	}
	return rosm.StripBotPrefix(msg, self, rosm.GetRosmConfig().BotName)
}
