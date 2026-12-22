package chatgpt

import (
	"context"
	"hash/fnv"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/FloatTech/ttl"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
)

type sessionKey struct {
	platform string
	bot      string
	group    string
	user     string
}

var cache = ttl.NewCache[sessionKey, []chatMessage](time.Minute * 15)

// 固定数量的锁避免为每个用户永久保留锁对象。
var sessionLocks [128]sync.Mutex

func lockSession(key sessionKey) func() {
	h := fnv.New32a()
	for _, part := range []string{key.platform, key.bot, key.group, key.user} {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	mu := &sessionLocks[h.Sum32()%uint32(len(sessionLocks))]
	mu.Lock()
	return mu.Unlock
}

func init() {
	en := rosm.Register(&rosm.PluginData{
		Name: "chatgpt",
		Help: "- // [对话内容]\n" +
			"主人权限:\n" +
			"- 设置OpenAI apikey xxx\n" +
			"- (添加|删除)预设 x xx\n" +
			"- 设置预设 x\n" +
			"- 查看预设 xx",
		DataFolder: "chatgpt",
		Config:     &config,
	})

	//预设存储文件夹
	if tool.IsNotExist(en.DataFolder + "preset") {
		_ = os.MkdirAll(en.DataFolder+"preset", 0755)
	}

	getPrese := func(presetName string) (prese string, err error) {
		if presetName == "" {
			return "", nil
		}
		if tool.IsExist(en.DataFolder + "preset" + "/" + presetName + ".txt") {
			contentb, err := os.ReadFile(en.DataFolder + "preset" + "/" + presetName + ".txt")
			if err != nil {
				return "", err
			}
			return tool.BytesToString(contentb), nil
		}
		return "", nil
	}

	en.OnRex(`^(?:chatgpt|//)([\s\S]*)$`).Handle(func(ctx *rosm.Ctx) {
		var messages []chatMessage
		args := ctx.Being.ResultWord[1]
		key := sessionKey{
			platform: ctx.Bot.Card().BotType,
			bot:      ctx.Bot.Card().BotID,
			group:    tool.MergePadString(ctx.Being.GroupID, ctx.Being.GuildID),
			user:     ctx.Being.User.ID,
		}
		unlock := lockSession(key)
		defer unlock()
		if args == "reset" || args == "重置记忆" {
			cache.Delete(key)
			ctx.Send(message.Text("已清除上下文！"))
			return
		}
		//未获取到
		if len(cache.Get(key)) == 0 {
			presetName, _ := rosm.PluginDB.FindString(en.Name, tool.MergePadString(ctx.Being.GroupID, ctx.Being.GuildID))
			prese, err := getPrese(presetName)
			if err != nil {
				ctx.Send(message.Text("ERROR: ", err))
				return
			}
			messages =
				[]chatMessage{{
					Role:    "system",
					Content: prese, //这里写预设
				}, {
					Role:    "user",
					Content: args,
				}}
		} else {
			messages = append(append([]chatMessage(nil), cache.Get(key)...), chatMessage{
				Role:    "user",
				Content: args,
			})
		}
		cfg := configSnapshot()
		turn, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Tools.TurnTimeoutSeconds)*time.Second)
		defer cancel()
		result, err := runAgent(turn, ctx, messages, cfg)
		if err != nil {
			ctx.Send(message.Text("请求ChatGPT失败: ", err))
			return
		}
		cache.Set(key, result.Messages)
		ctx.Send(message.Reply(), message.Text(result.Reply, "\n本次消耗token: ", result.Usage.PromptTokens, "+", result.Usage.CompletionTokens, "=", result.Usage.TotalTokens))
	})

	en.OnRex(`^设置\s*OpenAI\s*apikey\s*(.*)$`).SetRule(rosm.OnlyMaster()).Handle(func(ctx *rosm.Ctx) {
		configMu.Lock()
		config.Apikey = ctx.Being.ResultWord[1]
		en.SaveConfig()
		configMu.Unlock()
		ctx.Send(message.Text("设置成功"))
	})
	en.OnRex(`^(删除|添加)预设\s*(\S+)\s+(.*)$`).SetRule(rosm.OnlyMaster()).Handle(func(ctx *rosm.Ctx) {
		modename := ctx.Being.ResultWord[2]
		content := ctx.Being.ResultWord[3]
		if ctx.Being.ResultWord[1] == "添加" {
			f, err := os.Create(en.DataFolder + "preset" + "/" + modename + ".txt")
			if err != nil {
				ctx.Send(message.Text("ERROR: ", err))
				return
			}
			defer f.Close()
			_, err = f.WriteString(content)
			if err != nil {
				ctx.Send(message.Text("ERROR: ", err))
				return
			}
			ctx.Send(message.Text("添加预设`", modename, "`成功"))
			return
		}
		err := os.Remove(en.DataFolder + "preset" + "/" + modename + ".txt")
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Text("删除预设`", modename, "`成功"))
	})
	en.OnRex(`^设置预设\s*(\S+)`).SetRule(rosm.OnlyMaster()).Handle(func(ctx *rosm.Ctx) {
		presetName := ctx.Being.ResultWord[1]
		contentfile := en.DataFolder + "preset" + "/" + ctx.Being.ResultWord[1] + ".txt"
		if tool.IsExist(contentfile) {
			//记录预设名
			rosm.PluginDB.InsertString(en.Name, tool.MergePadString(ctx.Being.GroupID, ctx.Being.GuildID), presetName)
			ctx.Send(message.Text("设置预设`", presetName, "`成功"))
		} else {
			ctx.Send(message.Text("设置预设`", presetName, "`失败: 预设不存在"))
		}
	})
	en.OnRex(`^删除本群预设$`).SetRule(rosm.OnlyMaster()).Handle(func(ctx *rosm.Ctx) {
		_ = rosm.PluginDB.InsertString(en.Name, tool.MergePadString(ctx.Being.GroupID, ctx.Being.GuildID), "")
		ctx.Send(message.Text(message.Text("删除预设成功")))
	})
	en.OnRex(`^查看预设\s*(\S+)$`).SetRule(rosm.OnlyMaster()).Handle(func(ctx *rosm.Ctx) {
		if ctx.Being.ResultWord[1] == "列表" {
			lists := []string{}
			files, _ := os.ReadDir(en.DataFolder + "preset")
			for _, file := range files {
				lists = append(lists, file.Name())
			}
			if len(lists) == 0 {
				ctx.Send(message.Reply(), message.Text("当前没有任何预设"))
				return
			}
			ctx.Send(message.Text("当前所有预设:\n", strings.Join(lists, "\n")))
			return
		}
		prese, err := getPrese(ctx.Being.ResultWord[1])
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Text("预设`", ctx.Being.ResultWord[1], "`:\n", prese))
	})
}
