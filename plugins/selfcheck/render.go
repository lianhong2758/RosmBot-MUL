package selfcheck

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/adapter"
	"github.com/lianhong2758/RosmBot-MUL/kanban"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

var boot = time.Now()

func (c capacity) usage() *float64 {
	if c.Total == 0 || c.Used > c.Total {
		return nil
	}
	v := 100 * float64(c.Used) / float64(c.Total)
	return &v
}

func (s snapshot) overview() string {
	var peak *float64
	for _, disk := range s.Disks {
		if v := disk.usage(); v != nil && (peak == nil || *v > *peak) {
			peak = v
		}
	}
	type obj = map[string]any
	var rings []obj
	for _, m := range []struct {
		name, x, color string
		value          *float64
	}{
		{"系统 CPU", "17%", "#3269d5", s.Load},
		{"物理内存", "50%", "#07877e", s.RAM.usage()},
		{"最高卷占用", "83%", "#7856c5", peak},
	} {
		value := 0.
		if validPercent(m.value) {
			value = *m.value
		}
		// 零值扇区不会绘制，将中心文字放到剩余部分。
		rings = append(rings, obj{
			"type": "pie", "center": []string{m.x, "50%"}, "radius": []int{119, 141},
			"label": obj{"position": "center", "formatter": m.name + "\n" + percent(m.value), "fontSize": 30, "color": "#193451"},
			"data": []obj{
				{"value": value, "itemStyle": obj{"color": m.color}, "label": obj{"show": value > 0}},
				{"value": 100 - value, "itemStyle": obj{"color": "#dce5f1"}, "label": obj{"show": value == 0}},
			},
		})
	}
	config, err := json.Marshal(obj{"backgroundColor": "#f5f8fc", "series": rings})
	if err != nil {
		return ""
	}
	return "~~~echarts\n" + string(config) + "\n~~~\n\n"
}

func textReport(md string) string {
	before, rest, ok := strings.Cut(md, "~~~echarts\n")
	if !ok {
		return md
	}
	_, after, _ := strings.Cut(rest, "\n~~~\n\n")
	return before + after
}

func duration(seconds int64) string {
	switch {
	case seconds < 60:
		return fmt.Sprintf("%d 秒", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%d 分钟", seconds/60)
	case seconds < 86400:
		return fmt.Sprintf("%d 小时 %d 分钟", seconds/3600, seconds/60%60)
	default:
		return fmt.Sprintf("%d 天 %d 小时 %d 分钟", seconds/86400, seconds/3600%24, seconds/60%60)
	}
}

func unit(v *float64, suffix string) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f %s", *v, suffix)
}
func (s snapshot) markdown(at time.Time) string {
	var b strings.Builder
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
	fmt.Fprintf(&b, "# RosmBot · 系统自检\n\n**%s**　 ·　%s　 ·　%s / %s　 ·　%s\n\n", label(kanban.Version), at.Format("2006-01-02 15:04:05"), runtime.GOOS, runtime.GOARCH, runtime.Version())
	b.WriteString(s.overview())
	fmt.Fprintf(&b, "## Bot 运行状态\n\n已运行 **%s**　 ·　**%d** 个插件　 ·　%s\n\n", duration(max(0, int64(at.Sub(boot).Seconds()))), len(rosm.GetPlugins()), platforms)
	load := "—"
	if validPercent(s.BotLoad) {
		load = fmt.Sprintf("%.2f%%", *s.BotLoad)
	}
	fmt.Fprintf(&b, "| 进程 CPU | 进程内存 | Go 堆内存 | Goroutine | GC 次数 |\n| ---: | ---: | ---: | ---: | ---: |\n| %s | %s | %.1f MiB | %d | %d |\n\n", load, rss, float64(stats.HeapAlloc)/(1<<20), runtime.NumGoroutine(), stats.NumGC)
	uptime := "—"
	if s.Uptime > 0 {
		uptime = duration(s.Uptime)
	}
	cores := fmt.Sprintf("%d 逻辑核", runtime.NumCPU())
	if s.Cores > 0 {
		cores = fmt.Sprintf("%d 物理核 / %s", s.Cores, cores)
	}
	fmt.Fprintf(&b, "## 主机概况\n\n| 项目 | 配置与状态 |\n| --- | --- |\n| 操作系统 | %s |\n| 系统运行 | %s |\n| 处理器 | %s |\n| CPU 状态 | %s　 ·　占用 %s　 ·　温度 %s |\n\n", label(s.OS), uptime, label(s.CPU), cores, percent(s.Load), unit(s.Temperature, "°C"))
	b.WriteString("## 内存与存储\n\n| 资源 | 占用率 | 已用 GiB | 可用 GiB | 总量 GiB |\n| --- | ---: | ---: | ---: | ---: |\n")
	row := func(name string, c capacity) {
		v := c.usage()
		if v == nil {
			fmt.Fprintf(&b, "| %s | — | — | — | — |\n", name)
			return
		}
		fmt.Fprintf(&b, "| %s | **%s** | %.2f | %.2f | %.2f |\n", name, percent(v), float64(c.Used)/(1<<30), float64(c.Total-c.Used)/(1<<30), float64(c.Total)/(1<<30))
	}
	row("物理内存", s.RAM)
	if runtime.GOOS == "windows" {
		row("分页文件", s.Swap)
	} else {
		row("交换空间", s.Swap)
	}
	if len(s.Disks) == 0 {
		row("本地卷", capacity{})
	}
	for i, d := range s.Disks {
		row(fmt.Sprintf("本地卷 %02d", i+1), d)
	}
	b.WriteString("\n")
	if len(s.GPUs) > 0 {
		b.WriteString("## 图形处理器\n\n")
		for i, g := range s.GPUs {
			fmt.Fprintf(&b, "**GPU %02d**　%s\n\n", i+1, label(g.Name))
			if g.Load == nil && g.Temp == nil && g.Power == nil && g.VRAM.usage() == nil {
				continue
			}
			memory := "—"
			if g.VRAM.usage() != nil {
				memory = fmt.Sprintf("%.2f / %.2f", float64(g.VRAM.Used)/(1<<30), float64(g.VRAM.Total)/(1<<30))
			}
			fmt.Fprintf(&b, "| 核心占用 | 温度 | 功耗 | 显存占用 | 已用 / 总量 GiB |\n| ---: | ---: | ---: | ---: | ---: |\n| %s | %s | %s | %s | %s |\n\n", percent(g.Load), unit(g.Temp, "°C"), unit(g.Power, "W"), percent(g.VRAM.usage()), memory)
		}
	}
	b.WriteString("---\n\n采样缓存 10 秒　 ·　— 表示未启用或无法读取")
	return b.String()
}
