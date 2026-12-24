package test

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool/web"
)

type imageConfig struct {
	Referer string
	Sources map[string]string
}

func init() {
	cfg := imageConfig{Referer: "https://weibo.com/", Sources: map[string]string{
		"兽耳":   "https://iw233.cn/api.php?sort=cat&referer",
		"随机壁纸": "https://iw233.cn/api.php?sort=iw233",
		"白毛":   "https://iw233.cn/api.php?sort=yin",
		"星空":   "https://iw233.cn/api.php?sort=xing",
		"我要涩涩": "https://api.iw233.cn/seapi.php?sort=setu",
		"白丝":   "https://api.iw233.cn/seapi.php?sort=bs",
		"黑丝":   "https://api.iw233.cn/seapi.php?sort=hs",
		"丝袜":   "https://api.iw233.cn/seapi.php?sort=hbs",
		"盲盒":   "https://iw233.cn/api.php?sort=random",
	}}
	en := rosm.Register(rosm.Plugin{Name: "图片", Description: "按主题随机获取壁纸和图片", Config: &cfg})
	register := func(source string, aliases ...string) {
		en.OnWord(append([]string{source}, aliases...)...).Handle(func(ctx *rosm.Ctx) {
			url := cfg.Sources[source]
			if url == "" {
				ctx.Send(message.Text("未配置图片来源"))
				return
			}
			url2, err := web.GetRealURL(url)
			if err != nil {
				ctx.Send(message.Text("ERROR: ", err))
				return
			}
			data, err := web.RequestDataWith(web.NewDefaultClient(), url2, "", cfg.Referer, "", nil)
			if err != nil {
				ctx.Send(message.Text("获取图片失败惹"))
				return
			}
			ctx.Send(message.ImageByte(data))
		})
	}
	register("随机壁纸")
	register("兽耳")
	register("白毛")
	register("星空")
	register("我要涩涩", "涩涩达咩")
	register("白丝")
	register("黑丝")
	register("丝袜")
	register("盲盒", "开盲盒")
}
