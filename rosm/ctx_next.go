package rosm

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

// WaitNext 等待本会话下一条符合所有附加规则的消息。
func (ctx *Ctx) WaitNext(timeout time.Duration, rules ...Rule) (*Ctx, error) {
	return ctx.wait(nil, timeout, rules, AllMessage)
}

// Ask 先注册等待者，再发送问题。发送失败、超时和取消都会注销等待者。
func (ctx *Ctx) Ask(prompt string, timeout time.Duration, rules ...Rule) (*Ctx, error) {
	return ctx.wait(&prompt, timeout, rules, AllMessage)
}

func (ctx *Ctx) wait(prompt *string, timeout time.Duration, rules []Rule, kinds ...EventType) (*Ctx, error) {
	if ctx.User.ID == "" || ctx.Bot == nil {
		return nil, errors.New("rosm: missing session identity")
	}
	wait, cancel := context.WithTimeout(ctx.Context(), timeout)
	defer cancel()
	if err := wait.Err(); err != nil {
		return nil, err
	}
	filters := []Rule{ctx.SameSession(), func(*Ctx) bool { return wait.Err() == nil }}
	next, stop := ctx.getNext(kinds, true, append(filters, rules...)...)
	defer stop()
	if prompt != nil && ctx.Send(message.Text(*prompt))["code"] != "0" {
		return nil, errors.New("rosm: prompt delivery failed")
	}
	select {
	case <-wait.Done():
		return nil, wait.Err()
	case reply, ok := <-next:
		if !ok {
			return nil, context.Canceled
		}
		return reply, nil
	}
}

// Confirm 只消费明确的肯定或否定回复。
func (ctx *Ctx) Confirm(prompt string, timeout time.Duration) (bool, error) {
	answers := map[string]bool{"是": true, "确认": true, "确定": true, "y": true, "yes": true, "否": false, "取消": false, "不": false, "n": false, "no": false}
	answer := func(c *Ctx) string { return strings.ToLower(strings.TrimSpace(c.Text)) }
	reply, err := ctx.Ask(prompt, timeout, func(c *Ctx) bool { _, ok := answers[answer(c)]; return ok })
	if err != nil {
		return false, err
	}
	return answers[answer(reply)], nil
}
