package rosm

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"

	"github.com/lianhong2758/RosmBot-MUL/kanban"
	"github.com/sirupsen/logrus"
)

// LoadConfig 按传入路径读取配置，首次使用时创建目录并写入默认值。
func LoadConfig(path string, v any) error {
	data, err := os.ReadFile(path)
	if err == nil {
		return json.Unmarshal(data, v)
	}
	if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return CreateConfig(path, v)
}

// CreateConfig 先写同目录临时文件，写入和关闭成功后再替换目标。
func CreateConfig(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (p *PluginNode) configPath() string { return filepath.Join(p.Folder(), "config.json") }

func (p *PluginNode) configValue() (reflect.Value, error) {
	if p.Folder() == "" {
		return reflect.Value{}, fmt.Errorf("rosm: %s requires DataFolder for Config", p.Name())
	}
	v := reflect.ValueOf(p.meta.Config)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, fmt.Errorf("rosm: %s Config must be a non-nil struct pointer", p.Name())
	}
	return v.Elem(), nil
}

// LoadConfig 在现有默认值上合并配置。解析成功后才替换原配置。
func (p *PluginNode) LoadConfig() error {
	dst, err := p.configValue()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(p.configPath())
	if os.IsNotExist(err) {
		if err = os.MkdirAll(p.Folder(), 0755); err != nil {
			return err
		}
		return p.SaveConfig()
	}
	if err != nil {
		return err
	}
	defaults, err := json.Marshal(p.meta.Config)
	if err != nil {
		return err
	}
	next := reflect.New(dst.Type())
	if err = json.Unmarshal(defaults, next.Interface()); err != nil {
		return err
	}
	if err = json.Unmarshal(data, next.Interface()); err != nil {
		return err
	}
	dst.Set(next.Elem())
	return nil
}

// SaveConfig 返回写入错误。并发访问配置时由插件持有自己的锁。
func (p *PluginNode) SaveConfig() error {
	if _, err := p.configValue(); err != nil {
		return err
	}
	return CreateConfig(p.configPath(), p.meta.Config)
}

// adapter config 路径./config
func LoadBotConfig(name string, v any) error {
	return LoadConfig(filepath.Join("config", name), v)
}

func GetRosmConfig() *RosmConfig {
	return config
}

var config = &RosmConfig{
	DBSeparateByBot:   false,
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
	DBSeparateByBot   bool // 同一平台按机器人账号区分数据库作用域与开关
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
	if len(config.BotName) == 0 {
		return "机器人"
	}
	return config.BotName[rand.IntN(len(config.BotName))]
}
