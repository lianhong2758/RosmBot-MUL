package selfcheck

import (
	"strconv"
	"strings"
)

func uintVal(v string) uint64 { n, _ := strconv.ParseUint(v, 10, 64); return n }
func parseCPU(data string) (total, idle uint64) {
	line, _, _ := strings.Cut(data, "\n")
	f := strings.Fields(line)
	if len(f) < 6 || f[0] != "cpu" {
		return 0, 0
	}
	for _, v := range f[1:min(9, len(f))] {
		total += uintVal(v)
	}
	return total, uintVal(f[4]) + uintVal(f[5])
}
func memStats(data string) (capacity, capacity) {
	m := map[string]uint64{}
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			m[strings.TrimSuffix(f[0], ":")] = uintVal(f[1]) << 10
		}
	}
	avail, ok := m["MemAvailable"]
	if !ok {
		avail = m["MemFree"] + m["Buffers"] + m["Cached"]
	}
	return capacity{m["MemTotal"] - min(m["MemTotal"], avail), m["MemTotal"]}, capacity{m["SwapTotal"] - min(m["SwapTotal"], m["SwapFree"]), m["SwapTotal"]}
}
