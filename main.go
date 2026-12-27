package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	//必须的依赖
	"github.com/lianhong2758/RosmBot-MUL/kanban"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/sirupsen/logrus"

	//^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^

	//Bot注册

	"github.com/lianhong2758/RosmBot-MUL/adapter/local"
	"github.com/lianhong2758/RosmBot-MUL/adapter/qq"
	//"github.com/lianhong2758/RosmBot-MUL/adapter/ob11"
	//"github.com/lianhong2758/RosmBot-MUL/adapter/qq"
	//^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^

	//插件注册
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/echo"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/lc"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/onplugin"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/selfcheck"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/test"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/time"
	//^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
)

func main() {
	kanban.Init()
	shutdown, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app := rosm.Default
	app.ConfigPath = "config/rosm.json"
	// 可按需启用其他适配器。
	// ob, err := ob11.NewConfig("ob11.json")
	// if err != nil { logrus.Fatal(err) }
	// if err := app.Use(ob); err != nil { logrus.Fatal(err) }
	q, err := qq.LoadConfig("qq.json")
	if err != nil {
		logrus.Fatal(err)
	}
	if err := app.Use(q); err != nil {
		logrus.Fatal(err)
	}
	localBot, err := local.NewConfig("local.json")
	if err != nil {
		logrus.Fatal(err)
	}
	if err := app.Use(localBot); err != nil {
		logrus.Fatal(err)
	}
	if err := app.Run(shutdown); err != nil {
		logrus.Fatal(err)
	}
}
