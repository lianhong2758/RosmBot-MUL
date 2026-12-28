package ob11

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/tidwall/gjson"
)

// SendGroupMessage 发送群消息
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#send_group_msg-%E5%8F%91%E9%80%81%E7%BE%A4%E6%B6%88%E6%81%AF
func SendGroupMessage(ctx *rosm.Ctx, groupID int64, message interface{}) int64 {
	rsp := CallAction(ctx, "send_group_msg", Params{ // 调用并保存返回值
		"group_id": groupID,
		"message":  message,
	}).Data.Get("message_id")
	if rsp.Exists() {
		return rsp.Int()
	}
	return 0 // 无法获取返回值
}

// SendPrivateMessage 发送私聊消息
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#send_private_msg-%E5%8F%91%E9%80%81%E7%A7%81%E8%81%8A%E6%B6%88%E6%81%AF
func SendPrivateMessage(ctx *rosm.Ctx, userID int64, message interface{}) int64 {
	rsp := CallAction(ctx, "send_private_msg", Params{
		"user_id": userID,
		"message": message,
	}).Data.Get("message_id")
	if rsp.Exists() {
		return rsp.Int()
	}
	return 0 // 无法获取返回值
}

// SendGroupForwardMessage 发送合并转发(群)
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E5%9B%BE%E7%89%87ocr
func SendGroupForwardMessage(ctx *rosm.Ctx, groupID int64, message message.Message) gjson.Result {
	return CallAction(ctx, "send_group_forward_msg", Params{
		"group_id": groupID,
		"messages": message,
	}).Data
}

// SendPrivateForwardMessage 发送合并转发(私聊)
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E5%9B%BE%E7%89%87ocr
func SendPrivateForwardMessage(ctx *rosm.Ctx, userID int64, message message.Message) gjson.Result {
	return CallAction(ctx, "send_private_forward_msg", Params{
		"user_id":  userID,
		"messages": message,
	}).Data
}

// ForwardFriendSingleMessage 转发单条消息到好友
//
// https://llonebot.github.io/zh-CN/develop/extends_api
func ForwardFriendSingleMessage(ctx *rosm.Ctx, userID int64, messageID interface{}) APIResponse {
	return CallAction(ctx, "forward_friend_single_msg", Params{
		"user_id":    userID,
		"message_id": messageID,
	})
}

// ForwardGroupSingleMessage 转发单条消息到群
//
// https://llonebot.github.io/zh-CN/develop/extends_api
func ForwardGroupSingleMessage(ctx *rosm.Ctx, groupID int64, messageID interface{}) APIResponse {
	return CallAction(ctx, "forward_group_single_msg", Params{
		"group_id":   groupID,
		"message_id": messageID,
	})
}

// SetMessageEmojiLike 发送表情回应
//
// https://llonebot.github.io/zh-CN/develop/extends_api
//
// emoji_id 参考 https://bot.q.qq.com/wiki/develop/api-v2/openapi/emoji/model.html#EmojiType
func SetMessageEmojiLike(ctx *rosm.Ctx, messageID interface{}, emojiID rune) error {
	rsp, err := Call(ctx, "set_msg_emoji_like", Params{
		"message_id": messageID,
		"emoji_id":   strconv.Itoa(int(emojiID)),
	})
	if err != nil {
		return err
	}
	ret := rsp.Data.Get("errMsg").Str
	if ret != "" {
		return errors.New(ret)
	}
	return nil
}

// DeleteMessage 撤回消息
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#delete_msg-%E6%92%A4%E5%9B%9E%E6%B6%88%E6%81%AF
//
//nolint:interfacer
func DeleteMessage(ctx *rosm.Ctx, messageID string) {
	CallAction(ctx, "delete_msg", Params{
		"message_id": messageID,
	})
}

// ResolveReply 只解析引用的消息段，不依赖发送者资料。
func (b *Bot) ResolveReply(ctx *rosm.Ctx) message.Message {
	params := Params{"message_id": ctx.ReplyMessageID}
	if id, err := strconv.ParseInt(ctx.ReplyMessageID, 10, 64); err == nil && ctx.GuildID == "" {
		params["message_id"] = id
	}
	rsp, err := Call(ctx, "get_msg", params)
	if err != nil {
		return nil
	}
	segments := ParseMessage([]byte(rsp.Data.Get("message").Raw))
	// 部分实现仅在 raw_message 中返回原文，优先保留结构化消息中的附件。
	if raw := rsp.Data.Get("raw_message").String(); raw != "" {
		if len(segments) == 0 {
			return ParseMessageFromString(raw)
		}
		if body, _ := rosm.MatchText(segments, nil); body == "" {
			if text, _ := rosm.MatchText(ParseMessageFromString(raw), nil); text != "" {
				segments = append(segments, message.Text(text))
			}
		}
	}
	return segments
}

// GetMessage 获取消息
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#get_msg-%E8%8E%B7%E5%8F%96%E6%B6%88%E6%81%AF
//
//nolint:interfacer
func GetMessage(ctx *rosm.Ctx, messageID string) MessageContent {
	rsp := CallAction(ctx, "get_msg", Params{
		"message_id": messageID,
	}).Data
	m := MessageContent{
		Elements:    ParseMessage([]byte(rsp.Get("message").Raw)),
		MessageId:   rsp.Get("message_id").String(),
		MessageType: rsp.Get("message_type").String(),
		Sender:      &User{},
	}
	err := json.Unmarshal([]byte(rsp.Get("sender").Raw), m.Sender)
	if err != nil {
		return MessageContent{}
	}
	return m
}

// GetForwardMessage 获取合并转发消息
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#get_forward_msg-%E8%8E%B7%E5%8F%96%E5%90%88%E5%B9%B6%E8%BD%AC%E5%8F%91%E6%B6%88%E6%81%AF
func GetForwardMessage(ctx *rosm.Ctx, id string) gjson.Result {
	rsp := CallAction(ctx, "get_forward_msg", Params{
		"id": id,
	}).Data
	return rsp
}

// MarkMessageAsRead 标记消息已读
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E6%A0%87%E8%AE%B0%E6%B6%88%E6%81%AF%E5%B7%B2%E8%AF%BB
func MarkMessageAsRead(ctx *rosm.Ctx, messageID int64) APIResponse {
	return CallAction(ctx, "mark_msg_as_read", Params{
		"message_id": messageID,
	})
}

// MarkThisMessageAsRead 标记本消息已读
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E6%A0%87%E8%AE%B0%E6%B6%88%E6%81%AF%E5%B7%B2%E8%AF%BB
func MarkThisMessageAsRead(ctx *rosm.Ctx) APIResponse {
	return CallAction(ctx, "mark_msg_as_read", Params{
		"message_id": ctx.MessageID[0],
	})
}

// SendGuildChannelMessage 发送频道消息
func SendGuildChannelMessage(ctx *rosm.Ctx, guildID, channelID string, message interface{}) string {
	rsp := CallAction(ctx, "send_guild_channel_msg", Params{
		"guild_id":   guildID,
		"channel_id": channelID,
		"message":    message,
	}).Data.Get("message_id")
	if rsp.Exists() {
		return rsp.String()
	}
	return "0" // 无法获取返回值
}
