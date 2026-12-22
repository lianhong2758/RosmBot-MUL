package qq

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type mediaSource struct {
	url, name string
	data      []byte
}

func readSource(src, name string, kind, limit int) (mediaSource, error) {
	var m mediaSource
	if kind < 1 || kind > 4 {
		return m, errors.New("qq: invalid file type")
	}
	var reader io.Reader
	scheme, value, _ := strings.Cut(src, "://")
	switch scheme {
	case "file":
		f, err := os.Open(value)
		if err != nil {
			return m, errors.New("qq: cannot open media file")
		}
		defer f.Close()
		reader = f
		if name == "" {
			name = filepath.Base(value)
		}
	case "base64":
		reader = base64.NewDecoder(base64.StdEncoding, strings.NewReader(value))
	default:
		if scheme == "url" || scheme == "consturl" {
			src = value
		}
		u, err := url.Parse(src)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return m, errors.New("qq: invalid media URL")
		}
		m.url = src
		m.name = name
		return m, nil
	}
	data, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if err != nil || len(data) == 0 || len(data) > limit {
		return m, errors.New("qq: invalid or oversized media")
	}
	if name == "" {
		name = []string{"", "image.png", "video.mp4", "voice.silk", "file.bin"}[kind]
		if kind == 1 && http.DetectContentType(data) == "image/jpeg" {
			name = "image.jpg"
		}
	}
	m.name = filepath.Base(name)
	m.data = data
	return m, nil
}

func (c *Bot) upload(ctx context.Context, path, src, name string, kind int) (*UpFileResult, error) {
	m, err := readSource(src, name, kind, 200<<20)
	if err != nil {
		return nil, err
	}
	b := H{"file_type": kind, "srv_send_msg": false}
	if m.name != "" {
		b["file_name"] = m.name
	}
	switch {
	case m.url != "":
		b["url"] = m.url
	case len(m.data) <= 5<<20:
		b["file_data"] = m.data // encoding/json 将字节切片编码为 Base64。
	default:
		id, err := c.uploadParts(ctx, strings.TrimSuffix(path, "/files"), m, kind)
		if err != nil {
			return nil, err
		}
		b["upload_id"] = id
	}
	var r UpFileResult
	if err := c.call(ctx, "POST", path, b, &r); err != nil {
		return nil, err
	}
	if r.FileINFO == "" {
		return nil, errors.New("qq: missing file_info")
	}
	return &r, nil
}

// 预签名地址单独请求，不带 QQ 凭据，不将签名写入错误信息。
func putSigned(ctx context.Context, target, mime string, data []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "PUT", target, bytes.NewReader(data))
	if err != nil || req.URL.Scheme != "https" || req.URL.User != nil {
		return "", errors.New("qq: invalid upload URL")
	}
	if mime != "" {
		req.Header.Set("Content-Type", mime)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", errors.New("qq: upload failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("qq: upload HTTP %d", resp.StatusCode)
	}
	return strings.Trim(resp.Header.Get("ETag"), "\""), nil
}

func (c *Bot) uploadParts(ctx context.Context, path string, m mediaSource, kind int) (string, error) {
	var plan struct {
		ID    string      `json:"upload_id"`
		Size  json.Number `json:"block_size"`
		Parts []struct {
			Index int    `json:"index"`
			URL   string `json:"presigned_url"`
		} `json:"parts"`
	}
	data := m.data
	b := H{"file_type": kind, "file_name": m.name, "file_size": strconv.Itoa(len(data)), "md5": fmt.Sprintf("%x", md5.Sum(data)), "sha1": fmt.Sprintf("%x", sha1.Sum(data)), "md5_10m": fmt.Sprintf("%x", md5.Sum(data[:min(len(data), 10002432)]))}
	if err := c.call(ctx, "POST", path+"/upload_prepare", b, &plan); err != nil {
		return "", err
	}
	size, err := strconv.Atoi(plan.Size.String())
	if err != nil || size <= 0 || plan.ID == "" || len(plan.Parts) != 1+(len(data)-1)/size {
		return "", errors.New("qq: invalid upload plan")
	}
	for i, p := range plan.Parts {
		if i != p.Index {
			return "", errors.New("qq: unexpected upload index")
		}
		block := data[:min(size, len(data))]
		data = data[len(block):]
		if _, err := putSigned(ctx, p.URL, "", block); err != nil {
			return "", err
		}
		finish := H{"upload_id": plan.ID, "part_index": i, "block_size": strconv.Itoa(len(block)), "md5": fmt.Sprintf("%x", md5.Sum(block))}
		if err := c.call(ctx, "POST", path+"/upload_part_finish", finish, nil); err != nil {
			return "", err
		}
	}
	return plan.ID, nil
}

func (c *Bot) sendImage(ctx *rosm.Ctx, path string, b H, m mediaSource) rosm.H {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range b {
		s, ok := v.(string)
		if !ok {
			raw, err := json.Marshal(v)
			if err != nil {
				return failure(err.Error())
			}
			s = string(raw)
		}
		if err := w.WriteField(k, s); err != nil {
			return failure(err.Error())
		}
	}
	f, err := w.CreateFormFile("file_image", m.name)
	if err != nil {
		return failure(err.Error())
	}
	if _, err = f.Write(m.data); err != nil {
		return failure(err.Error())
	}
	if err = w.Close(); err != nil {
		return failure(err.Error())
	}
	var r sendResult
	err = c.callBytes(ctx.Context(), "POST", path, w.FormDataContentType(), buf.Bytes(), &r)
	return r.result(err)
}
