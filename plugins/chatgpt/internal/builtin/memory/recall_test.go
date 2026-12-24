package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChineseRecall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	if err := os.WriteFile(path, []byte(`[{"type":"entity","name":"主人","observations":["最喜欢的编程语言是 Go","住在杭州"]},{"type":"relation","from":"晨星项目","relationType":"负责人","to":"小李"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{"我喜欢什么编程语言？": "Go", "晨星项目的负责人是谁？": "小李", "天气怎么样？": ""} {
		facts, err := Recall(path, query)
		if err != nil || len(facts) > 1 || !strings.Contains(strings.Join(facts, ""), want) || (want == "" && len(facts) > 0) {
			t.Fatalf("%s: %v %v", query, facts, err)
		}
	}
}
