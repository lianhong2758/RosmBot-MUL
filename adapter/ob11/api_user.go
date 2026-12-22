package ob11

import (
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
	"github.com/tidwall/gjson"
)

// CardOrNickName 从 uid 获取群名片，如果没有则获取昵称
func CardOrNickName(ctx *rosm.Ctx, uid int64) (name string) {
	name = GetGroupMemberInfo(ctx, tool.StringToInt64(ctx.GroupID), uid, false).Get("card").String()
	if name == "" {
		name = GetStrangerInfo(ctx, uid, false).Get("nickname").String()
	}
	return
}

// SendLike 发送好友赞
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#send_like-%E5%8F%91%E9%80%81%E5%A5%BD%E5%8F%8B%E8%B5%9E
func SendLike(ctx *rosm.Ctx, userID int64, times int) {
	CallAction(ctx, "send_like", Params{
		"user_id": userID,
		"times":   times,
	})
}

// GetStrangerInfo 获取陌生人信息
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#get_stranger_info-%E8%8E%B7%E5%8F%96%E9%99%8C%E7%94%9F%E4%BA%BA%E4%BF%A1%E6%81%AF
func GetStrangerInfo(ctx *rosm.Ctx, userID int64, noCache bool) gjson.Result {
	return CallAction(ctx, "get_stranger_info", Params{
		"user_id":  userID,
		"no_cache": noCache,
	}).Data
}

// GetFriendList 获取好友列表
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#get_friend_list-%E8%8E%B7%E5%8F%96%E5%A5%BD%E5%8F%8B%E5%88%97%E8%A1%A8
func GetFriendList(ctx *rosm.Ctx) gjson.Result {
	return CallAction(ctx, "get_friend_list", Params{}).Data
}

// SetMyAvatar 设置我的头像
// https://llonebot.github.io/zh-CN/develop/extends_api
func SetMyAvatar(ctx *rosm.Ctx, file string) APIResponse {
	return CallAction(ctx, "set_qq_avatar", Params{
		"file": file,
	})
}
