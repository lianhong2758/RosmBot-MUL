package chatgpt

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

const (
	sandboxDir = "data/chatgpt/sandbox"
	chunkSize  = 32 << 10
	maxEntries = 128
)

var errAccess = errors.New("文件不可用或无权访问")

// 本地调试页可自填用户 ID，定时重放也没有原始事件，二者都不授予本机权限。
func platformMaster(c *rosm.Ctx) bool {
	if c == nil || c.Bot == nil || c.User.ID == "" || c.Raw == nil || !c.IsMaster() {
		return false
	}
	switch c.Card().BotType {
	case "QQ官方bot":
		switch c.PlatformType {
		case "C2C_MESSAGE_CREATE", "DIRECT_MESSAGE_CREATE", "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE", "AT_MESSAGE_CREATE", "MESSAGE_CREATE":
			return true
		}
	case "OneBot V11":
		return c.PlatformType == "private" || c.PlatformType == "group" || c.PlatformType == "guild"
	}
	return false
}

func trustedMaster(c *rosm.Ctx) bool {
	return platformMaster(c) && c.IsPrivate && (c.PlatformType == "private" || c.PlatformType == "C2C_MESSAGE_CREATE" || c.PlatformType == "DIRECT_MESSAGE_CREATE")
}

func mcpTurn(c *rosm.Ctx) bool {
	return platformMaster(c) && !strings.HasPrefix(c.Text, "//文件 ") && !strings.HasPrefix(c.Text, "//本机 ")
}

func extensionTurn(c *rosm.Ctx) bool {
	return trustedMaster(c) && strings.HasPrefix(c.Text, "//工具 ")
}

func hostTurn(c *rosm.Ctx) bool {
	return trustedMaster(c) && strings.HasPrefix(c.Text, "//本机 ")
}

func sandboxRoot(c *rosm.Ctx) (*os.Root, error) {
	if c == nil || c.Bot == nil || c.User.ID == "" {
		return nil, errAccess
	}
	key := c.SessionKey()
	if key.Platform == "" || key.BotID == "" {
		return nil, errAccess
	}
	raw, _ := json.Marshal(key)
	name := fmt.Sprintf("%x", sha256.Sum256(raw))
	if err := os.MkdirAll(sandboxDir, 0700); err != nil {
		return nil, errAccess
	}
	base, err := os.Lstat(sandboxDir)
	if err != nil || !base.IsDir() {
		return nil, errAccess
	}
	parent, err := os.OpenRoot(sandboxDir)
	if err != nil {
		return nil, errAccess
	}
	defer parent.Close()
	if err = parent.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, errAccess
	}
	info, err := parent.Lstat(name)
	if err != nil || !info.IsDir() {
		return nil, errAccess
	}
	root, err := parent.OpenRoot(name)
	if err != nil {
		return nil, errAccess
	}
	return root, nil
}

type fileRequest struct {
	Path   string `json:"path"`
	Offset int64  `json:"offset,omitempty"`
	Text   string `json:"text,omitempty"`
}

// 主人必须在本次消息中明确指定完整路径。文件内容不能授权读取另一个文件。
func hostPath(c *rosm.Ctx, path string) bool {
	if !hostTurn(c) || !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(c.Text, "//本机 "))
	if strings.HasPrefix(rest, "\"") {
		name, _, ok := strings.Cut(rest[1:], "\"")
		return ok && name == path
	}
	name, _, _ := strings.Cut(rest, " ")
	return name == path
}

func fileAccess(c *rosm.Ctx, op string, q fileRequest) (toolResult, error) {
	if q.Path == "" || len(q.Path) > 4096 || q.Offset < 0 {
		return toolResult{}, errAccess
	}
	if hostTurn(c) {
		if !hostPath(c, q.Path) || op == "file_create" {
			return toolResult{}, errAccess
		}
		return readEntry(os.Stat, os.Open, op, q)
	}
	if c == nil || !strings.HasPrefix(c.Text, "//文件 ") || !filepath.IsLocal(q.Path) || strings.ContainsAny(q.Path, ":\\") || !fs.ValidPath(q.Path) {
		return toolResult{}, errAccess
	}
	root, err := sandboxRoot(c)
	if err != nil {
		return toolResult{}, errAccess
	}
	defer root.Close()
	if op == "file_create" {
		return createNote(root, q)
	}
	return readEntry(root.Stat, root.Open, op, q)
}

func readEntry(stat func(string) (os.FileInfo, error), open func(string) (*os.File, error), op string, q fileRequest) (toolResult, error) {
	info, err := stat(q.Path)
	if err != nil {
		return toolResult{}, errAccess
	}
	canList := op == "file_list" && info.IsDir()
	canRead := op == "file_read" && info.Mode().IsRegular()
	if !canList && !canRead {
		return toolResult{}, errAccess
	}
	f, err := open(q.Path)
	if err != nil {
		return toolResult{}, errAccess
	}
	defer f.Close()
	if op == "file_list" {
		entries, err := f.ReadDir(maxEntries + 1)
		if err != nil && err != io.EOF {
			return toolResult{}, errAccess
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries[:min(len(entries), maxEntries)] {
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			names = append(names, name)
		}
		return localResult([]any{map[string]any{"entries": names, "truncated": len(entries) > maxEntries}})
	}
	if q.Offset > info.Size() {
		return toolResult{}, errAccess
	}
	data, err := io.ReadAll(io.NewSectionReader(f, q.Offset, chunkSize))
	if err != nil {
		return toolResult{}, errAccess
	}
	encoding, content := "utf-8", string(data)
	if !utf8.Valid(data) || strings.ContainsRune(content, 0) {
		encoding = "base64"
		content = base64.StdEncoding.EncodeToString(data)
	}
	return localResult([]any{map[string]any{"encoding": encoding, "content": content, "next_offset": q.Offset + int64(len(data)), "size": info.Size()}})
}

// 只新建沙盒根目录下的文本文件。禁止替换已有文件、跟随写入链接或创建可执行文件。
func createNote(root *os.Root, q fileRequest) (toolResult, error) {
	if len(q.Text) > chunkSize || strings.Contains(q.Path, "/") || !strings.HasSuffix(q.Path, ".txt") {
		return toolResult{}, errAccess
	}
	dir, err := root.Open(".")
	if err != nil {
		return toolResult{}, errAccess
	}
	defer dir.Close()
	entries, err := dir.ReadDir(maxEntries)
	if err != nil && err != io.EOF || len(entries) >= maxEntries {
		return toolResult{}, errAccess
	}
	f, err := root.OpenFile(q.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return toolResult{}, errAccess
	}
	_, err = f.WriteString(q.Text)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		root.Remove(q.Path)
		return toolResult{}, errAccess
	}
	return toolResult{Text: "已新建文本文件"}, nil
}

func addFileTools(c *rosm.Ctx, add func(toolRoute)) {
	host := hostTurn(c)
	if !host && (c == nil || c.Bot == nil || c.User.ID == "" || !strings.HasPrefix(c.Text, "//文件 ")) {
		return
	}
	scope := "使用沙盒内的相对路径，根目录为 .，分隔符为 /。"
	if host {
		scope = "只可使用用户在本条消息开头指定的本机绝对路径。"
	}
	for _, name := range []string{"file_list", "file_read", "file_create"} {
		props := map[string]any{"path": map[string]string{"type": "string"}}
		required := []string{"path"}
		desc := "列出目录内容。"
		switch name {
		case "file_read":
			desc = "按字节偏移读取普通文件，每次最多32 KiB。"
			props["offset"] = map[string]any{"type": "integer", "minimum": 0}
		case "file_create":
			if host {
				continue
			}
			desc = "仅当用户要求保存时，在沙盒根目录新建 .txt 文件，最多32 KiB，不可覆盖。"
			required = append(required, "text")
			props["text"] = map[string]string{"type": "string"}
		}
		schema := map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
		definition := functionDefinition{Name: name, Description: desc + scope, Parameters: schema}
		run := func(ctx context.Context, caller *rosm.Ctx, args string) (toolResult, error) {
			if caller != c || hostTurn(caller) != host {
				return toolResult{}, errAccess
			}
			var q fileRequest
			if json.Unmarshal([]byte(args), &q) != nil {
				return toolResult{}, errAccess
			}
			return fileAccess(caller, name, q)
		}
		add(toolRoute{Definition: toolDefinition{Type: "function", Function: definition}, Execute: run})
	}
}
