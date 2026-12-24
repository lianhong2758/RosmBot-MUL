package memory

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"unicode"
)

// 中文按相邻双字匹配，英文和数字按完整词匹配。
func keywords(s string) map[string]bool {
	words := map[string]bool{}
	var latin strings.Builder
	flush := func() {
		if latin.Len() > 1 {
			words[latin.String()] = true
		}
		latin.Reset()
	}
	var prev rune
	for _, r := range strings.ToLower(s) {
		if unicode.Is(unicode.Han, r) {
			flush()
			if prev != 0 {
				words[string([]rune{prev, r})] = true
			}
			prev = r
			continue
		}
		prev = 0
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			latin.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	for _, w := range strings.Fields("什么 怎么 我的 是什 请问 记得 知道 告诉 之前 一下 the what is my do you") {
		delete(words, w)
	}
	return words
}

// Recall 仅读取本地快照。文件过大时仍可通过显式工具查询。
func Recall(path, question string) ([]string, error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Size() > 4<<20 {
		return nil, nil
	}
	query := keywords(question)
	if len(query) == 0 {
		return nil, nil
	}
	graph, err := (knowledgeBase{s: &fileStore{path: path}}).loadGraph()
	if err != nil {
		return nil, err
	}
	type match struct {
		score int
		text  string
	}
	var best []match
	consider := func(text string) {
		if len(text) > 768 {
			return
		}
		score := 0
		for w := range keywords(text) {
			if query[w] {
				score++
			}
		}
		if score == 0 {
			return
		}
		for _, m := range best {
			if m.text == text {
				return
			}
		}
		best = append(best, match{score, text})
		slices.SortStableFunc(best, func(a, b match) int { return cmp.Compare(b.score, a.score) })
		if len(best) > 4 {
			best = best[:4]
		}
	}
	for _, e := range graph.Entities {
		if len(e.Observations) == 0 {
			consider(e.Name + " (" + e.EntityType + ")")
		}
		for _, o := range e.Observations {
			consider(e.Name + " — " + o)
		}
	}
	for _, r := range graph.Relations {
		consider(r.From + " " + r.RelationType + " " + r.To)
	}
	var facts []string
	for _, m := range best {
		facts = append(facts, m.text)
	}
	return facts, nil
}
