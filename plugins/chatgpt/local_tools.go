package chatgpt

import (
	"fmt"
	"sort"
	"sync"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// LocalTool 为已经通过 rosm.RegisterFunc 公开的函数提供模型侧说明。
// Plugin 对应 PluginData.Name；公共基础函数可以留空。
type LocalTool struct {
	Name        string
	Description string
	Plugin      string
	MasterOnly  bool
	// Prepare 可校验参数或从真实消息上下文绑定身份；不能信任模型提供的身份。
	Prepare func(*rosm.Ctx, []string) ([]string, error)
}

var localTools = struct {
	sync.RWMutex
	items map[string]LocalTool
}{items: make(map[string]LocalTool)}

// RegisterLocalTool 不执行插件代码，也不依赖其他插件的 init 顺序。
// 使用者还需将 Name 加入配置 Tools.LocalAllow。
func RegisterLocalTool(tool LocalTool) error {
	if tool.Name == "" || tool.Description == "" {
		return fmt.Errorf("local tool name and description are required")
	}
	localTools.Lock()
	defer localTools.Unlock()
	if _, exists := localTools.items[tool.Name]; exists {
		return fmt.Errorf("local tool %q already registered", tool.Name)
	}
	localTools.items[tool.Name] = tool
	return nil
}

func localToolSnapshot() []LocalTool {
	localTools.RLock()
	defer localTools.RUnlock()
	items := make([]LocalTool, 0, len(localTools.items))
	for _, tool := range localTools.items {
		items = append(items, tool)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items
}

func (tool LocalTool) authorize(ctx *rosm.Ctx) error {
	if tool.MasterOnly && (ctx == nil || ctx.Bot == nil || !rosm.OnlyMaster()(ctx)) {
		return fmt.Errorf("tool requires bot master permission")
	}
	if tool.Plugin != "" {
		plugin, ok := rosm.GetPlugins()[tool.Plugin]
		if !ok || ctx == nil || ctx.Being == nil || !rosm.PluginIsOn(plugin)(ctx) {
			return fmt.Errorf("plugin %q is unavailable or disabled", tool.Plugin)
		}
	}
	return nil
}

func init() {
	tools := []LocalTool{
		{Name: "public.font.get", Description: "获取字体文件路径。args=[字体名]。字体名可用 regular,bold,sakura,consolas,syumatu,nisi,violet,glow,impact,hachimarupop,maoken,dir。"},
		{Name: "public.draw.pic", Description: "将文字渲染成图片并发送给当前用户。args=[文字,字体名]，默认建议 maoken；文字最多4000字符。"},
		{Name: "public.draw.shake", Description: "将文字渲染成抖动GIF并发送给当前用户。args=[文字,字体名]，默认建议 maoken；文字最多4000字符。"},
		{Name: "public.wallet.get", Description: "查询当前对话用户的钱包余额。args=[]，用户身份由程序绑定。", Prepare: func(ctx *rosm.Ctx, args []string) ([]string, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("expected empty args; user identity is supplied by the bot")
			}
			if ctx == nil || ctx.Being == nil || ctx.Being.User == nil {
				return nil, fmt.Errorf("missing current user")
			}
			return []string{ctx.Being.User.ID}, nil
		}},
		{Name: "public.wallet.add", MasterOnly: true, Description: "主人权限：增减钱包余额。args=[uid,整数变动金额]。"},
		{Name: "public.wallet.list", MasterOnly: true, Description: "主人权限：查询指定用户钱包排序。args=[asc或desc,uid1,uid2,...]。"},
	}
	for _, tool := range tools {
		if err := RegisterLocalTool(tool); err != nil {
			panic(err)
		}
	}
}
