package local

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	_ "golang.org/x/image/webp"
)

const maxMediaSize = 8 << 20

type mediaItem struct {
	data []byte
	mime string
}
type mediaStore struct {
	sync.Mutex
	items map[string]mediaItem
	order []string
	bytes int
}

func (store *mediaStore) put(data []byte, mime string) string {
	store.Lock()
	defer store.Unlock()
	if store.items == nil {
		store.items = make(map[string]mediaItem)
	}
	id := uuid.NewString()
	store.items[id] = mediaItem{data: bytes.Clone(data), mime: mime}
	store.order = append(store.order, id)
	store.bytes += len(data)
	for len(store.order) > 128 || store.bytes > 32<<20 {
		old := store.order[0]
		store.bytes -= len(store.items[old].data)
		delete(store.items, old)
		store.order = store.order[1:]
	}
	return "/media/" + id
}

func (bot *Bot) serveMedia(w http.ResponseWriter, r *http.Request) {
	bot.media.Lock()
	item, ok := bot.media.items[r.PathValue("id")]
	bot.media.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	if item.mime == "application/octet-stream" {
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	w.Header().Set("Content-Type", item.mime)
	w.Header().Set("Content-Length", fmt.Sprint(len(item.data)))
	_, _ = w.Write(item.data)
}

func decodeImage(source string) ([]byte, error) {
	encoded := ""
	if strings.HasPrefix(source, "base64://") {
		encoded = strings.TrimPrefix(source, "base64://")
	}
	if strings.HasPrefix(source, "data:image/") {
		prefix, data, ok := strings.Cut(source, ",")
		if ok && strings.HasSuffix(prefix, ";base64") {
			encoded = data
		}
	}
	if encoded == "" || len(encoded) > 6<<20 {
		return nil, fmt.Errorf("expected a base64 PNG/JPEG/GIF/WebP image up to 4 MiB")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > 4<<20 {
		return nil, fmt.Errorf("invalid or oversized image")
	}
	if err := validateImage(data); err != nil {
		return nil, err
	}
	return data, nil
}

func validateImage(data []byte) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" && format != "jpeg" && format != "gif" && format != "webp" {
		return fmt.Errorf("only PNG/JPEG/GIF/WebP images are supported")
	}
	if config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 16_000_000 {
		return fmt.Errorf("image dimensions exceed limits")
	}
	return nil
}

func (bot *Bot) prepareSegments(ctx *rosm.Ctx, segments message.Message) (message.Message, error) {
	result := make(message.Message, 0, len(segments))
	for _, segment := range segments {
		copy := message.MessageSegment{Type: segment.Type, Data: make(message.H)}
		for key, value := range segment.Data {
			if len(value) > 64<<10 && key != "file" {
				value = value[:64<<10] + "…"
			}
			copy.Data[key] = value
		}
		switch copy.Type {
		case "replyuser":
			copy.Type = "reply"
			copy.Data["id"] = ctx.MessageID
		case "file":
			encoded, ok := strings.CutPrefix(copy.Data["file"], "base64://")
			if !ok || len(encoded) > base64.StdEncoding.EncodedLen(maxMediaSize) {
				return nil, fmt.Errorf("unsupported or oversized file")
			}
			data, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil || len(data) == 0 || len(data) > maxMediaSize {
				return nil, fmt.Errorf("invalid file")
			}
			copy.Data = message.H{"name": copy.Data["name"], "file": bot.media.put(data, "application/octet-stream")}
		case "image", "video":
			source := copy.Data["file"]
			if source == "" {
				source = copy.Data["url"]
			}
			uri, err := bot.mediaURI(source, copy.Type)
			if err != nil {
				copy = message.Text("[", copy.Type, ": ", err, "]")
			} else {
				copy.Data = message.H{"file": uri}
			}
		}
		result = append(result, copy)
	}
	return result, nil
}

func (bot *Bot) mediaURI(source, kind string) (string, error) {
	source = strings.TrimPrefix(source, "url://")
	source = strings.TrimPrefix(source, "consturl://")
	if parsed, err := url.Parse(source); err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" {
		return source, nil
	}
	var data []byte
	var err error
	switch {
	case strings.HasPrefix(source, "base64://") || strings.HasPrefix(source, "data:image/"):
		data, err = decodeImage(source)
	case strings.HasPrefix(source, "file://"):
		path := strings.TrimPrefix(source, "file://")
		// 同时兼容 file://D:/path 和 file:///D:/path。
		if len(path) > 3 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		file, openErr := os.Open(filepath.FromSlash(path))
		if openErr != nil {
			return "", fmt.Errorf("cannot read local media")
		}
		defer file.Close()
		data, err = io.ReadAll(io.LimitReader(file, maxMediaSize+1))
	default:
		return "", fmt.Errorf("unsupported media source")
	}
	if err != nil {
		return "", err
	}
	if len(data) > maxMediaSize {
		return "", fmt.Errorf("local media exceeds 8 MiB")
	}
	if kind == "image" {
		if err := validateImage(data); err != nil {
			return "", err
		}
	}
	mime := http.DetectContentType(data)
	if kind == "video" && !strings.HasPrefix(mime, "video/") {
		return "", fmt.Errorf("unsupported video format")
	}
	return bot.media.put(data, mime), nil
}
