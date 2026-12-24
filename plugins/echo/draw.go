package echo

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"

	"github.com/lianhong2758/gmd"
	"golang.org/x/image/draw"
)

func DrawMD(md, font, path string, width int) error {
	r, err := newRenderer(font, width, false)
	if err != nil {
		return err
	}
	return r.RenderToFile([]byte(md), path)
}

// 消息绘制只在内存中进行，不把 AI 回复持久化到公共图片目录。
func (render *renderConfig) drawMessage(md string) ([]byte, error) {
	r, err := newRenderer(render.Font, render.Width, true)
	if err != nil {
		return nil, err
	}
	img, err := r.Render([]byte(md))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func newRenderer(font string, width int, untrusted bool) (*gmd.Renderer, error) {
	fd, err := os.ReadFile(font)
	if err != nil {
		return nil, err
	}
	th, _ := gmd.Preset(gmd.ThemeWhite)
	opts := gmd.Options{Width: width, Theme: &th, Font: fd, PNGCompression: png.BestSpeed, ImageScaler: draw.BiLinear, Strict: !untrusted}
	if untrusted {
		opts.ImageLoader = func(_, _ string) (image.Image, error) { return nil, errors.New("embedded images disabled") }
	}
	return gmd.New(opts)
}
