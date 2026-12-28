package test

import (
	"time"

	"github.com/lianhong2758/RosmBot-MUL/adapter/ob11"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/sirupsen/logrus"
)

func init() {
	en := rosm.Register(rosm.Plugin{
		Name:        "撤回消息",
		Description: "在 OneBot 平台撤回指定消息",
	})
	en.OnWord("撤回").MUL(ob11.BotType).Require(rosm.Master).NoAt().Guard(rosm.OnlyReply()).Handle(func(ctx *rosm.Ctx) {
		if ctx.ReplyMessageID == "" {
			return
		}
		ob11.DeleteMessage(ctx, ctx.ReplyMessageID)
		ob11.DeleteMessage(ctx, ctx.MessageID)
		logrus.Info("[delete]撤回消息", ctx.ReplyMessageID, " - ", ctx.MessageID)
	})
	//跟随撤回
	en.OnNoticeWithType(rosm.FriendRecall, rosm.GroupRecall).MUL(ob11.BotType).Handle(func(ctx *rosm.Ctx) {
		id := ctx.MessageID
		if sids := rosm.GetMessageIDFormMapCache(id); len(sids) > 0 {
			for _, sid := range sids {
				select {
				case <-ctx.Done():
					return
				case <-time.After(2 * time.Second):
				}
				ob11.DeleteMessage(ctx, sid)
				logrus.Info("[delete]跟随撤回消息", ctx.MessageID, " - ", sid)
			}
		}
	})
}
