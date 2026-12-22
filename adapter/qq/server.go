package qq

import (
	"encoding/json"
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
		atme := false
		//判断@
		// if strings.Contains(raw.Content, "<@!"+c.Ready.User.ID+">") {
		// 	atme = true
		// 	raw.Content = strings.TrimSpace(strings.Replace(raw.Content, "<@!"+c.Ready.User.ID+">", "", 1))
		// 	raw.Mentions = raw.Mentions[1:]
		// }
		word := raw.Content
		at := []string{}
		msg := message.Message{}
		for _, v := range raw.Mentions {
			at = append(at, v.ID)
			before, after, found := strings.Cut(word, "<@!"+v.ID+">")
			if !found {
				before, after, found = strings.Cut(word, "<@"+v.ID+">")
			}
			if found {
				msg = append(msg, message.Text(before), message.AT(v.ID))
				word = after
			}
		}
		msg = append(msg, message.Text(word))
		word = msg.ExtractPlainText()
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
