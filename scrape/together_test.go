package scrape

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/browser"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// These tests are about content_hash, etag and the copies in memory when a page came only in part, or is
// probably not the one that was asked for.

// TestNoHashForAPageInDoubt has pages that come with content and an error.
func TestNoHashForAPageInDoubt(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"a1"`)
		w.Header().Set("Last-Modified", changedAt)
		switch r.URL.Path {
		case "/gone":
			testnet.Page("<title>Page not found</title><h1>Page not found</h1><p>Try the menu.</p>")(w, r)
		case "/account":
			testnet.Page("<title>Log in</title><h1>Log in</h1><form><input name=user><input type=password></form>")(w, r)
		default:
			testnet.Page(words)(w, r)
		}
	}))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	for path, want := range map[string]fault.Code{"/gone": fault.NotFoundPage, "/account": fault.LoginRequired, "/lacks": fault.Incomplete} {
		req := NewRequest("http://a.example" + path)
		req.MaxAgeMS = 60_000
		if want == fault.Incomplete {
			req.Expect.Contains = []string{"croissant"}
		}
		for range 2 {
			r := get(t, s, req)
			if code(r) != want || r.Markdown == nil || r.ContentHash != "" || r.ETag != "" || r.LastModified != "" || r.Unchanged || r.Cached {
				t.Errorf("%s: got %+v, %v", path, r, r.Error)
			}
		}
	}
}

// TestNoHashForHalfADownload has a server that stops in the middle, which it may not do next time.
func TestNoHashForHalfADownload(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			return
		}
		if r.URL.Path == "/text" {
			w.Header().Set("Content-Type", "text/plain")
		} else {
			w.Header().Set("Content-Type", "text/html")
		}
		if r.URL.Path != "/long" {
			w.Header().Set("Content-Length", "100000")
		}
		io.WriteString(w, words)
	}))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	for _, path := range []string{"/", "/text"} {
		req := NewRequest("http://a.example" + path)
		req.MaxAgeMS = 60_000
		for range 2 {
			if r := get(t, s, req); !r.OK || !r.Truncated || r.Markdown == nil || r.ContentHash != "" || r.Cached {
				t.Errorf("%s: got %+v, %v", path, r, r.Error)
			}
		}
	}
	// Our own limit cuts at the same place each time.
	req := NewRequest("http://a.example/long")
	req.MaxBytes = 200
	req.IfHash = get(t, s, req).ContentHash
	if r := get(t, s, req); !r.Unchanged || !r.Truncated {
		t.Errorf("a page that we cut: %+v", r)
	}
}

// TestUnchangedStillWarns is about parts that nobody has read, so nobody knows whether they are the same.
func TestUnchangedStillWarns(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(pdfSite))
	s := newScraper(t, n, Config{})
	req := NewRequest("http://a.example/part.pdf")
	req.IfHash = get(t, s, req).ContentHash
	if r := get(t, s, req); !r.Unchanged || warned(r) != "pages_without_text" {
		t.Errorf("got %+v", r)
	}
}

// TestHalfLoadedPages has a page whose second part comes from an API that sometimes takes too long.
func TestHalfLoadedPages(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	var hangs atomic.Bool
	var late atomic.Value
	late.Store("The offer of the day")
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			testnet.Page("%s", words+`<div id="late"></div><script>fetch("/api").then(r => r.text()).then(x => document.getElementById("late").textContent = x)</script>`)(w, r)
			return
		}
		if hangs.Load() {
			<-r.Context().Done()
			return
		}
		io.WriteString(w, late.Load().(string))
	}))
	c.CacheBytes = 1 << 20
	s := newScraper(t, n, c)
	req := NewRequest("http://a.example/")
	req.Render = Always
	whole := get(t, s, req)
	late.Store("")
	short := get(t, s, req)
	if !strings.Contains(*whole.Markdown, "offer") || whole.ContentHash == "" || short.ContentHash == "" || short.ContentHash == whole.ContentHash {
		t.Fatalf("got %+v and %+v", whole, short)
	}
	late.Store("The offer of the day")
	hangs.Store(true)
	// It looks like the page without an offer. Nobody knows whether it is.
	req.IfHash = short.ContentHash
	if r := get(t, s, req); !r.OK || r.Unchanged || r.ContentHash != "" || r.Markdown == nil || warned(r) != "page_unfinished" {
		t.Errorf("got %+v, %v", r, r.Error)
	}
	req.MaxAgeMS = 60_000
	req.IfHash = ""
	if r := get(t, s, req); !r.Cached || r.ContentHash != short.ContentHash || warned(r) != "" {
		t.Errorf("the half page took the place of the whole one: %+v", r)
	}
}

// TestNoHashInPlaceOfAHalfPage has a page that takes its text away in a browser and brings it back later. The plain
// read has more then and is kept, but on a better day the one from the browser is.
func TestNoHashInPlaceOfAHalfPage(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			<-r.Context().Done()
		case "/frame":
			testnet.Page("<p>frame</p>")(w, r)
		default:
			testnet.Page("%s", `<div id="all">`+words+words+words+`</div><p>Loading</p><iframe src="/frame" width=300 height=100></iframe>
				<script>const all = document.getElementById("all"); all.remove(); fetch("/api").then(() => document.body.append(all))</script>`)(w, r)
		}
	}))
	r := get(t, newScraper(t, n, c), NewRequest("http://a.example/"))
	if !r.OK || r.Engine != HTTP || r.ContentHash != "" || len(r.Attempts) != 2 {
		t.Errorf("got %+v, %v, %s", r, r.Error, outcomes(r))
	}
}

// TestFramesAndTheHash has frames of other sites that are missing for a while, and for good.
func TestFramesAndTheHash(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	frame := func(host string) string {
		return `<style>.off{display:none}</style>` + words + `<p class="off">hidden</p><iframe src="http://` + host + `/" width=300 height=200></iframe>`
	}
	for _, name := range []string{"forbids", "silent", "endless", "fine"} {
		n.Serve(t, name+".example", testnet.Page("%s", frame(name+".test")))
		n.Serve(t, name+".test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/robots.txt" && name == "forbids":
				io.WriteString(w, "User-agent: *\nDisallow: /")
			case r.URL.Path == "/robots.txt" && name == "silent":
				<-r.Context().Done()
			case r.URL.Path == "/robots.txt":
			case name == "endless":
				testnet.Page(`<p>widget</p><script>addEventListener("load", () => setTimeout(() => { for (;;) {} }, 100))</script>`)(w, r)
			default:
				testnet.Page("<p>widget</p>")(w, r)
			}
		}))
	}
	n.Serve(t, "nowhere.example", testnet.Page("%s", frame("nowhere.test")))
	s := newScraper(t, n, c)
	for name, whole := range map[string]bool{"forbids": true, "silent": false, "endless": false, "fine": true, "nowhere": true} {
		req := NewRequest("http://" + name + ".example/")
		req.Render = Always
		r := get(t, s, req)
		if !r.OK || (r.ContentHash != "") != whole {
			t.Errorf("%s: hash %q, warnings %v, truncated %v, %v", name, r.ContentHash, r.Warnings, r.Truncated, r.Error)
		}
		if whole {
			// The marks for hidden text have other names in each read.
			req.IfHash = r.ContentHash
			if r := get(t, s, req); !r.Unchanged || strings.Contains(warned(r), "frames_left_out") != (name == "forbids" || name == "nowhere") {
				t.Errorf("%s: got %+v", name, r)
			}
		}
	}
}

// TestNoHashWhenTheBrowserFailed has a page that shows more in a browser, and none that starts.
func TestNoHashWhenTheBrowserFailed(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", versionedAlways(testnet.Page("%s", `<p>We bake bread every morning from six, and sell it until it is gone.</p><script src="/a.js"></script>`)))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	s.chromium = browser.Chromium("/nowhere", false)
	req := NewRequest("http://a.example/")
	req.MaxAgeMS = 60_000
	for range 2 {
		if r := get(t, s, req); !r.OK || r.Engine != HTTP || r.ContentHash != "" || r.Cached || r.ETag != "" {
			t.Errorf("got %+v, %v, %s", r, r.Error, outcomes(r))
		}
	}
	// Who wants no browser gets the same page each time.
	req.Render = Never
	if r := get(t, s, req); !r.OK || r.ContentHash == "" {
		t.Errorf("got %+v, %v", r, r.Error)
	}
}

func versionedAlways(body http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"a1"`)
		body(w, r)
	}
}

// TestNotModifiedAfterADetour has a site that sends the reader away and back. The other site chose the address
// then, so the etag is not sent, and a 304 says nothing.
func TestNotModifiedAfterADetour(t *testing.T) {
	n := testnet.New(t)
	var asked atomic.Value
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "http://other.example/", http.StatusFound)
		case "/end":
			asked.Store(r.Header.Get("If-None-Match") + r.Header.Get("If-Modified-Since"))
			w.WriteHeader(http.StatusNotModified)
		default:
			http.NotFound(w, r)
		}
	}))
	n.Serve(t, "other.example", http.RedirectHandler("http://a.example/end", http.StatusFound))
	req := NewRequest("http://a.example/start")
	req.RespectRobots, req.ETag, req.LastModified = false, `"a1"`, changedAt
	r := get(t, newScraper(t, n, Config{}), req)
	if r.Unchanged || code(r) != fault.HTTPError || asked.Load() != "" {
		t.Errorf("asked with %q, got %+v, %v", asked.Load(), r, r.Error)
	}
}

// TestNotModifiedAtTheOtherName reads a site whose name only exists with "www.".
func TestNotModifiedAtTheOtherName(t *testing.T) {
	n := testnet.New(t)
	version, asked := `"a1"`, http.Header{}
	n.Serve(t, "www.only-www.com", versioned(&version, &asked, testnet.Page(words)))
	s := newScraper(t, n, Config{})
	for _, robots := range []bool{true, false} {
		req := NewRequest("http://only-www.com/")
		req.RespectRobots = robots
		first := get(t, s, req)
		req.ETag, req.LastModified = first.ETag, first.LastModified
		if r := get(t, s, req); first.ETag == "" || !r.Unchanged || r.Status != 304 || r.FinalURL != "http://www.only-www.com/" {
			t.Errorf("robots %v: got %+v, %v", robots, r, r.Error)
		}
		// A header of the caller's own is for the name that it gave, whatever else is in the request.
		req.Headers = map[string]string{"Authorization": "Bearer x"}
		asked = nil
		if r := get(t, s, req); code(r) != fault.DNSFailed || asked != nil {
			t.Errorf("robots %v: got %+v, and the site got %v", robots, r, asked)
		}
	}
}

// TestTheModelIsNotAskedInVain has pages that are unchanged, or probably not the right ones.
func TestTheModelIsNotAskedInVain(t *testing.T) {
	n := testnet.New(t)
	version, asked := `"a1"`, http.Header{}
	n.Serve(t, "a.example", versioned(&version, &asked, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gone":
			testnet.Page("<title>Page not found</title><h1>Page not found</h1><p>Try the menu.</p>")(w, r)
		case "/account":
			testnet.Page("<title>Log in</title><h1>Log in</h1><form><input name=user><input type=password></form>")(w, r)
		case "/list.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.Write(priceList)
		default:
			testnet.Page(words)(w, r)
		}
	}))
	questions := 0
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		questions++
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"c","model":"m","choices":[{"message":{"role":"assistant","content":"{}"},"finish_reason":"stop"}]}`)
	}))
	defer model.Close()
	s := newScraper(t, n, Config{LLMBaseURL: model.URL, LLMModel: "m"})
	ask := func(path string, change func(*ExtractRequest)) *ExtractResult {
		t.Helper()
		req := NewExtractRequest("http://a.example"+path, map[string]any{"type": "object"})
		req.Provider = "openai_compatible"
		if change != nil {
			change(&req)
		}
		out, err := s.Extract(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for path, want := range map[string]fault.Code{"/gone": fault.NotFoundPage, "/account": fault.LoginRequired, "/lacks": fault.Incomplete} {
		out := ask(path, func(r *ExtractRequest) {
			if want == fault.Incomplete {
				r.Expect.Contains = []string{"croissant"}
			}
		})
		if out.OK || out.Error.Code != want || out.Page.Markdown == nil || out.Data != nil || questions != 0 {
			t.Errorf("%s: got %+v after %d questions", path, out, questions)
		}
	}
	for _, path := range []string{"/", "/list.pdf"} {
		questions = 0
		first := ask(path, nil)
		if !first.OK || questions != 1 || first.Page.ContentHash == "" || first.Page.ETag == "" {
			t.Fatalf("%s: got %+v", path, first)
		}
		for name, change := range map[string]func(*ExtractRequest){
			"if_hash": func(r *ExtractRequest) { r.IfHash = first.Page.ContentHash },
			"etag":    func(r *ExtractRequest) { r.ETag = first.Page.ETag },
		} {
			if out := ask(path, change); !out.OK || !out.Page.Unchanged || out.Data != nil || questions != 1 {
				t.Errorf("%s, %s: got %+v after %d questions", path, name, out, questions)
			}
		}
	}
}

// TestManyPDFsAndLargePages reads more at once than there is memory for, with ordinary pages beside them.
func TestManyPDFsAndLargePages(t *testing.T) {
	if withRaceDetector {
		t.Skip("it makes this twenty times slower. The container runs it without")
	}
	n := testnet.New(t)
	for i := range 8 {
		n.Serve(t, fmt.Sprintf("s%d.example", i), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/list.pdf":
				w.Header().Set("Content-Type", "application/pdf")
				w.Write(priceList)
			case "/links":
				testnet.Page("%s", strings.Repeat(`<a href="/x">x</a> `, 200_000))(w, r)
			default:
				testnet.Page(words)(w, r)
			}
		}))
	}
	s := newScraper(t, n, Config{})
	done := make(chan *Result)
	for i := range 24 {
		go func() {
			req := NewRequest(fmt.Sprintf("http://s%d.example/%s", i%8, []string{"list.pdf", "links", ""}[i%3]))
			req.RespectRobots, req.TimeoutMS = false, 120_000
			r, _ := s.Scrape(t.Context(), req)
			done <- r
		}()
	}
	for range 24 {
		if r := <-done; !r.OK {
			t.Errorf("%s: %v", r.URL, r.Error)
		}
	}
}
