package selfcheck

import (
	"context"
	"encoding/csv"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	p := rosm.Register(rosm.Plugin{Name: "系统自检", Description: "@机器人 自检，查看系统和硬件资源占用"})
	p.OnWord("自检").AtMe().NoAt().Description("@机器人 查看运行状态").Handle(func(c *rosm.Ctx) {
		md := report()
		if !c.SendMarkdownImageWidth(md, 1200) {
			c.Send(message.Reply(), message.Text(textReport(md)))
		}
	})
}

type capacity struct{ Used, Total uint64 }
type gpu struct {
	Name  string
	Load  *float64
	VRAM  capacity
	Temp  *float64
	Power *float64
}
type snapshot struct {
	OS, CPU     string
	Load        *float64
	RAM, Swap   capacity
	Disks       []capacity
	GPUs        []gpu
	Uptime      int64
	Cores       int
	Temperature *float64
	RSS         uint64
	BotLoad     *float64
}

var cache struct {
	sync.Mutex
	at time.Time
	md string
}

func report() string {
	cache.Lock()
	defer cache.Unlock()
	if time.Since(cache.at) < 10*time.Second {
		return cache.md
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	extra := make(chan []gpu, 1)
	go func() { extra <- nvidia(ctx) }()
	started := time.Now()
	first := processCPU()
	s := collect(ctx)
	if cards := <-extra; len(cards) > 0 {
		keep := s.GPUs[:0]
		for _, g := range s.GPUs {
			if !strings.Contains(strings.ToLower(g.Name), "nvidia") {
				keep = append(keep, g)
			}
		}
		s.GPUs = append(keep, cards...)
	}
	last := processCPU()
	if first >= 0 && last >= first {
		v := min(100.0, 100*float64(last-first)/float64(time.Since(started))/float64(runtime.NumCPU()))
		s.BotLoad = &v
	}
	cache.at = time.Now()
	cache.md = s.markdown(cache.at)
	return cache.md
}
func number(s string) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || !(v >= 0 && v <= 150) {
		return nil
	}
	return &v
}
func nvidia(ctx context.Context) []gpu {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw", "--format=csv,noheader,nounits")
	hide(cmd)
	data, err := cmd.Output()
	if err != nil {
		return nil
	}
	r := csv.NewReader(strings.NewReader(string(data)))
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = 6
	rows, _ := r.ReadAll()
	var cards []gpu
	for _, row := range rows {
		g := gpu{Name: row[0], Load: number(row[1]), Temp: number(row[4])}
		if watts, err := strconv.ParseFloat(row[5], 64); err == nil && watts >= 0 && watts < 10000 {
			g.Power = &watts
		}
		used, e := strconv.ParseUint(row[2], 10, 64)
		total, f := strconv.ParseUint(row[3], 10, 64)
		if e == nil && f == nil {
			g.VRAM = capacity{used << 20, total << 20}
		}
		cards = append(cards, g)
	}
	return cards
}

func label(s string) string {
	var out []rune
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" .-()+®™", r) {
			out = append(out, r)
		} else {
			out = append(out, ' ')
		}
		if len(out) >= 90 {
			break
		}
	}
	if v := strings.Join(strings.Fields(string(out)), " "); v != "" {
		return v
	}
	return "未获取"
}
func validPercent(v *float64) bool { return v != nil && *v >= 0 && *v <= 100 }

func percent(v *float64) string {
	if !validPercent(v) {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *v)
}
