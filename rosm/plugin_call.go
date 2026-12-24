package rosm

import (
	"fmt"
	"strings"
	"sync"
)

// PluginFunc 是进程内插件公开函数。业务参数固定为字符串数组，返回值保留 Go 类型。
type PluginFunc func([]string) ([]any, error)

var pluginFuncs = struct {
	sync.RWMutex
	items map[string]PluginFunc
}{items: make(map[string]PluginFunc)}

// RegisterFunc 注册唯一名称（建议 plugin.feature.action），通常在插件 init 中调用。
func RegisterFunc(name string, fn PluginFunc) error {
	if strings.TrimSpace(name) == "" || fn == nil {
		return fmt.Errorf("rosm: function name and handler are required")
	}
	pluginFuncs.Lock()
	defer pluginFuncs.Unlock()
	if _, exists := pluginFuncs.items[name]; exists {
		return fmt.Errorf("rosm: function %q already registered", name)
	}
	pluginFuncs.items[name] = fn
	return nil
}

func HasFunc(name string) bool {
	pluginFuncs.RLock()
	defer pluginFuncs.RUnlock()
	return pluginFuncs.items[name] != nil
}

// CallFunc 同步调用公开函数；执行前释放注册表锁，允许函数互相调用。
// 此入口供可信 Go 代码使用，消息权限和执行期限由调用方负责。

func CallFunc(name string, args ...string) (result []any, err error) {
	pluginFuncs.RLock()
	fn, exists := pluginFuncs.items[name]
	pluginFuncs.RUnlock()
	if !exists {
		return nil, fmt.Errorf("rosm: function %q not registered", name)
	}
	defer func() {
		if p := recover(); p != nil {
			result = nil
			err = fmt.Errorf("rosm: function %q panicked: %v", name, p)
		}
	}()
	return fn(args)
}
