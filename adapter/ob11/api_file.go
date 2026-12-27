package ob11

import (
	"cmp"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
	"github.com/tidwall/gjson"
)

// GetRecord 获取语音
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#get_record-%E8%8E%B7%E5%8F%96%E8%AF%AD%E9%9F%B3
func GetRecord(ctx *rosm.Ctx, file string, outFormat string) gjson.Result {
	return CallAction(ctx, "get_record", Params{
		"file":       file,
		"out_format": outFormat,
	}).Data
}

// GetImage 获取图片
// https://github.com/botuniverse/onebot-11/blob/master/api/public.md#get_image-%E8%8E%B7%E5%8F%96%E5%9B%BE%E7%89%87
func GetImage(ctx *rosm.Ctx, file string) gjson.Result {
	return CallAction(ctx, "get_image", Params{
		"file": file,
	}).Data
}

// OCRImage 图片OCR
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E5%9B%BE%E7%89%87ocr
func OCRImage(ctx *rosm.Ctx, file string) gjson.Result {
	return CallAction(ctx, "ocr_image", Params{
		"image": file,
	}).Data
}

// UploadGroupFile 上传群文件
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E4%B8%8A%E4%BC%A0%E7%BE%A4%E6%96%87%E4%BB%B6
//
//	msg: FILE_NOT_FOUND FILE_SYSTEM_UPLOAD_API_ERROR ...
func UploadGroupFile(ctx *rosm.Ctx, groupID int64, file, name, folder string) APIResponse {
	return CallAction(ctx, "upload_group_file", Params{
		"group_id": groupID,
		"file":     file,
		"name":     name,
		"folder":   folder,
	})
}

// UploadThisGroupFile 上传本群文件
// https://github.com/Mrs4s/go-cqhttp/blob/master/docs/cqhttp.md#%E4%B8%8A%E4%BC%A0%E7%BE%A4%E6%96%87%E4%BB%B6
//
//	msg: FILE_NOT_FOUND FILE_SYSTEM_UPLOAD_API_ERROR ...
func UploadThisGroupFile(ctx *rosm.Ctx, file, name, folder string) APIResponse {
	return UploadGroupFile(ctx, tool.Int64OrZero(ctx.GroupID), file, name, folder)
}

// GetFile 下载收到的群文件或私聊文件
//
// https://llonebot.github.io/zh-CN/develop/extends_api
func GetFile(ctx *rosm.Ctx, fileID string) gjson.Result {
	return CallAction(ctx, "get_file", Params{
		"file_id": fileID,
	}).Data
}

// ResolveAttachment 只在插件需要且消息没有直链时调用平台接口。
func (b *Bot) ResolveAttachment(ctx *rosm.Ctx, seg message.MessageSegment) string {
	d := seg.Data
	if seg.Type == "image" {
		if id := cmp.Or(d["file"], d["file_id"]); id != "" {
			return GetImage(ctx, id).Get("url").String()
		}
		return ""
	}
	id := cmp.Or(d["file_id"], d["id"])
	if id == "" {
		return ""
	}
	params := Params{"file_id": id}
	action := "get_private_file_url"
	if !ctx.IsPrivate {
		action = "get_group_file_url"
		params["group_id"] = tool.Int64OrZero(ctx.GroupID)
		params["busid"] = tool.Int64OrZero(cmp.Or(d["busid"], d["bus_id"]))
	}
	if rsp, err := Call(ctx, action, params); err == nil && rsp.Data.Get("url").String() != "" {
		return rsp.Data.Get("url").String()
	}
	return GetFile(ctx, id).Get("url").String()
}
