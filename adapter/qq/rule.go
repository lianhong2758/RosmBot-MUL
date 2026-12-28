package qq

import (
	"slices"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func (c *Bot) OnlyReply(ctx *rosm.Ctx) bool {
	return ctx.ReplyMessageID != "" || len(ctx.ReplyMessage) > 0
}

// 群和私聊使用平台返回的 OpenID，频道使用用户 ID。仅信任显式配置的账号。
func (c *Bot) OnlyMaster(ctx *rosm.Ctx) bool {
	return ctx != nil && ctx.User.ID != "" && c.BotCard != nil && slices.Contains(c.Master, ctx.User.ID)
}

// 群主权限 未实现
func (c *Bot) OnlyOverHost(ctx *rosm.Ctx) bool {
	return c.OnlyMaster(ctx)
}

// 管理员 未实现
func (c *Bot) OnlyOverAdministrator(ctx *rosm.Ctx) bool {
	return c.OnlyMaster(ctx)
}
