package rosm

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"

	"github.com/lianhong2758/RosmBot-MUL/kanban"
	"github.com/lianhong2758/RosmBot-MUL/tool"
	"github.com/sirupsen/logrus"
)

// LoadConfig 按传入路径读取配置，首次使用时创建目录并写入默认值。
func LoadConfig(path string, v any) error {
	if tool.IsNotExist(path) {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		data, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(path, data, 0666)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// 覆盖型创建插件config
func CreateConfig(path string, v any) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

// 保存插件的config
func (p *PluginData) SaveConfig() {
	CreateConfig(p.DataFolder+"config.json", p.Config)
}

// adapter config 路径./config
func LoadBotConfig(name string, v any) error {
	return LoadConfig(filepath.Join("config", name), v)
}

func GetRosmConfig() *RosmConfig {
	return config
}

var config = &RosmConfig{
	LogLevel:          logrus.InfoLevel,
	LogReceive:        true,
	LogSend:           true,
	LogMessageContent: true,
	LogMaxLength:      200,
	ApiTimeout:        30,
	BotName:           []string{"雪儿", "梦雪"},
	CmdStar:           []string{"/", ""},
}

func loadFrameworkConfig(path string) error {
	if path != "" {
		if err := LoadConfig(path, config); err != nil {
			return fmt.Errorf("rosm: load %s: %w", path, err)
		}
	}
	if kanban.GetArgIsDebug() {
		logrus.SetLevel(logrus.DebugLevel)
		logrus.Debug("IN DEBUG MODE")
	} else {
		logrus.SetLevel(config.LogLevel)
	}
	return nil
}

type RosmConfig struct {
	LogLevel          logrus.Level
	LogReceive        bool
	LogSend           bool
	LogMessageContent bool
	LogMaxLength      int
	ApiTimeout        int      //s
	BotName           []string //botName
	CmdStar           []string //命令的起始标记
}

func GetRandBotName() string {
	return config.BotName[rand.IntN(len(config.BotName))]
}
