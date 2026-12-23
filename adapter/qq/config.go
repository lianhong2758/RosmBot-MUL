package qq

import (
	"errors"
	"slices"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type Token struct {
	AppId     string `json:"AppId"`
	AppSecret string `json:"AppSecret"`
	Token     string `json:"Token"`
}

type Config struct {
	*rosm.BotCard
	BotToken   Token    `json:"token"`
	Intents    uint32   `json:"-"`           // Intents 欲接收的事件
	IntentsNum []uint32 `json:"intents"`     //按照类型填写接收事件
	ShardIndex uint16   `json:"shard_index"` //分片序号

}

// 下发的bot配置
type EventReady struct {
	Version   int     `json:"version"`
	SessionID string  `json:"session_id"`
	User      *User   `json:"user"`
	Shard     [2]byte `json:"shard"`
}

// User 用户对象
//
// https://bot.q.qq.com/wiki/develop/api/openapi/user/model.html
type User struct {
	ID               string `json:"id"`
	Username         string `json:"username"`
	Avatar           string `json:"avatar"`
	Bot              bool   `json:"bot"`
	UnionOpenid      string `json:"union_openid"`
	UnionUserAccount string `json:"union_user_account"`
}

func (c *Bot) Card() *rosm.BotCard {
	return c.BotCard
}

func LoadConfig(path string) (*Service, error) {
	c := &Config{BotCard: &rosm.BotCard{MUL: rosm.MUL{BotType: "QQ官方bot"}}, IntentsNum: []uint32{0, 1, 12, 30, 25}}
	if err := rosm.LoadBotConfig(path, c); err != nil {
		return nil, err
	}
	if c.BotToken.AppId == "" || c.BotToken.AppSecret == "" {
		return nil, errors.New("qq: 请配置 token.AppId 和 token.AppSecret，固定 Token 已停用")
	}
	return New(*c)
}

// NewConfig 保留原有入口，加载错误由 Start 返回。
func NewConfig(path string) *Service {
	c, err := LoadConfig(path)
	if err != nil {
		return &Service{Bot: &Bot{}, loadErr: err}
	}
	return c
}

func New(cfg Config) (*Service, error) {
	if cfg.BotCard == nil || cfg.BotToken.AppId == "" || cfg.BotToken.AppSecret == "" {
		return nil, errors.New("qq: missing BotCard, AppId or AppSecret")
	}
	card := *cfg.BotCard
	card.Master = slices.Clone(card.Master)
	card.BotID = cfg.BotToken.AppId
	cfg.BotCard = &card
	cfg.IntentsNum = slices.Clone(cfg.IntentsNum)
	for _, v := range cfg.IntentsNum {
		if v >= 32 {
			return nil, errors.New("qq: invalid intent")
		}
		cfg.Intents |= 1 << v
	}
	return &Service{Bot: &Bot{Config: cfg}}, nil
}
