package local

import (
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

//go:embed web/index.html web/app.js web/style.css
var webFiles embed.FS

type Incoming struct {
	Text     string   `json:"text"`
	UserID   string   `json:"user_id"`
	UserName string   `json:"user_name"`
	GroupID  string   `json:"group_id"`
	GuildID  string   `json:"guild_id"`
	Role     string   `json:"role"`
	AtMe     bool     `json:"at_me"`
	ReplyTo  string   `json:"reply_to"`
	Images   []string `json:"images"`
}

func validID(value string) bool {
	if len(value) == 0 || len(value) > 40 {
		return false
	}
	for _, r := range value {
		allowed := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.'
		if !allowed {
			return false
		}
	}
	return true
}

func (bot *Bot) handler() http.Handler {
	mux := http.NewServeMux()
	for path, file := range map[string]string{"/": "index.html", "/app.js": "app.js", "/style.css": "style.css"} {
		pattern := "GET " + path
		if path == "/" {
			pattern = "GET /{$}"
		}
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			data, _ := webFiles.ReadFile("web/" + file)
			w.Header().Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "text/javascript; charset=utf-8", "style.css": "text/css; charset=utf-8"}[file])
			_, _ = w.Write(data)
		})
	}
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		user := "10001"
		if len(bot.card.Master) > 0 {
			user = bot.card.Master[0]
		}
		writeJSON(w, http.StatusOK, map[string]any{"bot": bot.card, "default_user": user, "default_group": "local-room"})
	})
	mux.HandleFunc("POST /api/messages", bot.receive)
	mux.HandleFunc("GET /api/events", bot.events)
	mux.HandleFunc("GET /media/{id}", bot.serveMedia)
	mux.HandleFunc("GET /avatar.png", func(w http.ResponseWriter, r *http.Request) {
		pic := image.NewRGBA(image.Rect(0, 0, 128, 128))
		for y := range 128 {
			for x := range 128 {
				shade := color.RGBA{R: 26, G: 123, B: 109, A: 255}
				if (x/32+y/32)%2 == 0 {
					shade = color.RGBA{R: 215, G: 238, B: 220, A: 255}
				}
				pic.SetRGBA(x, y, shade)
			}
		}
		w.Header().Set("Content-Type", "image/png")
		_ = png.Encode(w, pic)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: http: https: blob:; media-src 'self' http: https: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		// 只接受回环主机以及同源浏览器，避免其他网页调用本机测试机器人的主人功能。
		host, port, err := net.SplitHostPort(r.Host)
		if err != nil {
			http.Error(w, "invalid local host", http.StatusForbidden)
			return
		}
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "local host required", http.StatusForbidden)
			return
		}
		if expected, parseErr := url.Parse(bot.URL()); parseErr == nil && expected.Host != "" && expected.Port() != port {
			http.Error(w, "invalid local port", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			http.Error(w, "same origin required", http.StatusForbidden)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "same origin required", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (bot *Bot) receive(w http.ResponseWriter, r *http.Request) {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		http.Error(w, "application/json required", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input Incoming
	if err := decoder.Decode(&input); err != nil {
		http.Error(w, "invalid message JSON", http.StatusBadRequest)
		return
	}
	if decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "expected one message", http.StatusBadRequest)
		return
	}
	if !validID(input.UserID) || !validID(input.GroupID) || (input.GuildID != "" && !validID(input.GuildID)) || utf8.RuneCountInString(input.UserName) > 80 || len(input.Text) > 64<<10 || len(input.ReplyTo) > 80 {
		http.Error(w, "ID must be 1-40 ASCII letters/digits/._-; message fields exceed limits", http.StatusBadRequest)
		return
	}
	if input.Role != "member" && input.Role != "admin" && input.Role != "owner" {
		http.Error(w, "unknown role", http.StatusBadRequest)
		return
	}
	if len(input.Images) > 1 {
		http.Error(w, "one image per message", http.StatusBadRequest)
		return
	}
	select {
	case <-bot.done:
		http.Error(w, "adapter closed", http.StatusServiceUnavailable)
		return
	default:
	}
	select {
	case bot.active <- struct{}{}:
	default:
		http.Error(w, "too many running messages", http.StatusTooManyRequests)
		return
	}
	var segments message.Message
	if input.ReplyTo != "" {
		segments = append(segments, message.ReplyOther(input.ReplyTo))
	}
	if input.AtMe {
		segments = append(segments, message.AT(bot.card.BotID))
	}
	contentStart := len(segments)
	segments = append(segments, message.Text(input.Text))
	for _, source := range input.Images {
		data, err := decodeImage(source)
		if err != nil {
			<-bot.active
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		path := bot.media.put(data, http.DetectContentType(data))
		uri := bot.URL() + path
		segments = append(segments, message.MessageSegment{Type: "image", Data: message.H{"file": uri, "url": uri}})
	}
	id := uuid.NewString()
	if input.UserName == "" {
		input.UserName = input.UserID
	}
	entry := Entry{ID: id, Direction: "user", Time: time.Now(), UserID: input.UserID, UserName: input.UserName, GroupID: input.GroupID, GuildID: input.GuildID, ReplyTo: input.ReplyTo, Segments: segments}
	bot.hub.publish(packet{Kind: "message", Message: &entry})
	body, named := rosm.StripBotPrefix(segments[contentStart:], "", rosm.GetRosmConfig().BotName)
	ctx := rosm.NewCtx(bot, rosm.Event{
		GroupID: input.GroupID, GuildID: input.GuildID, GroupName: "本地测试",
		User:      rosm.User{ID: input.UserID, Name: input.UserName, Role: input.Role},
		MessageID: id, IsAtMe: named || input.AtMe || strings.HasPrefix(input.GroupID, "-"),
		Message: body, ReplyMessageID: input.ReplyTo, Raw: input,
	}).WithContext(bot.lifetime)
	go func() {
		defer func() { <-bot.active; bot.hub.publish(packet{Kind: "done", MessageID: id}) }()
		ctx.Dispatch()
	}()
	writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
}

func (bot *Bot) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	after, _ := strconv.ParseUint(r.Header.Get("Last-Event-ID"), 10, 64)
	history, client, unsubscribe := bot.hub.subscribe(after)
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	write := func(data string) bool {
		_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.WriteString(w, data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !write(": connected\nretry: 1500\n\n") {
		return
	}
	send := func(event wireEvent) bool { return write(fmt.Sprintf("id: %d\ndata: %s\n\n", event.seq, event.data)) }
	for _, event := range history {
		if !send(event) {
			return
		}
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-bot.done:
			return
		case <-r.Context().Done():
			return
		case event, ok := <-client:
			if !ok || !send(event) {
				return
			}
		case <-ticker.C:
			if !write(": heartbeat\n\n") {
				return
			}
		}
	}
}
