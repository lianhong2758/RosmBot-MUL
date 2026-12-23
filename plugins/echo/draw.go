package echo

import (
	"image/png"
	"os"

	"github.com/lianhong2758/gmd"
	"golang.org/x/image/draw"
)

func DrawMD(md string, font string, filepath string, width int) error {
	fd, err := os.ReadFile(font)
	if err != nil {
		return err
	}
	th, _ := gmd.Preset(gmd.ThemeWhite)
	r, err := gmd.New(gmd.Options{
		Width: width, Theme: &th, Font: fd,
		PNGCompression: png.BestSpeed, ImageScaler: draw.BiLinear,
		BaseDir: "", Strict: true,
	})
	if err != nil {
		return err
	}
	return r.RenderToFile([]byte(md), filepath)
}
