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
	//"github.com/lianhong2758/RosmBot-MUL/adapter/ob11"

	//^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^

	//插件注册
	"github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/fhl"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/public"

	//_ "github.com/lianhong2758/RosmBot-MUL/plugins/dish"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/gscore"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/lc"

	//_ "github.com/lianhong2758/RosmBot-MUL/plugins/liuyao"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/onplugin"
	//_ "github.com/lianhong2758/RosmBot-MUL/plugins/phi"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/pixiv"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/score"

	//_ "github.com/lianhong2758/RosmBot-MUL/plugins/tarot"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/test"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/time"

	//_ "github.com/lianhong2758/RosmBot-MUL/plugins/wife"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/yujn"
	//^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
)

func main() {
	kanban.Init()
	shutdown, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer chatgpt.CloseMCP()
	rosm.RosmInit()
	// 接收适配器注册并初始化插件数据库，必须先于各适配器启动。
	go rosm.Listen()

	// r1 := ob11.NewConfig("ob11.json")
	// go rosm.Boter(r1).Run()

	r2, err := local.NewConfig("local.json")
	if err != nil {
		logrus.Error(err)
	} else {
		go rosm.Boter(r2).Run()
	}

	<-shutdown.Done()
}
