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

func init() {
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
		//@0 md @1 fontpath @2 filepath
		"echo.draw.md": func(args []string) ([]any, error) {
			switch len(args) {
			case 1:
				filepath := "data/echo/md-" + strconv.FormatUint(uint64(rand.Uint32()), 10) + ".png"
				err := DrawMD(args[0], MaokenFontFile, filepath, 850)
				return []any{filepath}, err

			case 2:
				filepath := "data/echo/md-" + strconv.FormatUint(uint64(rand.Uint32()), 10) + ".png"
				err := DrawMD(args[0], args[1], filepath, 850)
				return []any{filepath}, err
			case 3:
				err := DrawMD(args[0], args[1], args[2], 850)
				return []any{args[2]}, err
			case 4:
				w, _ := strconv.Atoi(args[3])
				err := DrawMD(args[0], args[1], args[2], w)
				return []any{args[2]}, err
			default:
				return nil, errors.New("nil args input error")
			}
		},
	}
	for name, fn := range functions {
		if err := rosm.RegisterFunc(name, fn); err != nil {
			panic(err)
		}
	}
}
