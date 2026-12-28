package rosm

func (ctx *Ctx) IsMaster() bool { return ctx.Bot != nil && ctx.Bot.OnlyMaster(ctx) }

// IsOwner 和 IsAdmin 沿用适配器的权限等级，包括更高权限。
func (ctx *Ctx) IsOwner() bool { return ctx.Bot != nil && ctx.Bot.OnlyOverHost(ctx) }

func (ctx *Ctx) IsAdmin() bool { return ctx.Bot != nil && ctx.Bot.OnlyOverAdministrator(ctx) }

func (ctx *Ctx) IsReply() bool {
	return ctx.ReplyMessageID != "" || len(ctx.ReplyMessage) > 0 || (ctx.Bot != nil && ctx.Bot.OnlyReply(ctx))
}

func (ctx *Ctx) IsGroup() bool { return !ctx.IsPrivate && ctx.GroupID != "" && ctx.GuildID == "" }
