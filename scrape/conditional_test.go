package scrape

import (
	"net/http"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

const changedAt = "Mon, 28 Dec 2026 10:00:00 GMT"

// versioned answers 304 to who knows the version. It notes what it was asked.
func versioned(version *string, asked *http.Header, body http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		*asked = r.Header.Clone()
		w.Header().Set("ETag", *version)
		w.Header().Set("Last-Modified", changedAt)
		if r.Header.Get("If-None-Match") == *version || r.Header.Get("If-None-Match") == "" && r.Header.Get("If-Modified-Since") == changedAt {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		body(w, r)
	}
}

func TestConditionalReads(t *testing.T) {
	n := testnet.New(t)
	version, asked := `W/"a1"`, http.Header{}
	n.Serve(t, "a.example", versioned(&version, &asked, testnet.Page(words)))
	n.Serve(t, "stubborn.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotModified) }))
	n.Serve(t, "from.example", http.RedirectHandler("http://a.example/", http.StatusFound))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	first := get(t, s, NewRequest("http://a.example/"))
	if first.ETag != version || first.LastModified != changedAt || first.Unchanged {
		t.Fatalf("got %+v", first)
	}
	for name, change := range map[string]func(*Request){
		"etag":          func(r *Request) { r.ETag = first.ETag },
		"last_modified": func(r *Request) { r.LastModified = first.LastModified },
		"both":          func(r *Request) { r.ETag, r.LastModified = first.ETag, first.LastModified },
	} {
		req := NewRequest("http://a.example/")
		req.Expect.Contains = []string{"croissant"} // nobody can say
		change(&req)
		r := get(t, s, req)
		if !r.OK || !r.Unchanged || r.Status != 304 || r.Markdown != nil || r.Metadata != nil || r.ContentHash != "" || r.ContentType != "" ||
			r.ETag != version || r.LastModified != changedAt || outcomes(r) != "http:ok" {
			t.Errorf("%s: got %+v, %v", name, r, r.Error)
		}
	}

	// A result that is not the whole page has no mark, or the caller would never get the rest.
	for name, change := range map[string]func(*Request){
		"cut":        func(r *Request) { r.MaxBytes = 200 },
		"incomplete": func(r *Request) { r.Expect.Contains = []string{"croissant"} },
	} {
		req := NewRequest("http://a.example/")
		change(&req)
		if r := get(t, s, req); r.Markdown == nil || r.ETag != "" || r.LastModified != "" {
			t.Errorf("%s: got %+v", name, r)
		}
	}

	// The site has a new version, and says 200. The text is the same, and only the hash can show that.
	version = `"a2"`
	req := NewRequest("http://a.example/")
	req.ETag = first.ETag
	if r := get(t, s, req); !r.OK || r.Unchanged || r.Markdown == nil || r.ETag != version {
		t.Errorf("got %+v", r)
	}
	req.IfHash = first.ContentHash
	if r := get(t, s, req); !r.Unchanged || r.Status != 200 || r.ETag != version || r.ContentHash != first.ContentHash {
		t.Errorf("got %+v", r)
	}

	// What belongs to one site is not for another.
	req = NewRequest("http://from.example/")
	req.ETag, req.LastModified = version, changedAt
	if r := get(t, s, req); !r.OK || r.Unchanged || asked.Get("If-None-Match") != "" || asked.Get("If-Modified-Since") != "" {
		t.Errorf("got %+v, and the other site got %v", r, asked)
	}
	// Nobody asked, or nobody could have.
	for _, etag := range []string{"", `"x"`} {
		req = NewRequest("http://stubborn.example/")
		req.RespectRobots, req.ETag = false, etag
		if r := get(t, s, req); r.OK != (etag != "") || r.Unchanged != r.OK || !r.OK && code(r) != fault.HTTPError {
			t.Errorf("with %q: got %+v, %v", etag, r, r.Error)
		}
	}

	for name, change := range map[string]func(*Request){
		"render":     func(r *Request) { r.Render = Always },
		"engine":     func(r *Request) { r.Engine = Chromium },
		"screenshot": func(r *Request) { r.Formats = []Format{Screenshot} },
		"two lines":  func(r *Request) { r.ETag = "a\r\nX: b" },
	} {
		req := NewRequest("http://a.example/")
		req.ETag = "x"
		if change(&req); req.Validate() == nil {
			t.Errorf("%s: nobody minds", name)
		}
	}
	crawl := NewCrawlRequest("http://a.example/")
	if crawl.LastModified = changedAt; crawl.Validate() == nil {
		t.Error("a crawl took last_modified")
	}
}

func TestConditionalReadsAndTheCache(t *testing.T) {
	n := testnet.New(t)
	version, asked := `"a1"`, http.Header{}
	n.Serve(t, "a.example", versioned(&version, &asked, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Cache-Control", "private")
		if r.URL.Path == "/secret" {
			w.Header().Add("Cache-Control", "max-age=0, No-Store")
		}
		testnet.Page(words)(w, r)
	}))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	req := NewRequest("http://a.example/")
	req.MaxAgeMS, req.ETag = 60_000, version
	if r := get(t, s, req); r.Cached || !r.Unchanged {
		t.Fatalf("got %+v", r)
	}
	plain := req
	plain.ETag = ""
	if r := get(t, s, plain); r.Cached || r.Markdown == nil {
		t.Errorf("an empty answer was kept: %+v", r)
	}
	if r := get(t, s, req); !r.Cached || !r.Unchanged || r.Markdown != nil {
		t.Errorf("the copy is the version that the caller has: %+v", r)
	}
	req.ETag = `"a0"`
	if r := get(t, s, req); !r.Cached || r.Unchanged || r.Markdown == nil {
		t.Errorf("the copy is another version: %+v", r)
	}
	secret := NewRequest("http://a.example/secret")
	secret.MaxAgeMS = 60_000
	get(t, s, secret)
	if r := get(t, s, secret); r.Cached {
		t.Error("a page with no-store was kept")
	}
}

// TestBrowserReadsHaveNoETag is about pages whose scripts bring the content: the page with the script can stay
// the same while that changes.
func TestBrowserReadsHaveNoETag(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	version, asked := `"a1"`, http.Header{}
	n.Serve(t, "a.example", versioned(&version, &asked, testnet.Page("%s", `<div id="root"></div><script>document.getElementById("root").innerHTML = "`+strings.ReplaceAll(strings.ReplaceAll(words, "\n", " "), `"`, `'`)+`"</script>`)))
	r := get(t, newScraper(t, n, c), NewRequest("http://a.example/"))
	if !r.OK || r.Engine != Chromium || r.ETag != "" || r.LastModified != "" || r.ContentHash == "" {
		t.Errorf("got %+v, %v", r, r.Error)
	}
}

func TestReservedConditions(t *testing.T) {
	for header, option := range map[string]string{"if-NONE-match": "etag", "If-Modified-Since": "last_modified"} {
		r := NewCrawlRequest("https://a.example/")
		r.Headers = map[string]string{header: "v1"}
		batch := BatchRequest{URLs: []string{r.URL}, Options: r.Options}
		for _, err := range []error{r.Request.Validate(), r.Validate(), batch.Validate()} {
			if err == nil || !strings.Contains(err.Error(), option) {
				t.Errorf("%s: %v", header, err)
			}
		}
	}
}
