package ob11

import (
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/tidwall/gjson"
)

// GetLoginInfo 获取登录号信息
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#get_login_info-%E8%8E%B7%E5%8F%96%E7%99%BB%E5%BD%95%E5%8F%B7%E4%BF%A1%E6%81%AF
func GetLoginInfo(ctx *rosm.Ctx) gjson.Result {
	return CallAction(ctx, "get_login_info", Params{}).Data
}

// GetVersionInfo 获取运行状态
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#get_status-%E8%8E%B7%E5%8F%96%E8%BF%90%E8%A1%8C%E7%8A%B6%E6%80%81
func GetVersionInfo(ctx *rosm.Ctx) gjson.Result {
	return CallAction(ctx, "get_version_info", Params{}).Data
}

// GetOnlineClients 获取当前账号在线客户端列表
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E8%8E%B7%E5%8F%96%E5%BD%93%E5%89%8D%E8%B4%A6%E5%8F%B7%E5%9C%A8%E7%BA%BF%E5%AE%A2%E6%88%B7%E7%AB%AF%E5%88%97%E8%A1%A8
func GetOnlineClients(ctx *rosm.Ctx, noCache bool) gjson.Result {
	return CallAction(ctx, "get_online_clients", Params{
		"no_cache": noCache,
	}).Data
}

// GetWordSlices 获取中文分词
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E8%8E%B7%E5%8F%96%E4%B8%AD%E6%96%87%E5%88%86%E8%AF%8D
func GetWordSlices(ctx *rosm.Ctx, content string) gjson.Result {
	return CallAction(ctx, ".get_word_slices", Params{
		"content": content,
	}).Data
}
