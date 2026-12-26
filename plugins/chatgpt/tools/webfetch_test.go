package tools

import (
	"errors"
	"testing"
)

func TestWebFetchBlocked(t *testing.T) {
	for _, target := range []string{"http://127.0.0.1", "http://[::1]", "http://[::ffff:127.0.0.1]", "http://10.0.0.1", "http://169.254.169.254", "file:///etc/hosts", "https://example.org:8080"} {
		_, err := (webFetch{}).Call(t.Context(), []byte(`{"url":"`+target+`","prompt":"title"}`))
		if !errors.Is(err, errPrivateAddress) {
			t.Errorf("%s: %v", target, err)
		}
	}
}
