package kanban

import (
	"fmt"
	"time"
)

// Version 可在构建时通过链接器的 -X 参数指定。
var Version = "v0.1"

var banner string = "* RosmBot-MUL " + Version + " + Golang\n" +
	"* " + time.Now().Format(time.DateTime+" -0700 MST") + "\n" +
	"* Project: https://github.com/lianhong2758/RosmBot-MUL"
var line string = "-----------------------------------------------------"

func Kanban() {
	fmt.Println(line)
	fmt.Println(banner)
	fmt.Println(line)
}
