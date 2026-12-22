package qq

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type apiClient struct {
	mu     sync.Mutex
	base   string
	access string
	expiry time.Time
}

var httpClient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (a *apiClient) endpoint(path string) string {
	if a.base != "" {
		return a.base + path
	}
	return host + path
}

type APIError struct{ Status, Code int }

func (e *APIError) Error() string { return fmt.Sprintf("qq: HTTP %d, code %d", e.Status, e.Code) }

func request(ctx context.Context, method, url, auth, app, mime string, data []byte, out any) error {
	r, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", mime)
	if auth != "" {
		r.Header.Set("Authorization", auth)
		r.Header.Set("X-Union-Appid", app)
	}
	resp, err := httpClient.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	var meta CodeMessageBase
	_ = json.Unmarshal(b, &meta)
	if resp.StatusCode/100 != 2 || meta.Code != 0 {
		return &APIError{resp.StatusCode, meta.Code}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

func AccessToken(id, secret string) (*AccessTokenStr, error) {
	return fetchToken(context.Background(), urlAccessToken, id, secret)
}

func fetchToken(ctx context.Context, url, id, secret string) (*AccessTokenStr, error) {
	b, _ := json.Marshal(H{"appId": id, "clientSecret": secret})
	var t struct {
		Access string      `json:"access_token"`
		TTL    json.Number `json:"expires_in"`
	}
	if err := request(ctx, "POST", url, "", "", "application/json", b, &t); err != nil {
		return nil, err
	}
	n, err := t.TTL.Int64()
	if err != nil || n <= 0 || t.Access == "" {
		return nil, errors.New("qq: invalid access token response")
	}
	return &AccessTokenStr{t.Access, t.TTL.String()}, nil
}

func (c *Bot) authorization(ctx context.Context, invalid string) (string, error) {
	a := &c.api
	a.mu.Lock()
	defer a.mu.Unlock()
	if invalid != "" && a.access == invalid {
		a.access = ""
	}
	if a.access != "" && time.Now().Before(a.expiry) {
		return a.access, nil
	}
	start := time.Now()
	t, err := fetchToken(ctx, a.endpoint("/app/getAppAccessToken"), c.BotToken.AppId, c.BotToken.AppSecret)
	if err != nil {
		return "", err
	}
	n, _ := strconv.Atoi(t.ExpiresIn)
	ttl := time.Duration(n) * time.Second
	a.expiry = start.Add(ttl - min(ttl/10, 55*time.Second))
	a.access = "QQBot " + t.AccessToken
	return a.access, nil
}

func (c *Bot) Authorization() string { s, _ := c.authorization(context.Background(), ""); return s }

func (c *Bot) call(ctx context.Context, method, path string, body, out any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	return c.callBytes(ctx, method, path, "application/json", data, out)
}
func (c *Bot) callBytes(ctx context.Context, method, path, mime string, data []byte, out any) error {
	var err error
	var invalid string
	for i := 0; i < 2; i++ {
		auth, e := c.authorization(ctx, invalid)
		if e != nil {
			return e
		}
		err = request(ctx, method, c.api.endpoint(path), auth, c.BotToken.AppId, mime, data, out)
		var api *APIError
		if !errors.As(err, &api) || (api.Status != 401 && api.Code != 40011027) {
			return err
		}
		invalid = auth
	}
	return err
}

func (c *Bot) GetOpenAPI(path string, body, out any) error {
	return c.call(context.Background(), "GET", path, body, out)
}
