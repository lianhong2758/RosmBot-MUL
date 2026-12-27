package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/lianhong2758/RosmBot-MUL/message"
	_ "golang.org/x/image/webp"
	"trpc.group/trpc-go/trpc-agent-go/tool"
)

type senderKey struct{}
type sender func(context.Context, message.MessageSegment) bool

// WithSender 仅为当前请求绑定发送目标，工具注册表由所有会话共享。
func WithSender(ctx context.Context, send func(context.Context, message.MessageSegment) bool) context.Context {
	return context.WithValue(ctx, senderKey{}, sender(send))
}

type imagesKey struct{}

// WithImages 只允许引用本次请求实际包含的用户图片。
func WithImages(ctx context.Context, urls []string) context.Context {
	return context.WithValue(ctx, imagesKey{}, urls)
}

type sendMedia struct{ workspace string }
type mediaArgs struct {
	Index int    `json:"-"`
	Path  string `json:"file_path"`
	Kind  string `json:"kind"`
}

func (sendMedia) Declaration() *tool.Declaration {
	return &tool.Declaration{
		Name: "SendMedia", Description: "仅在主人明确要求时向当前会话重发对话图片或发送工作目录内的文件（最多 8 MiB）或图片（PNG/JPEG/GIF/WebP，最多 4 MiB）。群聊中所有人可见。发送结果不确定时不要自动重试。",
		InputSchema: &tool.Schema{Type: "object", Required: []string{"file_path", "kind"}, AdditionalProperties: false,
			Properties: map[string]*tool.Schema{
				"file_path": {Type: "string", Description: "工作目录相对路径，或重发图片时使用图片前的编号 image:1、image:2 等"},
				"kind":      {Type: "string", Enum: []any{"image", "file"}, Description: "image 直接显示图片，file 按原文件名发送附件"},
			}},
	}
}

func parseMedia(args []byte) (mediaArgs, error) {
	var in mediaArgs
	if json.Unmarshal(args, &in) != nil || (in.Kind != "image" && in.Kind != "file") {
		return mediaArgs{}, errors.New("请指定发送类型 image 或 file")
	}
	if id, ok := strings.CutPrefix(in.Path, "image:"); ok {
		n, err := strconv.Atoi(id)
		if err != nil || n < 1 || strconv.Itoa(n) != id || in.Kind != "image" {
			return mediaArgs{}, errors.New("重发图片请使用 image:正整数 和 image 类型")
		}
		in.Index = n
		return in, nil
	}
	if !filepath.IsLocal(in.Path) || len(in.Path) > 512 || strings.Contains(in.Path, ":") || strings.IndexFunc(in.Path, unicode.IsControl) >= 0 {
		return mediaArgs{}, errors.New("请指定工作目录内的相对路径和发送类型 image 或 file")
	}
	return in, nil
}

func (s sendMedia) Call(ctx context.Context, args []byte) (any, error) {
	send, _ := ctx.Value(senderKey{}).(sender)
	if send == nil || ctx.Err() != nil {
		return nil, errors.New("当前会话不可用")
	}
	in, err := parseMedia(args)
	if err != nil {
		return nil, err
	}
	limit := int64(8 << 20)
	if in.Kind == "image" {
		limit = 4 << 20
	}
	var src io.Reader
	if in.Index > 0 {
		urls, _ := ctx.Value(imagesKey{}).([]string)
		if in.Index > len(urls) {
			return "当前对话中没有该图片，请核对编号或请主人重新上传", nil
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, urls[in.Index-1], nil)
		if err != nil || checkFetchURL(req.URL) != nil {
			return "图片地址不支持，请重新上传", nil
		}
		resp, err := fetchClient.Do(req)
		if err != nil {
			return "下载原图失败，请重新上传", nil
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "原图链接不可用，请重新上传", nil
		}
		src = resp.Body
	} else {
		f, err := os.OpenInRoot(s.workspace, in.Path)
		if err != nil {
			return "无法打开工作目录内的文件", nil
		}
		defer f.Close()
		stat, err := f.Stat()
		if err != nil || !stat.Mode().IsRegular() || stat.Size() == 0 || stat.Size() > limit {
			return "仅支持非空普通文件，图片上限 4 MiB，文件上限 8 MiB", nil
		}
		src = f
	}
	data, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil || len(data) == 0 || int64(len(data)) > limit {
		return "读取失败或文件超限", nil
	}
	var part message.MessageSegment
	if in.Kind == "image" {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || (format != "png" && format != "jpeg" && format != "gif" && format != "webp") || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
			return "图片格式或尺寸不支持，可询问主人是否改为文件发送", nil
		}
		part = message.ImageByte(data)
	} else {
		part = message.FileByte(filepath.Base(in.Path), data)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !send(ctx, part) {
		return "平台未确认发送成功，请勿自动重试", nil
	}
	return "已发送到当前会话", nil
}
