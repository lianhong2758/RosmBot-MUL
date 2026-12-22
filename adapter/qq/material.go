package qq

import (
	"crypto/md5"
	"crypto/sha1"
	"errors"
	"fmt"
	"net/http"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

// MarkdownImage 只保留可复用的素材信息，省略临时预览地址。
type MarkdownImage struct {
	ID  string `json:"image_id"`
	URL string `json:"url"`
	TTL int    `json:"ttl"`
}

func UploadMarkdownImage(ctx *rosm.Ctx, data []byte) (*MarkdownImage, error) {
	mime := http.DetectContentType(data)
	ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp"}[mime]
	if ext == "" || len(data) > 10<<20 {
		return nil, errors.New("qq: invalid Markdown image format or size")
	}
	var plan struct {
		ID  string `json:"upload_id"`
		URL string `json:"presigned_url"`
	}
	b := H{"file_name": "image." + ext, "file_size": len(data), "content_type": mime, "md5": fmt.Sprintf("%x", md5.Sum(data)), "sha1": fmt.Sprintf("%x", sha1.Sum(data))}
	if err := invoke(ctx, "POST", "/v2/media-images/prepare", b, &plan); err != nil {
		return nil, err
	}
	if plan.ID == "" {
		return nil, errors.New("qq: missing upload_id")
	}
	etag, err := putSigned(ctx.Context(), plan.URL, mime, data)
	if err != nil {
		return nil, err
	}
	if etag == "" {
		return nil, errors.New("qq: missing image ETag")
	}
	var result MarkdownImage
	if err := invoke(ctx, "POST", "/v2/media-images/complete", H{"upload_id": plan.ID, "md5": etag}, &result); err != nil {
		return nil, err
	}
	if result.URL == "" {
		return nil, errors.New("qq: missing image URL")
	}
	return &result, nil
}
