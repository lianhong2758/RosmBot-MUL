package main

import (
	"context"
	"os"
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/adapter/local"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// 使用临时数据目录加载所有内置插件，不连接外部平台。
func TestApplicationLifecycle(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg := local.DefaultConfig()
	cfg.Address = "127.0.0.1:0"
	service, err := local.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	app := rosm.Default
	app.ConfigPath = "custom/nested/framework.json"
	if err = app.Use(service); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = app.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(app.ConfigPath); err != nil {
		t.Fatal(err)
	}
	if service.URL() == "" {
		t.Fatal("missing local endpoint")
	}
}
