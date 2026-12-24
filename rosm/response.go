package rosm

import "github.com/lianhong2758/RosmBot-MUL/tool"

// 响应管理按会话保存开关。保留原目录和插件名，沿用已有设置。
func registerResponse(r *Registry) *PluginNode {
	p := r.Register(Plugin{
		Name:        "响应管理",
		Description: "控制机器人在当前会话中是否回应消息",
		DataFolder:  "regulate",
	})
	// 静默期间仍需接收唤醒指令。
	p.bypass = true
	return p
}

// ResponsePlugin 返回当前引擎的响应管理插件。
func (e *Engine) ResponsePlugin() *PluginNode { return e.Registry.response }

// ResponseEnabled 返回本次消息分发时读取的会话开关。
func (ctx *Ctx) ResponseEnabled() bool { return ctx.on }

// SetResponseEnabled 保存当前会话的开关，从下一条消息开始生效。
func (ctx *Ctx) SetResponseEnabled(enabled bool) error {
	e := ctx.engineOf()
	room := tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID)
	return e.db.InsertOff(e.ResponsePlugin().Name(), room, !enabled)
}
