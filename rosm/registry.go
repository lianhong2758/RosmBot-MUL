package rosm

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	log "github.com/sirupsen/logrus"
)

// Registry 仅在初始化前写入。按注册顺序构建索引，同优先级稳定排序。
type Registry struct {
	response        *PluginNode
	plugins         map[string]*PluginNode
	ordered         []*PluginNode
	matchers        []*Matcher
	words           map[string]*Matcher
	commands        map[string]*Matcher
	suggestions     []commandHint
	prefixes        []string
	commandPrefixes []string
	events          map[EventType][]*Matcher
	regexps         []*Matcher
	frozen          bool
}

func NewRegistry() *Registry { return &Registry{plugins: make(map[string]*PluginNode)} }

func (r *Registry) Register(meta Plugin) *PluginNode {
	p := &PluginNode{meta: meta}
	if meta.Name == "" {
		panic("rosm: missing plugin name")
	}
	if r.frozen || r.plugins[p.meta.Name] != nil {
		panic("rosm: late or duplicate registration: " + p.meta.Name)
	}
	if meta.DataFolder == "" {
		p.meta.DataFolder = meta.Name
	}
	if !filepath.IsLocal(p.meta.DataFolder) {
		panic("rosm: invalid data folder for " + meta.Name)
	}
	p.registry = r
	p.meta.DataFolder = filepath.ToSlash(filepath.Join("data", p.meta.DataFolder)) + "/"
	r.plugins[p.meta.Name] = p
	r.ordered = append(r.ordered, p)
	return p
}

func (r *Registry) add(m *Matcher) {
	if r.frozen {
		panic("rosm: matcher registered after Init")
	}
	r.matchers = append(r.matchers, m)
}

func (r *Registry) build(prefixes []string) error {
	r.commandPrefixes = slices.Clone(prefixes)
	r.commands = make(map[string]*Matcher)
	r.words = make(map[string]*Matcher)
	r.events = make(map[EventType][]*Matcher)
	r.regexps = nil
	for _, m := range r.matchers {
		if m.handler == nil {
			return fmt.Errorf("rosm: missing handler for %s", m.PluginNode.meta.Name)
		}
		switch m.kind {
		case MatcherWord, MatcherCommand:
			index := r.words
			if m.kind == MatcherCommand {
				index = r.commands
			}
			if len(m.info.Names) == 0 {
				return fmt.Errorf("rosm: missing command in %s", m.PluginNode.Name())
			}
			for _, word := range m.info.Names {
				if word == "" || m.kind == MatcherCommand && strings.IndexFunc(word, unicode.IsSpace) >= 0 {
					return fmt.Errorf("rosm: invalid command %q in %s", word, m.PluginNode.Name())
				}

				for _, prefix := range prefixes {
					index[prefix+word] = m
				}
			}
		case MatcherRegexp:
			r.regexps = append(r.regexps, m)
		default:
			r.events[m.types] = append(r.events[m.types], m)
		}
	}
	sort := func(list []*Matcher) {
		slices.SortStableFunc(list, func(a, b *Matcher) int { return cmp.Compare(a.priority, b.priority) })
	}
	for _, list := range r.events {
		sort(list)
	}
	sort(r.regexps)
	r.indexHints(prefixes)
	r.frozen = true
	return nil
}

func (r *Registry) Plugins() map[string]*PluginNode { return maps.Clone(r.plugins) }

func Register(meta Plugin) *PluginNode { return Default.Registry.Register(meta) }

func GetPlugins() map[string]*PluginNode { return Default.Registry.Plugins() }

func Display() {
	r := Default.Registry
	log.Infof("[rosm] plugins=%d words=%d commands=%d regexp=%d", len(r.plugins), len(r.words), len(r.commands), len(r.regexps))
}
