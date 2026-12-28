package fetch

import (
	"net/http"
	"net/url"
	"testing"
)

func TestRedirectToBytesOutsideASCII(t *testing.T) {
	at, _ := url.Parse("http://a.example/x")
	resp := &http.Response{StatusCode: 302, Header: http.Header{"Location": {"/caf\xe9?q=caf\xe9 1&r=%E9"}}}
	if got := redirect(at, resp).String(); got != "http://a.example/caf%E9?q=caf%E9%201&r=%E9" {
		t.Errorf("got %q", got)
	}
}
