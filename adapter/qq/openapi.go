package qq

import (
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func invoke(ctx *rosm.Ctx, method, path string, body, out any) error {
	c, ok := ctx.Bot.(*Config)
	if !ok || c == nil {
		return errors.New("qq: invalid bot")
	}
	return c.call(ctx.Context(), method, path, body, out)
}

func GetGuildUser(ctx *rosm.Ctx, uid string) (*GuildUser, error) {
	var r GuildUser
	err := invoke(ctx, "GET", fmt.Sprintf(urlGuildGetUser, url.PathEscape(ctx.GuildID), url.PathEscape(uid)), nil, &r)
	return &r, err
}

func UpFile(ctx *rosm.Ctx, src string, types int) (*UpFileResult, error) {
	_, path := route(ctx)
	if path == "" {
		return nil, errors.New("qq: unsupported media target")
	}
	var r UpFileResult
	if err := invoke(ctx, "POST", path, H{"file_type": types, "url": src, "srv_send_msg": false}, &r); err != nil {
		return nil, err
	}
	if r.FileINFO == "" {
		return nil, errors.New("qq: missing file_info")
	}
	return &r, nil
}

func NewDms(ctx *rosm.Ctx, userID, guildID string) (string, string, error) {
	var r struct {
		Guild   string `json:"guild_id"`
		Channel string `json:"channel_id"`
	}
	if err := invoke(ctx, "POST", urlDMS, H{"recipient_id": userID, "source_guild_id": guildID}, &r); err != nil {
		return "", "", err
	}
	if r.Guild == "" || r.Channel == "" {
		return "", "", errors.New("qq: incomplete DM response")
	}
	return r.Guild, r.Channel, nil
}

func ChannelsDeleteMessage(ctx *rosm.Ctx, MessageID string, hide string) error {
	return invoke(ctx, "DELETE", fmt.Sprintf(urlDeleteMessage, url.PathEscape(ctx.GroupID), url.PathEscape(MessageID), url.PathEscape(hide)), nil, nil)
}

func DmsDeleteMessage(ctx *rosm.Ctx, GuildID, MessageID string, hide string) error {
	return invoke(ctx, "DELETE", fmt.Sprintf(urlDmsDeleteMessage, url.PathEscape(GuildID), url.PathEscape(MessageID), url.PathEscape(hide)), nil, nil)
}

func UserDeleteMessage(ctx *rosm.Ctx, MessageID, openid string) error {
	return invoke(ctx, "DELETE", fmt.Sprintf(urlDeleteUserMessage, url.PathEscape(openid), url.PathEscape(MessageID)), nil, nil)
}

func GroupDeleteMessage(ctx *rosm.Ctx, MessageID, group_openid string) error {
	return invoke(ctx, "DELETE", fmt.Sprintf(urlDeleteGroupMessage, url.PathEscape(group_openid), url.PathEscape(MessageID)), nil, nil)
}

type GuildUser struct {
	User struct {
		ID               string `json:"id"`
		Username         string `json:"username"`
		Avatar           string `json:"avatar"`
		Bot              bool   `json:"bot"`
		UnionOpenid      string `json:"union_openid"`
		UnionUserAccount string `json:"union_user_account"`
	} `json:"user"`
	Nick     string    `json:"nick"`
	Roles    []string  `json:"roles"`
	JoinedAt time.Time `json:"joined_at"`
}

type UpFileResult struct {
	UUID     string `json:"file_uuid"` //文件 ID
	FileINFO string `json:"file_info"` //文件信息，用于发消息接口的 media 字段使用
	TTL      int    `json:"ttl"`       //有效期，表示剩余多少秒到期，到期后 file_info 失效，当等于 0 时，表示可长期使用
}
