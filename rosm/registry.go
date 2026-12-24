package rosm

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	log "github.com/sirupsen/logrus"
)

// Registry 仅在初始化前写入。按注册顺序构建索引，同优先级稳定排序。
type Registry struct {
	plugins     map[string]*PluginData
	ordered     []*PluginData
	matchers    []*Matcher
	words       map[string]*Matcher
	suggestions []commandHint
	prefixes    []string
	events      map[EventType][]*Matcher
	regexps     []*Matcher
	frozen      bool
}

func NewRegistry() *Registry { return &Registry{plugins: make(map[string]*PluginData)} }

func (r *Registry) Register(p *PluginData) *PluginData {
	if p == nil || p.Name == "" {
		panic("rosm: missing plugin name")
	}
	if r.frozen || r.plugins[p.Name] != nil || p.registry != nil {
		panic("rosm: late or duplicate registration: " + p.Name)
	}
	p.registry = r
	p.DataFolder = filepath.ToSlash(filepath.Join("data", p.DataFolder)) + "/"
	r.plugins[p.Name] = p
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
	r.words = make(map[string]*Matcher)
	r.events = make(map[EventType][]*Matcher)
	r.regexps = nil
	for _, m := range r.matchers {
		if m.handler == nil {
			return fmt.Errorf("rosm: missing handler for %s", m.PluginNode.Name)
		}
		switch m.kind {
		case MatcherWord:
			for _, word := range m.words {
				for _, prefix := range prefixes {
					r.words[prefix+word] = m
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

func (r *Registry) Plugins() map[string]*PluginData { return maps.Clone(r.plugins) }

func Register(p *PluginData) *PluginData { return Default.Registry.Register(p) }

func GetPlugins() map[string]*PluginData { return Default.Registry.Plugins() }

func Display() {
	r := Default.Registry
	log.Infof("[rosm] plugins=%d words=%d regexp=%d", len(r.plugins), len(r.words), len(r.regexps))
}
