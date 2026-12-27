package echo

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

var fonts = map[string]string{
	"dir": FontPath, "regular": FontFile, "bold": BoldFontFile,
	"sakura": SakuraFontFile, "consolas": ConsolasFontFile,
	"syumatu": SyumatuFontFile, "nisi": NisiFontFile,
	"violet": VioletEvergardenFontFile, "glow": GlowSansFontFile,
	"impact": ImpactFontFile, "hachimarupop": HachiMaruPopRegularFontFile,
	"maoken": MaokenFontFile,
}

func registerFunctions(render *renderConfig, folder string) {
	functions := map[string]rosm.PluginFunc{
		//@0 fontname
		"echo.font.get": func(args []string) ([]any, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("expected [fontName]")
			}
			path, ok := fonts[args[0]]
			if !ok {
				return nil, fmt.Errorf("unknown font %q", args[0])
			}
			return []any{path}, nil
		},
		// 只在内存绘制，返回 PNG 字节。
		"echo.draw.mdnf": func(args []string) ([]any, error) {
			if len(args) < 1 || len(args) > 2 {
				return nil, errors.New("expected markdown [width]")
			}
			cfg := *render
			if len(args) == 2 {
				width, err := strconv.Atoi(args[1])
				if err != nil || width < 1 {
					return nil, errors.New("invalid markdown width")
				}
				cfg.Width = width
			}
			data, err := cfg.drawMessage(args[0])
			if err != nil {
				return nil, err
			}
			return []any{data}, nil
		},
		// 绘制到文件，返回 PNG 路径。
		"echo.draw.md": func(args []string) ([]any, error) {
			if len(args) < 1 || len(args) > 4 {
				return nil, errors.New("expected markdown [font [path [width]]]")
			}
			font, width := render.Font, render.Width
			if len(args) >= 2 {
				font = args[1]
			}
			var path string
			if len(args) >= 3 {
				path = args[2]
			} else {
				path = folder + "md-" + strconv.FormatUint(rand.Uint64(), 10) + ".png"
			}
			if len(args) == 4 {
				width, _ = strconv.Atoi(args[3])
			}
			if width < 1 {
				return nil, errors.New("invalid markdown width")
			}
			return []any{path}, DrawMD(args[0], font, path, width)
		},
	}
	for name, fn := range functions {
		if err := rosm.RegisterFunc(name, fn); err != nil {
			panic(err)
		}
	}
}
