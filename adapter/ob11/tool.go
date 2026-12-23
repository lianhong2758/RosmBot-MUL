package ob11

import (
	"encoding/base64"
	"net/url"
	"strings"
)

func resolveURI(addr string) (network, address string) {
	network, address = "tcp", addr
	uri, err := url.Parse(addr)
	if err == nil && uri.Scheme != "" {
		scheme, ext, _ := strings.Cut(uri.Scheme, "+")
		if ext != "" {
			network = ext
			uri.Scheme = scheme // remove `+unix`/`+tcp4`
			if ext == "unix" {
				uri.Host, uri.Path, _ = strings.Cut(uri.Path, ":")
				uri.Host = base64.RawURLEncoding.EncodeToString([]byte(uri.Host)) // special handle for unix
			}
			address = uri.String()
		}
	}
	return
}
