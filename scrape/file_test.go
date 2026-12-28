package scrape

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

func TestWhatAFileReallyIs(t *testing.T) {
	const pdf = "%PDF-1.7\n\x00\x01\x02\x03 1 0 obj"
	html := "<!doctype html>" + words
	n := testnet.New(t)
	var named, body string
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header()["Content-Type"] = []string{named}
		io.WriteString(w, body)
	}))
	s := newScraper(t, n, Config{})
	for _, tc := range []struct {
		named, body, want string // want is empty when the file is no text
	}{
		{"/", pdf, ""}, {";", pdf, ""}, {"text/html, text/html", pdf, ""}, {"text/plain", pdf, ""}, {"text/html", pdf, ""}, {"text", pdf, ""},
		{"application/json", "\x1f\x8b\x08\x00\x00", ""}, {"text/csv", "PK\x03\x04\x00\x00", ""}, {"text/plain", "a\x00\x01\x02", ""},
		{"/", html, "text/html"}, {"text/html, text/html", html, "text/html"}, {"html", html, "text/html"},
		{"text/html; charset", html, "text/html"}, {"text/plain", html, "text/plain"}, {"text/html", "\x01" + html, "text/html"},
		{"application/json", `{"a":1}`, "application/json"}, {"text/plain; charset=utf-16le", "a\x00b\x00", "text/plain"},
		{"text/markdown", "# Title", "text/markdown"}, {"application/xml", "<a/>", "application/xml"},
	} {
		named, body = tc.named, tc.body
		req := NewRequest("http://a.example/")
		req.RespectRobots = false
		r := get(t, s, req)
		if tc.want == "" && code(r) != fault.UnsupportedContent || tc.want != "" && (!r.OK || r.ContentType != tc.want) {
			t.Errorf("%q with %.10q: got %q, %v", tc.named, tc.body, r.ContentType, r.Error)
		}
	}
}

func TestTheLogNamesTheCause(t *testing.T) {
	var out strings.Builder
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(words))
	s := newScraper(t, n, Config{Worker: []string{"/usr/bin/true"}})
	r := get(t, s, NewRequest("http://a.example/secret"))
	if code(r) != fault.Internal || !strings.Contains(out.String(), "is not a page worker") || strings.Contains(out.String(), "secret") {
		t.Errorf("%v, and the log says %q", r.Error, out.String())
	}
}

func TestNewWarnsWithoutAWorker(t *testing.T) {
	var out strings.Builder
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	for _, tc := range []struct {
		worker []string
		warns  bool
	}{{nil, true}, {testWorker, false}} {
		out.Reset()
		s, err := New(Config{Worker: tc.worker})
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
		if strings.Contains(out.String(), "Worker") != tc.warns {
			t.Errorf("with %q: %q", tc.worker, out.String())
		}
	}
}

// TestPartOfAFile has a server that stops in the middle of its files.
func TestPartOfAFile(t *testing.T) {
	n := testnet.New(t)
	cut := map[string]bool{}
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]string{"/robots.txt": "User-agent: *\nAllow: /\n", "/": "<!doctype html>" + words, "/x.json": `{"a": 1}`}[r.URL.Path]
		if strings.HasSuffix(r.URL.Path, ".json") {
			w.Header().Set("Content-Type", "application/json")
		}
		if cut[r.URL.Path] {
			w.Header().Set("Content-Length", "100000")
		}
		io.WriteString(w, body)
	}))
	for _, tc := range []struct {
		cut, path string
		want      fault.Code
	}{
		{"/", "/", ""}, {"/x.json", "/x.json", fault.TooLarge}, {"/robots.txt", "/", fault.RobotsUnavailable},
	} {
		clear(cut)
		cut[tc.cut] = true
		r := get(t, newScraper(t, n, Config{}), NewRequest("http://a.example"+tc.path))
		if code(r) != tc.want || r.OK && (!r.Truncated || !strings.Contains(*r.Markdown, "Bakery")) {
			t.Errorf("%s: got %v, truncated %v", tc.cut, r.Error, r.Truncated)
		}
	}
}
