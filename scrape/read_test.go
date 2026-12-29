package scrape

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/worker"
)

func TestFillShell(t *testing.T) {
	pool, err := worker.NewPool(nil, 1, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	u, _ := url.Parse("https://a.example")
	for _, size := range []int{2400000, 1800000} {
		req := NewRequest(u.String())
		req.MaxBytes = int64(size + 100)
		req.Formats = nil
		req.Selectors = map[string]string{"a": "p", "b": "p", "c": "p", "d": "p", "e": "p", "f": "p"}
		req.Expect.Contains = []string{"tail"}
		r := &reading{s: &Scraper{workers: pool}, req: req, url: u, result: &Result{}}
		r.who = r
		d := &document{url: u, status: 200, contentType: "text/html", source: "<p>" + strings.Repeat("x", size) + "</p>tail<iframe src='/frame'></iframe>"}
		if err := r.inspect(t.Context(), d); err != nil || d.answer.Content != nil || len(d.missing) > 0 {
			t.Fatalf("first pass: %v", err)
		}
		err := r.fill(t.Context(), d)
		if size < 2000000 {
			if err == nil || fault.From(err, fault.Internal).Code != fault.TooLarge {
				t.Errorf("got %v", err)
			}
		} else if err != nil || !r.result.Truncated || len(d.missing) != 1 || r.result.ContentHash != "" {
			t.Errorf("cut: %v, missing %v, hash %q", err, d.missing, r.result.ContentHash)
		}
	}
}

func TestPDFCachePolicy(t *testing.T) {
	r := &reading{req: NewRequest("https://a.example/download"), how: how{links: true}}
	key := cacheKey(r)
	r.how.noPDF = true
	if cacheKey(r) == key {
		t.Fatal("cache ignores include_pdfs")
	}
	key = cacheKey(r)
	r.req.Frames = false
	if cacheKey(r) == key {
		t.Error("cache ignores frames")
	}
}

// TestOldHashes has the options as they were written before frames was one of them.
func TestOldHashes(t *testing.T) {
	const before = `1 {"formats":["markdown","metadata"],"main_content":true,"render":"auto","engine":"auto","proxy":"auto","max_bytes":5000000}`
	if got := DefaultOptions().hashKey(); got != before {
		t.Errorf("got %s", got)
	}
}

func TestBrowserPartialContent(t *testing.T) {
	d := &document{status: 206, engine: Chromium, contentType: "text/plain", header: http.Header{"Content-Range": {"bytes 0-4/100"}}}
	r := &reading{}
	if err := r.inspect(t.Context(), d); err != nil || !d.partial || !d.truncated {
		t.Errorf("got %+v, %v", d, err)
	}
}

func TestMalformedCrawlStart(t *testing.T) {
	if err := NewCrawlRequest("https://a.example/%zz").Validate(); err == nil {
		t.Error("accepted malformed URL")
	}
}
