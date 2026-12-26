package selfcheck

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func hide(*exec.Cmd)          {}
func read(path string) string { b, _ := os.ReadFile(path); return strings.TrimSpace(string(b)) }
func volumes() []capacity {
	var out []capacity
	seen := map[string]bool{}
	for _, line := range strings.Split(read("/proc/self/mountinfo"), "\n") {
		left, right, ok := strings.Cut(line, " - ")
		f := strings.Fields(left)
		r := strings.Fields(right)
		if !ok || len(f) < 6 || len(r) < 2 || seen[f[2]] {
			continue
		}
		fsType, source := r[0], r[1]
		local := strings.HasPrefix(source, "/dev/") || fsType == "zfs" || (fsType == "overlay" && f[4] == "/")
		if !local || fsType == "squashfs" || fsType == "iso9660" {
			continue
		}
		path := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\").Replace(f[4])
		var st unix.Statfs_t
		if unix.Statfs(path, &st) != nil || st.Blocks == 0 {
			continue
		}
		seen[f[2]] = true
		out = append(out, capacity{(st.Blocks - st.Bfree) * uint64(st.Bsize), st.Blocks * uint64(st.Bsize)})
	}
	return out
}
func graphics(ctx context.Context) []gpu {
	paths, _ := filepath.Glob("/sys/bus/pci/devices/*")
	var cards []gpu
	for _, p := range paths {
		if !strings.HasPrefix(read(p+"/class"), "0x03") {
			continue
		}
		vendor := map[string]string{"0x10de": "NVIDIA", "0x1002": "AMD", "0x8086": "Intel"}[read(p+"/vendor")]
		name := vendor + " GPU"
		data, err := exec.CommandContext(ctx, "lspci", "-s", filepath.Base(p)).Output()
		if err == nil {
			if _, desc, ok := strings.Cut(string(data), ": "); ok {
				name = strings.TrimSpace(desc)
			}
		}
		g := gpu{Name: name, Load: number(read(p + "/gpu_busy_percent")), VRAM: capacity{uintVal(read(p + "/mem_info_vram_used")), uintVal(read(p + "/mem_info_vram_total"))}}
		sensors, _ := filepath.Glob(p + "/hwmon/hwmon*/temp1_input")
		if len(sensors) > 0 {
			if v := uintVal(read(sensors[0])); v > 0 && v < 150000 {
				temp := float64(v) / 1000
				g.Temp = &temp
			}
		}
		meters, _ := filepath.Glob(p + "/hwmon/hwmon*/power1_average")
		if len(meters) == 0 {
			meters, _ = filepath.Glob(p + "/hwmon/hwmon*/power1_input")
		}
		if len(meters) > 0 {
			if n := uintVal(read(meters[0])); n > 0 {
				v := float64(n) / 1e6
				g.Power = &v
			}
		}
		cards = append(cards, g)
	}
	return cards
}
func collect(ctx context.Context) snapshot {
	var s snapshot
	total, idle := parseCPU(read("/proc/stat"))
	timer := time.NewTimer(400 * time.Millisecond)
	defer timer.Stop()
	for _, line := range strings.Split(read("/etc/os-release"), "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			s.OS = strings.Trim(v, "\"")
		}
	}
	if s.OS == "" {
		s.OS = "Linux"
	}
	s.OS += " " + read("/proc/sys/kernel/osrelease")
	for _, line := range strings.Split(read("/proc/cpuinfo"), "\n") {
		k, v, _ := strings.Cut(line, ":")
		if strings.TrimSpace(k) == "model name" || strings.TrimSpace(k) == "Hardware" {
			s.CPU = strings.TrimSpace(v)
			break
		}
	}
	u, _, _ := strings.Cut(read("/proc/uptime"), ".")
	s.Uptime = int64(uintVal(u))
	s.RAM, s.Swap = memStats(read("/proc/meminfo"))
	s.Disks = volumes()
	s.Cores, s.Temperature = hardware()
	if f := strings.Fields(read("/proc/self/statm")); len(f) > 1 {
		s.RSS = uintVal(f[1]) * uint64(os.Getpagesize())
	}
	s.GPUs = graphics(ctx)
	select {
	case <-ctx.Done():
		return s
	case <-timer.C:
	}
	end, rest := parseCPU(read("/proc/stat"))
	if total > 0 && end > total && rest >= idle && rest-idle <= end-total {
		v := 100 * (1 - float64(rest-idle)/float64(end-total))
		s.Load = &v
	}
	return s
}

func processCPU() time.Duration {
	var r unix.Rusage
	if unix.Getrusage(unix.RUSAGE_SELF, &r) != nil {
		return -1
	}
	return time.Duration(r.Utime.Nano() + r.Stime.Nano())
}
func hardware() (int, *float64) {
	cores := map[string]bool{}
	paths, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/topology")
	for _, p := range paths {
		id, pkg := read(p+"/core_id"), read(p+"/physical_package_id")
		if id != "" && pkg != "" && id != "-1" && pkg != "-1" {
			cores[pkg+":"+id] = true
		}
	}
	var hottest *float64
	sensors, _ := filepath.Glob("/sys/class/hwmon/hwmon*/temp*_input")
	for _, p := range sensors {
		switch read(filepath.Dir(p) + "/name") {
		case "coretemp", "k10temp", "zenpower", "cpu_thermal":
		default:
			continue
		}
		if n := uintVal(read(p)); n > 0 && n < 130000 {
			v := float64(n) / 1000
			if hottest == nil || v > *hottest {
				hottest = &v
			}
		}
	}
	return len(cores), hottest
}
