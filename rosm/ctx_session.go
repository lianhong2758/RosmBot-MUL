package rosm

// SessionKey 可直接作为 map 键。私聊和群聊即使 ID 相同也不会共享会话。
type SessionKey struct {
	Platform, BotID, GuildID, GroupID, UserID string
	Private                                   bool
}

func (ctx *Ctx) SessionKey() SessionKey {
	k := SessionKey{GuildID: ctx.GuildID, GroupID: ctx.GroupID, UserID: ctx.User.ID, Private: ctx.IsPrivate}
	if ctx.Bot != nil {
		card := ctx.Card()
		k.Platform = card.BotType
		k.BotID = card.BotID
	}
	return k
}

func (ctx *Ctx) RoomKey() SessionKey {
	k := ctx.SessionKey()
	if !k.Private {
		k.UserID = ""
	}
	return k
}

func (ctx *Ctx) UserKey() SessionKey {
	k := ctx.SessionKey()
	return SessionKey{Platform: k.Platform, BotID: k.BotID, UserID: k.UserID}
}

func (ctx *Ctx) SameSession() Rule {
	k := ctx.SessionKey()
	return func(c *Ctx) bool { return k.UserID != "" && k == c.SessionKey() }
}

func (ctx *Ctx) SameRoom() Rule {
	k := ctx.RoomKey()
	return func(c *Ctx) bool { return k == c.RoomKey() }
}

func (ctx *Ctx) SameUser() Rule {
	k := ctx.UserKey()
	return func(c *Ctx) bool { return k.UserID != "" && k == c.UserKey() }
}
