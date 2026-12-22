package walle

import (
	"fmt"
	"strconv"
	"unicode/utf8"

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
		"public.font.get": func(args []string) ([]any, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("expected [fontName]")
			}
			path, ok := fonts[args[0]]
			if !ok {
				return nil, fmt.Errorf("unknown font %q", args[0])
			}
			return []any{path}, nil
		},
		"public.draw.pic":   drawFunction(StringToPic),
		"public.draw.shake": drawFunction(StringToShake),
		"public.wallet.get": func(args []string) ([]any, error) {
			if len(args) != 1 || args[0] == "" {
				return nil, fmt.Errorf("expected [uid]")
			}
			money, err := getWalletOf(args[0])
			return []any{money}, err
		},
		"public.wallet.add": func(args []string) ([]any, error) {
			if len(args) != 2 || args[0] == "" {
				return nil, fmt.Errorf("expected [uid, delta]")
			}
			delta, err := strconv.Atoi(args[1])
			if err != nil {
				return nil, fmt.Errorf("invalid delta: %w", err)
			}
			return []any{}, addWalletOf(args[0], delta)
		},
		"public.wallet.list": func(args []string) ([]any, error) {
			if len(args) < 2 || (args[0] != "asc" && args[0] != "desc") {
				return nil, fmt.Errorf("expected [asc|desc, uid, ...]")
			}
			wallets, err := getGroupWalletOf(args[1:], args[0] == "desc")
			return []any{wallets}, err
		},
	}
	for name, fn := range functions {
		if err := rosm.RegisterFunc(name, fn); err != nil {
			panic(err)
		}
	}
}

func drawFunction(draw func(string, string) ([]byte, error)) rosm.PluginFunc {
	return func(args []string) ([]any, error) {
		if len(args) != 2 || args[0] == "" {
			return nil, fmt.Errorf("expected [text, fontName]")
		}
		if utf8.RuneCountInString(args[0]) > 4000 {
			return nil, fmt.Errorf("text exceeds 4000 characters")
		}
		path, ok := fonts[args[1]]
		if !ok || args[1] == "dir" {
			return nil, fmt.Errorf("unknown font %q", args[1])
		}
		pic, err := draw(args[0], path)
		return []any{pic}, err
	}
}
