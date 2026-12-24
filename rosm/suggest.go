package rosm

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxCommandRunes = 40

type commandHint struct {
	name, prefix string
	key          []rune
	matcher      *Matcher
}

func (r *Registry) commandPrefix(s string) string {
	best := ""
	for _, p := range r.prefixes {
		if len(p) > len(best) && strings.HasPrefix(s, p) {
			best = p
		}
	}
	return best
}

func (r *Registry) indexHints(prefixes []string) {
	r.prefixes = append(slices.Clone(prefixes), "/")
	r.suggestions = nil
	add := func(name string, m *Matcher) {
		// 业务规则可能限流、读写状态或发消息，不能为了提示而试跑。
		if m.info.Hidden || m.customRules || strings.HasPrefix(name, "//") {
			return
		}
		prefix := r.commandPrefix(name)
		key := []rune(strings.ToLower(name[len(prefix):]))
		if len(key) > 0 && len(key) <= maxCommandRunes {
			r.suggestions = append(r.suggestions, commandHint{name, prefix, key, m})
		}
	}
	for name, m := range r.words {
		add(name, m)
	}
	for name, m := range r.commands {
		add(name, m)
	}
	for _, m := range r.regexps {
		for _, name := range m.info.Names {
			add(name, m)
		}
	}
}

func (r *Registry) suggest(ctx *Ctx) []string {
	text := strings.TrimSpace(ctx.Text)
	if text == "" || strings.HasPrefix(text, "//") || ctx.HasAt() || r.words[text] != nil {
		return nil
	}
	prefix := r.commandPrefix(text)
	if prefix == "" && !ctx.IsAtMe && !ctx.IsPrivate && ctx.Card().BotType != "local" {
		return nil
	}
	token := text[len(prefix):]
	if i := strings.IndexFunc(token, unicode.IsSpace); i >= 0 {
		token = token[:i]
	}
	if token == "" || len(token) > maxCommandRunes*utf8.UTFMax {
		return nil
	}
	input := []rune(strings.ToLower(token))
	if len(input) > maxCommandRunes || prefix == "" && len(input) < 3 {
		return nil
	}
	limit := 1
	if len(input) >= 6 {
		limit = 2
	}
	type candidate struct {
		name     string
		distance int
	}
	var candidates []candidate
	for _, hint := range r.suggestions {
		if hint.prefix != prefix {
			continue
		}
		if hint.name == prefix+token {
			return nil
		}
		n := len(hint.key)
		if prefix == "" && n < 3 || n > len(input)+limit || n < len(input)-limit {
			continue
		}
		d := commandDistance(input, hint.key)
		if d > limit || n == 1 && len(input) == 1 && d != 0 {
			continue
		}
		m := hint.matcher
		if !m.info.Permission.allowed(ctx) || !rulePass(ctx, m.guards...) {
			continue
		}
		if !m.PluginNode.bypass && !MatcherIsOn(m)(ctx) {
			continue
		}
		candidates = append(candidates, candidate{hint.name, d})
	}
	slices.SortFunc(candidates, func(a, b candidate) int {
		if d := cmp.Compare(a.distance, b.distance); d != 0 {
			return d
		}
		return strings.Compare(a.name, b.name)
	})
	var names []string
	for _, c := range candidates {
		if c.distance != candidates[0].distance || len(names) == 3 {
			break
		}
		if !slices.Contains(names, c.name) {
			names = append(names, c.name)
		}
	}
	return names
}

// 按 Unicode 字符计数，插入、删除、替换和相邻字符交换各算一次。
func commandDistance(a, b []rune) int {
	var rows [3][maxCommandRunes + 1]int
	for j := 0; j <= len(b); j++ {
		rows[0][j] = j
	}
	for i, x := range a {
		prev, cur, older := &rows[i%3], &rows[(i+1)%3], &rows[(i+2)%3]
		cur[0] = i + 1
		for j, y := range b {
			cost := 1
			if x == y {
				cost = 0
			}
			cur[j+1] = min(prev[j+1]+1, cur[j]+1, prev[j]+cost)
			if i > 0 && j > 0 && x == b[j-1] && a[i-1] == y {
				cur[j+1] = min(cur[j+1], older[j-1]+1)
			}
		}
	}
	return rows[len(a)%3][len(b)]
}
