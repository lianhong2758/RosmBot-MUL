package ob11

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/RomiChan/websocket"
	"github.com/lianhong2758/RosmBot-MUL/adapter"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"
)

var _ rosm.Boter = (*Bot)(nil)

type Bot struct {
	card   rosm.BotCard
	selfID int64
	conn   *Conn
}

func (b *Bot) Card() *rosm.BotCard { return &b.card }

func (b *Bot) Connected() bool { return b.conn.ctx.Err() == nil }

func (b *Bot) Close() error { return b.conn.Close() }

func (b *Bot) LastActive() time.Time { return time.Unix(0, b.conn.lastActive.Load()) }

// Run 在已注册连接上等待关闭。连接读循环由 Service 唯一启动。
func (b *Bot) Run() { <-b.conn.Done() }

// 首帧既可能是生命周期事件，也可能是需要分发的第一条消息。
func (s *Service) serve(ws *websocket.Conn, release func()) (bool, error) {
	defer func() {
		if release != nil {
			release()
		}
	}()
	c := newConn(s.ctx, ws, time.Duration(s.cfg.APITimeout)*time.Second)
	stop := context.AfterFunc(s.ctx, func() { c.Close() })
	defer stop()
	defer c.Close()
	if err := ws.SetReadDeadline(time.Now().Add(s.cfg.handshake())); err != nil {
		return false, err
	}
	kind, first, err := ws.ReadMessage()
	if err != nil {
		return false, err
	}
	id := gjson.GetBytes(first, "self_id").Int()
	if kind != websocket.TextMessage || id <= 0 || !gjson.ValidBytes(first) {
		return false, errors.New("ob11: invalid handshake")
	}
	if err := ws.SetReadDeadline(time.Time{}); err != nil {
		return false, err
	}
	if release != nil {
		release()
		release = nil
	}
	c.lastActive.Store(time.Now().UnixNano())
	bot := &Bot{
		conn: c, selfID: id,
		card: rosm.BotCard{
			MUL:    rosm.MUL{BotType: BotType, BotID: strconv.FormatInt(id, 10)},
			Master: slices.Clone(s.cfg.Master),
		},
	}
	s.mu.Lock()
	if s.ctx.Err() != nil {
		s.mu.Unlock()
		return false, s.ctx.Err()
	}
	old := s.bots[id]
	s.bots[id] = bot
	adapter.RegisterBot(bot)
	if client, ok := s.driver.(*WSClient); ok {
		client.current.Store(c)
		defer client.current.CompareAndSwap(c, nil)
	}
	s.mu.Unlock()
	if old != nil {
		old.Close()
	}
	defer func() {
		c.Close()
		s.mu.Lock()
		if s.bots[id] == bot {
			delete(s.bots, id)
			adapter.Delete(bot)
		}
		s.mu.Unlock()
	}()
	select {
	case rosm.MULChan <- bot.card.MUL:
	default:
	}
	log.Infof("[ob11/%s] 账号 %d 已连接", s.cfg.Types, id)
	return true, c.readLoop(bot, first)
}
