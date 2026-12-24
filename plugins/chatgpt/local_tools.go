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
	if !extensionTurn(ctx) {
		return fmt.Errorf("tool requires bot master permission")
	}
	if tool.Plugin != "" {
		plugin, ok := rosm.GetPlugins()[tool.Plugin]
		if !ok || ctx == nil || !rosm.PluginIsOn(plugin)(ctx) {
			return fmt.Errorf("plugin %q is unavailable or disabled", tool.Plugin)
		}
	}
	return nil
}
