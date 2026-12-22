package rosm

import "strconv"

// Match[0] 为完整匹配，捕获参数从 1 开始。
type MatchResult struct {
	Keyword string
	Match   []string
}

func (ctx *Ctx) Arg(i int) string {
	if i < 0 || i >= len(ctx.Match) {
		return ""
	}
	return ctx.Match[i]
}

func (ctx *Ctx) ArgInt(i int) int {
	v, err := strconv.Atoi(ctx.Arg(i))
	if err != nil {
		return 0
	}
	return v
}

func (ctx *Ctx) ArgInt64(i int) int64 {
	v, err := strconv.ParseInt(ctx.Arg(i), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

func (ctx *Ctx) ArgFloat64(i int) float64 {
	v, err := strconv.ParseFloat(ctx.Arg(i), 64)
	if err != nil {
		return 0
	}
	return v
}

func (ctx *Ctx) ArgBool(i int) bool { v, _ := strconv.ParseBool(ctx.Arg(i)); return v }
