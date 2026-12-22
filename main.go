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
	//"github.com/lianhong2758/RosmBot-MUL/adapter/qq"
	//^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^

	//插件注册
	"github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/echo"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/lc"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/onplugin"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/test"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/time"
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

	// r1, err := ob11.NewConfig("ob11.json")
	// if err != nil { logrus.Fatal(err) }
	// if err := r1.Start(); err != nil { logrus.Fatal(err) }
	// defer r1.Close()

	// q, err := qq.LoadConfig("qq.json")
	// if err != nil { logrus.Fatal(err) }
	// if err := q.Start(); err != nil { logrus.Fatal(err) }
	// defer q.Close()

	r2, err := local.NewConfig("local.json")
	if err != nil {
		logrus.Error(err)
	} else {
		go rosm.Boter(r2).Run()
	}

	<-shutdown.Done()
}
