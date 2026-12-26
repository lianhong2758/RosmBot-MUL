package tools

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/PuerkitoBio/goquery"
	"trpc.group/trpc-go/trpc-agent-go/tool"
)

// 保留 tRPC 的参数声明，使用独立连接策略，不改变其他插件的 HTTP 客户端。
type webFetch struct{ tool.CallableTool }

var errPrivateAddress = errors.New("仅支持公网 HTTP/HTTPS 网页")
var sharedIPv4 = netip.MustParsePrefix("100.64.0.0/10")
var publicIPv6 = netip.MustParsePrefix("2000::/3")

func checkFetchURL(u *url.URL) error {
	if u.User != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errPrivateAddress
	}
	if p := u.Port(); p != "" && p != "80" && p != "443" {
		return errPrivateAddress
	}
	return nil
}

var fetchClient = &http.Client{
	Timeout: 25 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("重定向次数过多")
		}
		return checkFetchURL(req.URL)
	},
	Transport: &http.Transport{
		MaxResponseHeaderBytes: 64 << 10,
		IdleConnTimeout:        30 * time.Second,
		// 在 DNS 解析后检查每次实际拨号的地址，避免检查后再次解析。
		DialContext: (&net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
			addr, err := netip.ParseAddrPort(address)
			if err != nil {
				return errPrivateAddress
			}
			ip := addr.Addr().Unmap()
			if !ip.IsGlobalUnicast() || ip.IsPrivate() || sharedIPv4.Contains(ip) || ip.Is6() && !publicIPv6.Contains(ip) {
				return errPrivateAddress
			}
			return nil
		}}).DialContext,
	},
}

func (webFetch) Call(ctx context.Context, args []byte) (any, error) {
	var in struct{ URL, Prompt string }
	if json.Unmarshal(args, &in) != nil || strings.TrimSpace(in.Prompt) == "" {
		return nil, errors.New("缺少网址或提取要求")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, in.URL, nil)
	if err != nil || checkFetchURL(req.URL) != nil {
		return nil, errPrivateAddress
	}
	resp, err := fetchClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return map[string]any{"code": resp.StatusCode, "result": resp.Status}, nil
	}
	body := io.LimitReader(resp.Body, 2<<20)
	kind := strings.ToLower(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0])
	var content string
	switch {
	case strings.Contains(kind, "html"):
		doc, err := goquery.NewDocumentFromReader(body)
		if err != nil {
			return nil, err
		}
		doc.Find("script,style,noscript,svg,template").Remove()
		doc.Find("br,p,li,h1,h2,h3,h4,td,div").AfterHtml(" ")
		content = strings.Join(strings.Fields(doc.Find("body").Text()), " ")
	case strings.HasPrefix(kind, "text/"), strings.HasSuffix(kind, "json"), strings.HasSuffix(kind, "xml"):
		b, err := io.ReadAll(body)
		if err != nil {
			return nil, err
		}
		content = string(b)
	default:
		return "不支持此网页类型，请使用文本或 HTML 链接", nil
	}
	return map[string]any{"url": resp.Request.URL.String(), "code": resp.StatusCode, "result": Clip(content, 12000), "prompt": in.Prompt}, nil
}
