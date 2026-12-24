package lc

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	en := rosm.Register(rosm.Plugin{
		Name:        "lc",
		Description: "查看力扣每日一题，按难度随机选题",
	})
	en.OnWord("每日一题").Handle(func(ctx *rosm.Ctx) {
		err := GetCsrftoken()
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		today, err := GetTodayTopic()
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		titleSlug := today.Get("data.todayRecord.0.question.titleSlug").String()
		onetopic, err := GetOneTopic(titleSlug)
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Text(fmt.Sprintf("ID:%d Title:%s 难度:%s\n题目:%slink:%s",
			onetopic.Get("data.question.questionFrontendId").Int(),
			onetopic.Get("data.question.translatedTitle").String(),
			onetopic.Get("data.question.difficulty").String(),
			ProcessContent(onetopic),
			"https://leetcode.cn/problems/"+titleSlug,
		)))
	})
	en.OnCommand("rlc", "随机lc").Usage("[e/m/h]").Handle(func(ctx *rosm.Ctx) {
		difficulty := ctx.Arg(1)
		if len(ctx.Match) > 2 || (difficulty != "" && (len(difficulty) != 1 || !strings.Contains("EeMmHh", difficulty))) {
			ctx.Send(message.Text("用法：rlc [e/m/h]"))
			return
		}
		randomTopic(ctx, difficulty)
	})
	for _, level := range []string{"e", "E", "m", "M", "h", "H"} {
		en.OnWord("rlc"+level, "随机lc"+level).Hidden().Handle(func(ctx *rosm.Ctx) { randomTopic(ctx, level) })
	}
}

func randomTopic(ctx *rosm.Ctx, difficulty string) {
	err := GetCsrftoken()
	if err != nil {
		ctx.Send(message.Text("ERROR: ", err))
		return
	}
	//先rand一个起始id
	var id int
	switch difficulty {
	case "":
		id = rand.IntN(3500)
	case "E", "e":
		id = rand.IntN(900)
		difficulty = "EASY"
	case "M", "m":
		id = rand.IntN(1900)
		difficulty = "MEDIUM"
	case "H", "h":
		id = rand.IntN(800)
		difficulty = "HARD"
	}
	r, err := GetTopicList(id, difficulty)
	if err != nil {
		ctx.Send(message.Text("ERROR: ", err))
		return
	}
	var title string
	for _, value := range r.Get("data").Get("problemsetQuestionList").Get("questions").Array() {
		v := value.Map()
		// 判断是否是要付费
		if !v["paidOnly"].Bool() {
			title = v["titleSlug"].String()
			break
		}
	}
	onetopic, err := GetOneTopic(title)
	if err != nil {
		ctx.Send(message.Text("ERROR: ", err))
		return
	}
	ctx.Send(message.Text(fmt.Sprintf("ID:%d Title:%s 难度:%s\n题目:%slink:%s",
		onetopic.Get("data.question.questionFrontendId").Int(),
		onetopic.Get("data.question.translatedTitle").String(),
		onetopic.Get("data.question.difficulty").String(),
		ProcessContent(onetopic),
		"https://leetcode.cn/problems/"+title,
	)))
}
