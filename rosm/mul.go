package rosm

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
)

type H = message.H

// Bot 只描述账号能力。启动和关闭由 Adapter 负责。
type Bot interface {
	//Bot信息查询
	Card() *BotCard

	BotRuler
	BotCaller
}

// BotRuler rule的实现,如果不存在,适配器需要设置函数返回false
type BotRuler interface {
	//判断回复消息
	OnlyReply(*Ctx) bool
	//判断主人
	OnlyMaster(*Ctx) bool
	//判断群主等
	OnlyOverHost(*Ctx) bool
	//判断管理员
	OnlyOverAdministrator(*Ctx) bool
}

// 接口调用
type BotCaller interface {
	//发送消息
	BotSend(*Ctx, ...message.MessageSegment) H
	//特殊的发送格式
	BotSendCustom(*Ctx, any) H
	//头像获取
	GetPortraitURI(*Ctx) string
}

type BotCard struct {
	MUL
	Master []string `json:"master_id"`
}

type Boter = Bot

type MUL struct {
	BotType string `json:"bot_type"`
	BotID   string `json:"bot_id,omitempty"`
}
