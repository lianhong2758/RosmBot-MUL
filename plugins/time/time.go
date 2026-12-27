package time

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/lianhong2758/RosmBot-MUL/adapter"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
	"github.com/robfig/cron/v3"
	"github.com/sirupsen/logrus"
)

var (
	c          = cron.New()
	jobsMu     sync.Mutex
	entryIDMap = map[string]cron.EntryID{}
)

//go:embed usage.md
var cronUsage string

func init() {
	cfg := struct{ AskTimeoutSeconds int }{60}
	en := rosm.Register(rosm.Plugin{
		Name:        "定时消息",
		Description: "按设定的时间自动执行指令",
		Config:      &cfg,
		DataFolder:  "time",
		SettingsDB:  "tasks.db",
	})
	en.OnRex(`^/记录在(.*)的指令$`).Require(rosm.Master).NoAt().Usage("/记录在<cron 表达式>的指令").Description(strings.TrimSpace(cronUsage)).Handle(func(ctx *rosm.Ctx) {
		reply, err := ctx.Ask("发送想要记录的指令:", time.Duration(cfg.AskTimeoutSeconds)*time.Second)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				ctx.Send(message.Text("时间太久了"))
			} else if !errors.Is(err, context.Canceled) {
				ctx.Send(message.Text("发送提示失败"))
			}
			return
		}
		order := reply.Text
		m := &mode{
			Key:     commandKey(ctx, order, reply.AtList),
			RoomKey: tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID),
			Types:   ctx.Card().BotType,
			Word:    order,
			Time:    ctx.Arg(1),
			UserID:  ctx.User.ID,
			BotID:   ctx.Card().BotID,
		}
		jobsMu.Lock()
		defer jobsMu.Unlock()
		id, err := c.AddFunc(m.Time, job(*m, ctx.PlatformType))
		if err != nil {
			ctx.Send(message.Text("参数不合法,ERROR: ", err))
			return
		}
		if err = TimeDB.Insert(m); err != nil {
			c.Remove(id)
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		registerJob(m.Key, id)
		ctx.Send(message.Text("记录指令成功!"))
	})
	en.OnCommand("删除指令").Require(rosm.Master).Usage("<指令>").Description("在原会话中填写原指令，保留空格和 @ 对象。例如 `删除指令 巡查`。").Handle(func(ctx *rosm.Ctx) {
		order := strings.TrimLeftFunc(ctx.Text[len(ctx.Keyword):], unicode.IsSpace)
		if order == "" {
			ctx.Send(message.Text("用法：删除指令 <指令>"))
			return
		}
		// 任务键使用原始指令，保留内部空白和换行。
		jobsMu.Lock()
		defer jobsMu.Unlock()
		key := commandKey(ctx, order, ctx.AtList)
		if id, ok := entryIDMap[key]; ok {
			if err := TimeDB.Delete(key); err != nil {
				ctx.Send(message.Text("ERROR: ", err))
				return
			}
			c.Remove(id)
			delete(entryIDMap, key)
		} else {
			ctx.Send(message.Text("未找到指令任务!"))
			return
		}
		ctx.Send(message.Text("指令删除成功!"))
	})
	en.OnStart(func() error {
		if cfg.AskTimeoutSeconds <= 0 {
			cfg.AskTimeoutSeconds = 60
		}
		if err := TimeDB.init(en.Mydb()); err != nil {
			return err
		}
		cronRun(TimeDB)
		return nil
	})
	en.OnClose(func() error {
		<-c.Stop().Done()
		return nil
	})
}

func job(m mode, platformType string) func() {
	return func() {
		ctx := adapter.NewCtxWithPad(m.Types, m.BotID, m.RoomKey)
		if ctx.Bot == nil || ctx.Card().BotID != m.BotID {
			logrus.Warn("[time] 找不到定时任务对应的机器人")
			return
		}
		restoreCommand(ctx, m)
		ctx.User.ID = m.UserID
		ctx.PlatformType = platformType
		ctx.RunWord()
	}
}

func registerJob(key string, id cron.EntryID) {
	if prev, ok := entryIDMap[key]; ok {
		c.Remove(prev)
	}
	entryIDMap[key] = id
}

func cronRun(db *model) {
	jobsMu.Lock()
	db.Range(func(i int, m *mode) bool {
		id, err := c.AddFunc(m.Time, job(*m, ""))
		if err != nil {
			logrus.Warn(err)
			return true
		}
		registerJob(m.Key, id)
		return true
	})
	jobsMu.Unlock()
	c.Start()
	logrus.Info("[time]cron任务开始执行...")
}
