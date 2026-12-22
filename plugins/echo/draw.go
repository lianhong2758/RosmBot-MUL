package echo

import (
	"image/png"
	"os"

	"github.com/lianhong2758/RosmBot-MUL/tool"
	"github.com/lianhong2758/gmd"
	"golang.org/x/image/draw"
)

func DrawMD(md string, font string, filepath string) error {
	fd, err := os.ReadFile(font)
	if err != nil {
		return err
	}
	th, _ := gmd.Preset(gmd.ThemeWhite)
	r, err := gmd.New(gmd.Options{
		Width: 850, Theme: &th, Font: fd,
		PNGCompression: png.BestSpeed, ImageScaler: draw.BiLinear,
		BaseDir: "echo", Strict: true,
	})
	if err != nil {
		return err
	}
	return r.RenderToFile(tool.StringToBytes(md), filepath)
}
