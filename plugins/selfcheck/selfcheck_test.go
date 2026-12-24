package selfcheck

import (
	"strings"
	"testing"
	"time"
)

func TestProc(t *testing.T) {
	total, idle := parseCPU("cpu  10 2 3 50 4 1 2 3 10 2\ncpu0 4 5")
	if total != 75 || idle != 54 {
		t.Fatal(total, idle)
	}
	ram, swap := memStats("MemTotal: 100 kB\nMemAvailable: 35 kB\nSwapTotal: 20 kB\nSwapFree: 4 kB")
	if ram.Used != 65<<10 || swap.Used != 16<<10 {
		t.Fatal(ram, swap)
	}
}
func TestReport(t *testing.T) {
	s := snapshot{CPU: "chip|\n![x](url)", Disks: []capacity{{1, 4}}}
	md := s.markdown(time.Time{})
	if strings.Contains(md, "![") || strings.Contains(md, "GPU") || !strings.Contains(md, "25.0%") {
		t.Fatal(md)
	}
	s.GPUs = []gpu{{Name: "demo", Load: number("12")}}
	md = s.markdown(time.Time{})
	gpuAt, memAt := strings.Index(md, "## 图形处理器"), strings.Index(md, "## 内存与存储")
	if gpuAt < 0 || gpuAt >= memAt {
		t.Fatal("GPU section must precede memory and storage")
	}
	if !strings.Contains(md, "12.0%") {
		t.Fatal("missing GPU load")
	}
}

func TestUsageBar(t *testing.T) {
	for _, tc := range []struct {
		v      float64
		filled int
	}{{0, 0}, {25, 3}, {73, 7}, {100, 10}} {
		got := bar(&tc.v)
		if strings.Count(got, "■") != tc.filled || strings.Count(got, "□") != 10-tc.filled {
			t.Fatal(got)
		}
	}
	if bar(nil) != "—" {
		t.Fatal("missing measurement")
	}
}
func TestHardwareSummary(t *testing.T) {
	watts := 210.5
	s := snapshot{Cores: 8, Temperature: number("54"), BotLoad: number("0.15"), RAM: capacity{1 << 30, 4 << 30}, GPUs: []gpu{{Power: &watts, VRAM: capacity{2 << 30, 8 << 30}}}}
	md := s.markdown(time.Now())
	for _, part := range []string{"8 物理核", "54.0 °C", "3.00", "210.5 W", "25.0%", "0.15%", "Bot 运行状态", "适配器", "Go 堆内存", "GC 次数", "Goroutine"} {
		if !strings.Contains(md, part) {
			t.Error(part)
		}
	}
}
