package selfcheck

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/adapter"
	"github.com/lianhong2758/RosmBot-MUL/kanban"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

var boot = time.Now()

func bar(v *float64) string {
	if v == nil || math.IsNaN(*v) || *v < 0 || *v > 100 {
		return "—"
	}
	n := int(math.Round(*v / 10))
	return strings.Repeat("■", n) + strings.Repeat("□", 10-n)
}

func duration(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%d 秒", seconds)
	}
	return fmt.Sprintf("%d 天 %d 小时 %d 分钟", seconds/86400, seconds/3600%24, seconds/60%60)
}
func unit(v *float64, suffix string) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f %s", *v, suffix)
}
func (s snapshot) markdown(at time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# RosmBot · 系统自检\n\n> %s　·　%s / %s　·　%s\n\n", at.Format("15:04:05"), runtime.GOOS, runtime.GOARCH, runtime.Version())
	fmt.Fprintf(&b, "**系统**　%s\n\n", label(s.OS))
	if s.Uptime > 0 {
		fmt.Fprintf(&b, "**系统运行**　%s\n\n", duration(s.Uptime))
	}
	fmt.Fprintf(&b, "**处理器**　%s\n\n", label(s.CPU))
	if s.Cores > 0 {
		fmt.Fprintf(&b, "%d 物理核 / ", s.Cores)
	}
	fmt.Fprintf(&b, "%d 逻辑核　·　CPU 温度 %s\n\n", runtime.NumCPU(), unit(s.Temperature, "°C"))
	fmt.Fprintf(&b, "**CPU**　%s　%s\n\n", bar(s.Load), percent(s.Load))
	b.WriteString("## 内存与存储\n\n| 资源 | 占用率 | 已用 / 总量 | 可用 |\n| --- | --- | ---: | ---: |\n")
	row := func(name string, c capacity) {
		if c.Total == 0 || c.Used > c.Total {
			fmt.Fprintf(&b, "| %s | — | — | — |\n", name)
			return
		}
		load := 100 * float64(c.Used) / float64(c.Total)
		fmt.Fprintf(&b, "| %s | %s %.1f%% | %.2f / %.2f | %.2f |\n", name, bar(&load), load, float64(c.Used)/(1<<30), float64(c.Total)/(1<<30), float64(c.Total-c.Used)/(1<<30))
	}
	row("物理内存", s.RAM)
	row("虚拟内存", s.Swap)
	if len(s.Disks) == 0 {
		row("本地卷", capacity{})
	}
	for i, d := range s.Disks {
		row(fmt.Sprintf("本地卷 %02d", i+1), d)
	}
	swap := "Linux 交换空间"
	if runtime.GOOS == "windows" {
		swap = "Windows 分页文件"
	}
	fmt.Fprintf(&b, "\n容量单位为 GiB，虚拟内存按 %s 统计。\n\n", swap)
	if len(s.GPUs) > 0 {
		b.WriteString("## 图形处理器\n\n")
		for i, g := range s.GPUs {
			fmt.Fprintf(&b, "**GPU %02d**　%s\n\n", i+1, label(g.Name))
			fmt.Fprintf(&b, "核心　%s　%s　·　%s　·　%s\n\n", bar(g.Load), percent(g.Load), unit(g.Temp, "°C"), unit(g.Power, "W"))
			if g.VRAM.Total > 0 && g.VRAM.Used <= g.VRAM.Total {
				v := 100 * float64(g.VRAM.Used) / float64(g.VRAM.Total)
				fmt.Fprintf(&b, "显存　%s　%s　·　%.2f / %.2f GiB\n\n", bar(&v), percent(&v), float64(g.VRAM.Used)/(1<<30), float64(g.VRAM.Total)/(1<<30))
			}
		}
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	names := adapter.ActivePlatforms()
	for i, n := range names {
		names[i] = label(n)
	}
	platforms := strings.Join(names, "、")
	if platforms == "" {
		platforms = "暂无连接"
	}
	rss := "—"
	if s.RSS > 0 {
		rss = fmt.Sprintf("%.1f MiB", float64(s.RSS)/(1<<20))
	}
	fmt.Fprintf(&b, "## Bot 运行状态 · %s\n\n", label(kanban.Version))
	fmt.Fprintf(&b, "**已运行**　%s　·　已加载 %d 个插件\n\n", duration(max(0, int64(at.Sub(boot).Seconds()))), len(rosm.GetPlugins()))
	fmt.Fprintf(&b, "**适配器**　%s\n\n", platforms)
	if s.BotLoad != nil {
		fmt.Fprintf(&b, "**进程 CPU**　%s　%.2f%%\n\n", bar(s.BotLoad), *s.BotLoad)
	} else {
		b.WriteString("**进程 CPU**　—\n\n")
	}
	fmt.Fprintf(&b, "| 进程内存 | Go 堆内存 | Goroutine | GC 次数 |\n| ---: | ---: | ---: | ---: |\n| %s | %.1f MiB | %d | %d |\n\n", rss, float64(stats.HeapAlloc)/(1<<20), runtime.NumGoroutine(), stats.NumGC)
	b.WriteString("---\n\n采样结果缓存 10 秒，横线表示未启用或无法读取。")
	return b.String()
}
