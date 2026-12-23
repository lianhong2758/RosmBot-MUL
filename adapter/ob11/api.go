package ob11

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
)

// Call 将请求固定到产生当前事件的机器人连接。
func Call(ctx *rosm.Ctx, action string, params Params) (APIResponse, error) {
	if ctx == nil {
		return APIResponse{}, errors.New("ob11: missing context")
	}
	b, ok := ctx.Bot.(*Bot)
	if !ok || b == nil || b.conn == nil {
		return APIResponse{}, errors.New("ob11: no bot connection")
	}
	if params == nil {
		params = Params{}
	}
	start := time.Now()
	rsp, err := b.conn.Call(ctx.Context(), APIRequest{Action: action, Params: params})
	log.Debugf("[ob11] %s 账号=%d 耗时=%s", action, b.selfID, time.Since(start))
	if err != nil {
		return rsp, fmt.Errorf("%s: %w", action, err)
	}
	if rsp.RetCode != 0 || rsp.Status == "failed" {
		return rsp, fmt.Errorf("%s: retcode=%d %s %s", action, rsp.RetCode, rsp.Msg, rsp.Wording)
	}
	return rsp, nil
}

func CallAs[T any](ctx *rosm.Ctx, action string, params Params) (T, error) {
	var value T
	rsp, err := Call(ctx, action, params)
	if err != nil {
		return value, err
	}
	if err = json.Unmarshal([]byte(rsp.Data.Raw), &value); err != nil {
		return value, fmt.Errorf("%s: decode data: %w", action, err)
	}
	return value, nil
}

// CallAction 兼容已有插件，传输失败也返回非零 RetCode。
func CallAction(ctx *rosm.Ctx, action string, params Params) APIResponse {
	rsp, err := Call(ctx, action, params)
	if err != nil {
		log.Error("[ob11] ", err)
		if rsp.RetCode == 0 {
			rsp.RetCode = -1
		}
		rsp.Status = "failed"
		if rsp.Msg == "" {
			rsp.Msg = err.Error()
		}
	}
	return rsp
}
