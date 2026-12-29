package chatgpt

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/lianhong2758/RosmBot-MUL/adapter/qq"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

var replyURL = regexp.MustCompile("(?i)https?://")

func replyLinks(reply string) []string {
	var links []string
	seen := make(map[string]bool)
	for {
		loc := replyURL.FindStringIndex(reply)
		if loc == nil {
			return links
		}
		// 匹配到 Markdown 的结束符为止，保留网址内部成对的括号。
		parens, brackets := 0, 0
		end := len(reply)
		for i, ch := range reply[loc[1]:] {
			switch ch {
			case '(':
				parens++
			case ')':
				parens--
			case '[':
				brackets++
			case ']':
				brackets--
			}
			if parens < 0 || brackets < 0 || unicode.IsSpace(ch) || strings.ContainsRune("<>\"'`\\，。！？；：、（）【】《》“”‘’", ch) {
				end = loc[1] + i
				break
			}
		}
		raw := strings.TrimRight(reply[loc[0]:end], ".,!?;:*|")
		reply = reply[end:]
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || seen[raw] {
			continue
		}
		seen[raw] = true
		links = append(links, raw)
	}
}

func sendReplyLinks(c *rosm.Ctx, reply string) {
	links := replyLinks(reply)
	if len(links) == 0 {
		return
	}
	if _, ok := c.Bot.(*qq.Bot); ok {
		if c.Send(qq.Markdown(qqLinkMarkdown(links)))["code"] == "0" {
			return
		}
	}
	c.Send(message.Text(strings.Join(links, "\n")))
}

func qqLinkMarkdown(links []string) string {
	escape := strings.NewReplacer("(", "%28", ")", "%29")
	lines := make([]string, len(links))
	for i, link := range links {
		lines[i] = fmt.Sprintf("[链接 %d](%s)", i+1, escape.Replace(link))
	}
	return strings.Join(lines, "\r")
}
