package fetch

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPartialContent(t *testing.T) {
	for _, tc := range []struct {
		span            string
		partial, reject bool
	}{
		{"bytes 0-4/5", false, false}, {"bytes 0-4/100", true, false}, {"bytes 0-4/*", true, false}, {"bytes 0-5/6", true, false},
		{"bytes 3-7/10", false, true}, {"", true, false}, {"bytes 0-4/3", false, true},
	} {
		resp := &http.Response{StatusCode: 206, Header: http.Header{"Content-Range": {tc.span}}, Body: io.NopCloser(strings.NewReader("Hello"))}
		out, err := (Request{MaxBytes: 100}).read(t.Context(), nil, resp)
		if (err != nil) != tc.reject || !tc.reject && (out.Broken != tc.partial || out.Truncated != tc.partial) {
			t.Errorf("%q: %+v, %v", tc.span, out, err)
		}
	}
}
