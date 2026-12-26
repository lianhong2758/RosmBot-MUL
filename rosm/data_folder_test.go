package rosm

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestOptionalDataFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	e := NewEngine()
	defer e.Close()
	p := e.Registry.Register(Plugin{Name: "stateless"})
	started := false
	p.OnStart(func() error { started = true; return nil })
	e.Registry.Register(Plugin{Name: "stored", DataFolder: "existing", Config: &struct{}{}, SettingsDB: "plugin.db"})
	if err := e.Init(); err != nil {
		t.Fatal(err)
	}
	if !started || p.Folder() != "" {
		t.Fatal("unexpected stateless plugin initialization")
	}
	if _, err := os.Stat("data/stateless"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected plugin directory: %v", err)
	}
	for _, path := range []string{"data/existing/config.json", "data/existing/plugin.db", "data/regulate/settings.db"} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStorageRequiresFolder(t *testing.T) {
	for _, p := range []Plugin{{Name: "cfg", Config: &struct{}{}}, {Name: "db", SettingsDB: "plugin.db"}} {
		t.Run(p.Name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			e := NewEngine()
			defer e.Close()
			node := e.Registry.Register(p)
			if err := e.Init(); err == nil || !strings.Contains(err.Error(), "DataFolder") {
				t.Fatalf("unexpected error: %v", err)
			}
			if node.SaveConfig() == nil {
				t.Fatal("unexpected config write")
			}
			for _, path := range []string{"config.json", "plugin.db", "data/" + p.Name} {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatal(path, err)
				}
			}
		})
	}
}
