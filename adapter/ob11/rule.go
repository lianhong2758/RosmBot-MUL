package ob11

import (
	"slices"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// 是否是主人权限
func OnlyMaster(ctx *rosm.Ctx) bool {
	return slices.Contains(ctx.Card().Master, ctx.User.ID)
}

// 群主权限以上
func OnlyOverHost(ctx *rosm.Ctx) bool {
	return OnlyMaster(ctx) || ctx.User.Role == "owner"
}

// 管理员权限以上
func OnlyOverAdministrator(ctx *rosm.Ctx) bool {
	return OnlyMaster(ctx) || ctx.User.Role == "owner" ||
		ctx.User.Role == "admin"
}

// 触发消息是否是回复消息
func OnlyReply(ctx *rosm.Ctx) bool {
	return ctx.ReplyMessageID != "" || len(ctx.ReplyMessage) > 0
}

func (c *Bot) OnlyReply(ctx *rosm.Ctx) bool {
	return OnlyReply(ctx)
}

// 主人权限
func (c *Bot) OnlyMaster(ctx *rosm.Ctx) bool {
	return OnlyMaster(ctx)
}

// 房东权限
func (c *Bot) OnlyOverHost(ctx *rosm.Ctx) bool {
	return OnlyOverHost(ctx)
}

// 管理员 未实现
func (c *Bot) OnlyOverAdministrator(ctx *rosm.Ctx) bool {
	return OnlyOverAdministrator(ctx)
}
