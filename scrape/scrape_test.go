package scrape

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
	"github.com/piyush-gambhir/scraping-everything/internal/worker"
)

const words = `<h1>Bakery</h1><p>We bake bread every morning from six, and sell it until it is gone. Our rye keeps for a week, and the
	white loaf is best on the day. Order by phone before noon and we keep a loaf for you until we close at five in the afternoon.</p>`

const shell = `<title>App</title><div id="root"></div><script src="/app.js"></script>`

// TestMain lets the test binary be a page worker.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		worker.Serve(os.Stdin, os.Stdout, func() {})
		return
	}
	os.Exit(m.Run())
}

var testWorker = []string{os.Args[0], "worker"}

// newScraper reads from the pretend internet.
func newScraper(t *testing.T, n *testnet.Net, c Config) *Scraper {
	t.Helper()
	if c.Worker == nil {
		c.Worker = testWorker
	}
	s, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.guard = n.Guard
	s.direct = egress.Route{Guard: n.Guard}.Transport()
	s.pacer.Gap = 0
	return s
}

// withBrowsers fills in the browsers of this machine, or skips.
func withBrowsers(t *testing.T) Config {
	c := Config{ChromiumPath: os.Getenv("SCRAPE_CHROMIUM_PATH"), ChromiumNoSandbox: os.Getenv("SCRAPE_CHROMIUM_NO_SANDBOX") == "true"}
	if c.ChromiumPath == "" {
		c.ChromiumPath = FindChromium()
	}
	if c.ChromiumPath == "" {
		if os.Getenv("SCRAPE_TEST_BROWSERS") == "all" {
			t.Fatal("Chromium is missing")
		}
		t.Skip("Chromium is not installed here")
	}
	return c
}

func get(t *testing.T, s *Scraper, req Request) *Result {
	t.Helper()
	r, err := s.Scrape(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func code(r *Result) fault.Code {
	if r.Error == nil {
		return ""
	}
	return r.Error.Code
}

func outcomes(r *Result) string {
	var out []string
	for _, a := range r.Attempts {
		via := ""
		if a.Proxied {
			via = "+proxy"
		}
		out = append(out, fmt.Sprintf("%s%s:%s", a.Engine, via, a.Outcome))
	}
	return strings.Join(out, " ")
}

func TestScrapeFormats(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "shop.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/page?x=1", http.StatusMovedPermanently)
		case "/page":
			w.Header().Set("X-Robots-Tag", "noindex")
			testnet.Page(`<title>Shop</title><nav><a href="/menu">Menu</a></nav><main>`+words+`<b class="price">4.20</b></main>`)(w, r)
		case "/data.json":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"a":1}`)
		case "/file.pdf":
			w.Header().Set("Content-Type", "application/pdf")
		case "/unnamed":
			w.Header()["Content-Type"] = nil
			io.WriteString(w, "%PDF-1.7\n\x00\x01\x02\x03 1 0 obj")
		case "/unnamed.html":
			w.Header()["Content-Type"] = nil
			io.WriteString(w, "<!doctype html>"+words)
		case "/nowhere":
			w.Header().Set("Location", "http://[::bad/")
			w.WriteHeader(http.StatusFound)
		case "/empty":
			testnet.Page(``)(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	s := newScraper(t, n, Config{})

	req := NewRequest("http://shop.example/start")
	req.Formats = slices.DeleteFunc(slices.Clone(Formats), func(f Format) bool { return f == Screenshot })
	req.Selectors = map[string]string{"price": ".price", "none": ".x"}
	r := get(t, s, req)
	if !r.OK || r.FinalURL != "http://shop.example/page?x=1" || r.Status != 200 || r.Engine != HTTP || r.ContentType != "text/html" {
		t.Fatalf("got %+v", r)
	}
	if !strings.HasPrefix(*r.Markdown, "# Bakery\n\n") || strings.Contains(*r.Text, "Menu") || !strings.Contains(*r.RawHTML, "<nav>") {
		t.Errorf("got %q", *r.Markdown)
	}
	if len(r.Links) != 1 || r.Images == nil || r.Forms == nil || r.Tables == nil || r.StructuredData == nil || !r.Metadata.NoIndex {
		t.Errorf("got %+v", r)
	}
	if r.Selectors["price"][0] != "4.20" || r.Selectors["none"] == nil {
		t.Errorf("got %v", r.Selectors)
	}
	if outcomes(r) != "http:ok" || r.Usage.Bytes == 0 || r.Attempts[0].Bytes != r.Usage.Bytes {
		t.Errorf("got %+v %+v", r.Attempts, r.Usage)
	}

	if r := get(t, s, NewRequest("http://shop.example/data.json")); *r.Markdown != `{"a":1}` || r.ContentType != "application/json" {
		t.Errorf("got %+v", r)
	}
	if r := get(t, s, NewRequest("http://shop.example/unnamed.html")); !r.OK || r.ContentType != "text/html" {
		t.Errorf("got %+v", r)
	}
	for path, want := range map[string]fault.Code{"/file.pdf": fault.UnsupportedContent, "/empty": fault.EmptyPage, "/gone": fault.HTTPError, "/unnamed": fault.UnsupportedContent, "/nowhere": fault.HTTPError} {
		if r := get(t, s, NewRequest("http://shop.example"+path)); r.OK || code(r) != want || r.Markdown != nil {
			t.Errorf("%s: got %+v", path, r)
		}
	}
}

// warned lists the codes of the warnings.
func warned(r *Result) string {
	var codes []string
	for _, w := range r.Warnings {
		codes = append(codes, w.Code)
	}
	return strings.Join(codes, " ")
}

func TestWarnings(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(testnet.Page("%s", `<h1>Shops</h1>`+strings.Repeat(`<h2><a href="/leeds">Leeds</a></h2><p>Mill Street</p>`, 50))))
	s := newScraper(t, n, Config{})
	r := get(t, s, NewRequest("http://a.example/"))
	if got := warned(r); got != "main_content_fallback" {
		t.Errorf("got %q", got)
	}
	r = get(t, s, NewRequest("http://nowhere.example/"))
	if r.OK || r.Warnings == nil {
		t.Errorf("a failed read has no list of warnings: %+v", r)
	}
}

// askModel sends an extraction to a pretend model and returns what the model got.
func askModel(t *testing.T, n *testnet.Net, c Config, url string) string {
	t.Helper()
	var asked string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		asked = string(raw)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"c","model":"m","choices":[{"message":{"role":"assistant","content":"{}"},"finish_reason":"stop"}]}`)
	}))
	defer model.Close()
	c.LLMBaseURL, c.LLMModel = model.URL, "m"
	req := NewExtractRequest(url, map[string]any{"type": "object"})
	req.Provider = "openai_compatible"
	if r, err := newScraper(t, n, c).Extract(t.Context(), req); err != nil || !r.OK {
		t.Fatalf("%+v, %v", r, err)
	}
	return asked
}

const footer = `<footer>Call 0113 496 0123<p style="display:none">no-1</p><p class="off">no-2</p></footer>`

func TestExtractReadsTheWholeVisiblePage(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(`<nav><a href="/x">Menu</a></nav><main>`+words+`</main>`+footer))
	n.Serve(t, "t.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, "Open daily\U000E0068\U000E0069.")
	}))
	if got := askModel(t, n, Config{}, "http://a.example/"); !strings.Contains(got, "0113 496 0123") || strings.Contains(got, "no-1") {
		t.Errorf("the model got %s", got)
	}
	if got := askModel(t, n, Config{}, "http://t.example/"); !strings.Contains(got, "Open daily.") {
		t.Errorf("the model got %s", got)
	}
}

func TestExtractLeavesOutWhatAStylesheetHides(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(`<style>.off{display:none}</style><div id="root"></div>
		<script>document.getElementById("root").innerHTML = %q</script>`, words+footer))
	if got := askModel(t, n, c, "http://a.example/"); !strings.Contains(got, "0113 496 0123") || strings.Contains(got, "no-") {
		t.Errorf("the model got %s", got)
	}
	req := NewRequest("http://a.example/")
	req.Formats = []Format{RawHTML}
	r := get(t, newScraper(t, n, c), req)
	if !r.OK || !strings.Contains(*r.RawHTML, `<p class="off">no-2`) {
		t.Errorf("the raw page has changed: %+v", r)
	}
}

func TestBadAddresses(t *testing.T) {
	n := testnet.New(t)
	n.Name("intranet.example", "10.0.0.8")
	s := newScraper(t, n, Config{})
	for raw, want := range map[string]fault.Code{
		"example": fault.InvalidURL, "ftp://a.example/": fault.InvalidURL, "http://u:p@a.example/": fault.InvalidURL, "http://%zz/": fault.InvalidURL,
		"http://127.0.0.1/": fault.AddressNotAllowed, "http://intranet.example/": fault.AddressNotAllowed,
		"http://nowhere.example/": fault.DNSFailed,
	} {
		if r := get(t, s, NewRequest(raw)); code(r) != want {
			t.Errorf("%s: got %v", raw, r.Error)
		}
	}
}

func TestRequestErrors(t *testing.T) {
	s := newScraper(t, testnet.New(t), Config{})
	for name, change := range map[string]func(*Request){
		"no url":            func(r *Request) { r.URL = "" },
		"format":            func(r *Request) { r.Formats = []Format{"pdf"} },
		"no formats":        func(r *Request) { r.Formats = nil },
		"selector":          func(r *Request) { r.Selectors = map[string]string{"a": "["} },
		"header":            func(r *Request) { r.Headers = map[string]string{"A": "b\r\nC: d"} },
		"timeout":           func(r *Request) { r.TimeoutMS = 10 },
		"bytes":             func(r *Request) { r.MaxBytes = 1 << 40 },
		"country":           func(r *Request) { r.Country = "Germany" },
		"country, no proxy": func(r *Request) { r.Country, r.Proxy = "de", Never },
		"screenshot, never": func(r *Request) { r.Formats, r.Render = []Format{Screenshot}, Never },
		"http and always":   func(r *Request) { r.Engine, r.Render = HTTP, Always },
	} {
		req := NewRequest("http://a.example/")
		change(&req)
		_, err := s.Scrape(t.Context(), req)
		if _, ok := errors.AsType[*RequestError](err); !ok {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestRobots(t *testing.T) {
	n := testnet.New(t)
	status := http.StatusOK
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.WriteHeader(status)
			io.WriteString(w, "User-agent: ScrapingEverything\nDisallow: /private")
		case "/hop":
			http.Redirect(w, r, "/private/x", http.StatusFound)
		default:
			testnet.Page(words)(w, r)
		}
	}))
	s := newScraper(t, n, Config{})
	for path, want := range map[string]fault.Code{"/": "", "/private/x": fault.RobotsDisallowed, "/hop": fault.RobotsDisallowed} {
		if r := get(t, s, NewRequest("http://a.example"+path)); code(r) != want {
			t.Errorf("%s: got %v", path, r.Error)
		}
	}
	req := NewRequest("http://a.example/private/x")
	req.RespectRobots = false
	if r := get(t, s, req); !r.OK {
		t.Errorf("got %v", r.Error)
	}

	status = http.StatusServiceUnavailable
	r := get(t, newScraper(t, n, Config{}), NewRequest("http://a.example/"))
	if code(r) != fault.RobotsUnavailable || !r.Error.Retryable {
		t.Errorf("got %v", r.Error)
	}
}

// proxySite lets in only visitors who come through the proxy.
func proxySite(t *testing.T, n *testnet.Net, name string, refuse http.HandlerFunc) *testnet.Upstream {
	direct := map[string]bool{}
	var mu sync.Mutex
	up := n.HTTPProxy(t, "me", "s3cret")
	n.Serve(t, name, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		viaProxy := len(up.Hosts()) > 0
		direct[r.URL.Path] = true
		mu.Unlock()
		if r.URL.Path == "/robots.txt" && !viaProxy {
			http.NotFound(w, r)
			return
		}
		if !viaProxy {
			refuse(w, r)
			return
		}
		testnet.Page(words)(w, r)
	}))
	return up
}

// TestPageWorkEndsAtTheDeadline reads a page that takes several seconds to parse and convert.
func TestPageWorkEndsAtTheDeadline(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page("%s", `<form>`+strings.Repeat("<select><option>a</select>", 190_000)))
	s := newScraper(t, n, Config{Concurrency: 1})
	req := NewRequest("http://a.example/")
	req.Formats, req.TimeoutMS = []Format{Forms, Markdown, Text, HTML, Tables, MetadataFormat}, 1000
	start := time.Now()
	if r := get(t, s, req); code(r) != fault.Timeout || time.Since(start) > 2*time.Second {
		t.Errorf("got %v after %v", r.Error, time.Since(start))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	start = time.Now()
	req.TimeoutMS = 60_000
	s.Crawl(ctx, CrawlRequest{Request: req, Limit: 1}, func(CrawlResult) error { return nil })
	if took := time.Since(start); took > time.Second || s.Active() != 0 {
		t.Errorf("a cancelled crawl took %v, and %d reads are active", took, s.Active())
	}
}

func TestWithoutAWorker(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(words))
	s := newScraper(t, n, Config{Worker: []string{}})
	if r := get(t, s, NewRequest("http://a.example/")); !r.OK || !strings.HasPrefix(*r.Markdown, "# Bakery") {
		t.Errorf("got %+v", r)
	}
	if _, err := New(Config{Worker: []string{"/no/such/program"}}); err == nil {
		t.Error("a missing worker was accepted")
	}
}

func TestProxyLadder(t *testing.T) {
	status := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(code)
			io.WriteString(w, body)
		}
	}
	for name, tc := range map[string]struct {
		refuse http.HandlerFunc
		change func(*Request)
		want   string
	}{
		"403":       {status(403, "Forbidden"), nil, "http:blocked http+proxy:ok"},
		"429":       {status(429, ""), nil, "http:rate_limited http+proxy:ok"},
		"429, wait": {func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Retry-After", "60"); w.WriteHeader(429) }, nil, "http:rate_limited http+proxy:ok"},
		"dropped":   {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, nil, "http:connect_failed http+proxy:ok"},
		"never":     {status(403, ""), func(r *Request) { r.Proxy = Never }, "http:blocked"},
		"always":    {status(403, ""), func(r *Request) { r.Proxy = Always }, "http+proxy:ok"},
		"country":   {status(403, ""), func(r *Request) { r.Country = "DE" }, "http+proxy:ok"},
		"404":       {status(404, ""), nil, "http:http_error"},
		"401":       {status(401, ""), nil, "http:login_required"},
		"captcha":   {status(403, `<title>Just a moment...</title><script src="/cdn-cgi/challenge-platform/h/b/orchestrate"></script>`), nil, "http:captcha"},
		"soft deny": {status(200, `<title>Access Denied</title><p>You don't have permission to access this.`), nil, "http:blocked"},
	} {
		t.Run(name, func(t *testing.T) {
			n := testnet.New(t)
			up := proxySite(t, n, "a.example", tc.refuse)
			s := newScraper(t, n, Config{ProxyURL: "http://me:s3cret@" + up.Addr + "/?{country}{session}", ProxyCountry: "us"})
			req := NewRequest("http://a.example/")
			if tc.change != nil {
				tc.change(&req)
			}
			r := get(t, s, req)
			if got := outcomes(r); got != tc.want {
				t.Errorf("got %q, want %q (%v)", got, tc.want, r.Error)
			}
			if used := strings.Contains(tc.want, "proxy"); used != (r.Usage.ProxyBytes > 0) || used != (s.ProxyBytes() > 0) {
				t.Errorf("proxy bytes %d, in all %d", r.Usage.ProxyBytes, s.ProxyBytes())
			}
		})
	}
}

func TestRobotsRefusedByAddressGoesThroughTheProxy(t *testing.T) {
	n := testnet.New(t)
	up := n.HTTPProxy(t, "me", "s3cret")
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(up.Hosts()) == 0 {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if r.URL.Path == "/robots.txt" {
			io.WriteString(w, "User-agent: *\nDisallow: /private")
			return
		}
		testnet.Page(words)(w, r)
	}))
	s := newScraper(t, n, Config{ProxyURL: "http://me:s3cret@" + up.Addr})
	if r := get(t, s, NewRequest("http://a.example/")); !r.OK || outcomes(r) != "http+proxy:ok" {
		t.Errorf("got %v, %s", r.Error, outcomes(r))
	}
	if r := get(t, s, NewRequest("http://a.example/private")); code(r) != fault.RobotsDisallowed {
		t.Errorf("got %v", r.Error)
	}
}

func TestProxyIsUnavailable(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(words))
	up := n.HTTPProxy(t, "me", "s3cret")
	always := NewRequest("http://a.example/")
	always.Proxy = Always

	if r := get(t, newScraper(t, n, Config{}), always); code(r) != fault.ProxyUnavailable {
		t.Errorf("without a proxy: %v", r.Error)
	}
	s := newScraper(t, n, Config{ProxyURL: "http://me:s3cret@" + up.Addr, ProxyMaxBytes: 10})
	if r := get(t, s, always); !r.OK {
		t.Errorf("first read: %v", r.Error)
	}
	if r := get(t, s, always); code(r) != fault.ProxyUnavailable {
		t.Errorf("after the limit: %v", r.Error)
	}
	country := NewRequest("http://a.example/")
	country.Country = "de"
	if r := get(t, s, country); code(r) != fault.ProxyUnavailable {
		t.Errorf("a proxy without {country}: %v", r.Error)
	}
	s = newScraper(t, n, Config{ProxyURL: "http://me:wrong-pw@" + up.Addr})
	if r := get(t, s, always); code(r) != fault.ProxyFailed || strings.Contains(r.Error.Error(), "wrong-pw") {
		t.Errorf("wrong password: %v", r.Error)
	}
	if _, err := New(Config{ProxyURL: "nonsense://me:s3cret@x"}); err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("got %v", err)
	}
}

func TestShellWithoutABrowser(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "app.example", testnet.Page(shell))
	n.Serve(t, "small.example", testnet.Page(`<script src="/stats.js"></script><h1>Hello there</h1><p>This is a small page of a small shop, with little to say.</p>`))
	s := newScraper(t, n, Config{})
	if r := get(t, s, NewRequest("http://app.example/")); code(r) != fault.BrowserUnavailable || outcomes(r) != "http:needs_browser" {
		t.Errorf("got %v, %s", r.Error, outcomes(r))
	}
	// It looks like a shell, but what is there is worth keeping.
	if r := get(t, s, NewRequest("http://small.example/")); !r.OK {
		t.Errorf("got %v", r.Error)
	}
	never := NewRequest("http://app.example/")
	never.Render = Never
	if r := get(t, s, never); code(r) != fault.EmptyPage {
		t.Errorf("got %v", r.Error)
	}
}

func TestBrowserLadder(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	n.Serve(t, "app.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app.js" {
			fmt.Fprintf(w, "document.getElementById('root').innerHTML = %q", words)
			return
		}
		testnet.Page(shell)(w, r)
	}))
	n.Serve(t, "plain.example", testnet.Page(words))
	n.Serve(t, "sad.example", testnet.Page(`<script>/* nothing */</script><p>Nothing here will ever change, whatever opens it now.</p>`))
	n.Serve(t, "less.example", testnet.Page("%s", words+`<script>document.body.textContent = "Something went wrong here, please try it again a little later. ".repeat(2)</script>`))
	n.Serve(t, "move.example", testnet.Page(`<meta http-equiv="refresh" content="0;url=http://plain.example/">`))

	n.Serve(t, "says.example", testnet.Page(`<title>Redirecting...</title><meta http-equiv="refresh" content="0;url=http://plain.example/"><p>If you are not redirected automatically, <a href="http://plain.example/">click here</a>.</p>`))

	// A browser that always fails stands in for Blood Browser, which must not run on a developer's machine.
	c.BloodPath = "/usr/bin/false"
	s := newScraper(t, n, c)
	for host, want := range map[string]string{
		"app":   "http:needs_browser blood:browser_unavailable chromium:ok",
		"plain": "http:ok",
		"sad":   "http:needs_browser blood:browser_unavailable chromium:ok",
		"less":  "http:needs_browser blood:browser_unavailable chromium:ok",
		"move":  "http:needs_browser blood:browser_unavailable chromium:ok",
		"says":  "http:needs_browser blood:browser_unavailable chromium:ok",
	} {
		r := get(t, s, NewRequest("http://"+host+".example/"))
		if !r.OK || outcomes(r) != want {
			t.Errorf("%s: got %s (%v)", host, outcomes(r), r.Error)
			continue
		}
		wantEngine, wantText := Chromium, "Bakery"
		switch host {
		case "plain":
			wantEngine = HTTP
		case "sad":
			wantText = "Nothing here"
		case "less":
			wantEngine = HTTP
		}
		if r.Engine != wantEngine || !strings.Contains(*r.Markdown, wantText) {
			t.Errorf("%s: %s read %q", host, r.Engine, *r.Markdown)
		}
	}

	shot := NewRequest("http://plain.example/")
	shot.Formats, shot.Engine = []Format{Screenshot}, Chromium
	if r := get(t, s, shot); !r.OK || !strings.HasPrefix(*r.Screenshot, "iVBOR") || outcomes(r) != "chromium:ok" {
		t.Errorf("got %v", r.Error)
	}
}

// TestPageThatKeepsMoving opens a page that leaves for a new site every few milliseconds, and gets
// every robots.txt answered at the same moment.
// priced is a page with plenty to read whose price comes from a script.
const priced = words + words + words + `<p>Price: <span class="price"></span></p>
	<script>setTimeout(() => { document.querySelector(".price").textContent = "€12.50" }, 300)</script>`

// TestSaysThatABrowserMayBringMore reads pages with empty places without a browser.
func TestSaysThatABrowserMayBringMore(t *testing.T) {
	n := testnet.New(t)
	long := `<main>` + strings.Repeat(words, 4) + `</main>` + strings.Repeat(`<script>1</script>`, 3)
	pages := map[string]struct {
		source string
		count  int
	}{
		"results": {long + `<div id="results"></div>`, 1},
		"boxes":   {long + `<div>` + strings.Repeat("<div></div>", 12) + `</div>`, 1},
		// A framework's root that is empty says little beside plenty of text.
		"grey":  {long + words + words + strings.Repeat(`<div class="skeleton"></div>`, 5) + `<div id="root"></div>`, 1},
		"shell": {strings.Repeat(`<a href="/x">Bread and cakes</a> `, 20) + `<script>1</script>`, 0},
		"whole": {long, -1},
	}
	for name, page := range pages {
		n.Serve(t, name+".example", testnet.Page("%s", page.source))
	}
	s := newScraper(t, n, Config{})
	for name, page := range pages {
		for _, render := range []Mode{Never, Auto} {
			req := NewRequest("http://" + name + ".example/")
			req.Render = render
			r := get(t, s, req)
			at := slices.IndexFunc(r.Warnings, func(w Warning) bool { return w.Code == "may_need_browser" })
			if !r.OK || r.ContentHash == "" && render == Never || (at >= 0) != (page.count >= 0) || at >= 0 && r.Warnings[at].Count != page.count {
				t.Errorf("%s, %s: %+v, %+v", name, render, r.Warnings, r.Error)
			}
		}
	}
}

// TestEmptyPlacesTakeNothingAway has whole pages with an empty place. Whatever happens in a browser, they are as good as without one.
func TestEmptyPlacesTakeNothingAway(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	long := `<header>Shop</header><main>` + strings.Repeat(words, 6) + `</main>` + strings.Repeat(`<script>1</script>`, 3)
	for host, source := range map[string]string{
		"root":  long + `<div id="root"></div>`,
		"nav":   long + `<nav></nav>`,
		"track": long + `<nav></nav><script>fetch('/api/items', {method: 'POST'}); fetch('/api/track')</script>`,
		"late":  long + `<nav id=x></nav><script>setTimeout(() => x.textContent = 'Bread and cakes for every day of the week', 700)</script>`,
	} {
		n.Serve(t, host+".example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			testnet.Page("%s", source)(w, r)
		}))
	}
	hashes := map[string]string{}
	for name, s := range map[string]*Scraper{
		"no browser": newScraper(t, n, Config{}), "one that fails": newScraper(t, n, Config{ChromiumPath: "/usr/bin/false"}), "a browser": newScraper(t, n, c),
	} {
		for _, host := range []string{"root", "nav", "track", "late"} {
			req := NewRequest("http://" + host + ".example/")
			req.FillGaps = true
			r := get(t, s, req)
			filled := name == "a browser" && host == "late"
			if !r.OK || r.ContentHash == "" || r.Markdown == nil || strings.Contains(*r.Markdown+r.ContentHash, "Bread and cakes") && !filled {
				t.Errorf("%s, %s: %+v", name, host, r)
				continue
			}
			if (r.Engine == Chromium) != filled || !filled && r.ETag == "" || strings.Contains(warned(r), "may_need_browser") != (name != "a browser") || strings.Contains(warned(r), "page_unfinished") {
				t.Errorf("%s, %s: %s, etag %q, warnings %s, %s", name, host, r.Engine, r.ETag, warned(r), outcomes(r))
			}
			if before := cmp.Or(hashes[host], r.ContentHash); !filled && before != r.ContentHash {
				t.Errorf("%s, %s: another hash", name, host)
			} else if !filled {
				hashes[host] = before
			}
		}
	}
	// Nobody has to pay for that.
	if r := get(t, newScraper(t, n, c), NewRequest("http://late.example/")); outcomes(r) != "http:ok" || !strings.Contains(warned(r), "may_need_browser") || r.ContentHash != hashes["late"] {
		t.Errorf("%s, %s, %q", outcomes(r), warned(r), r.ContentHash)
	}
}

// TestCrawlStopsOpeningBrowsersInVain has two sites whose pages all have an empty place. Only in one of them does a script fill it.
func TestCrawlStopsOpeningBrowsersInVain(t *testing.T) {
	n := testnet.New(t)
	for host, script := range map[string]string{"vain": "1", "worth": "document.getElementById('results').textContent = 'Rye, white and seeded bread for ' + location.pathname + ' and more every day'"} {
		n.Serve(t, host+".example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/robots.txt" {
				http.NotFound(w, r)
				return
			}
			links := ""
			for i := range 12 {
				links += fmt.Sprintf(`<a href="/p%d">Page %d</a> `, i, i)
			}
			testnet.Page("%s", `<main>`+strings.Repeat(words, 6)+r.URL.Path+links+`</main><div id="results"></div>`+strings.Repeat(`<script>1</script>`, 3)+`<script>`+script+`</script>`)(w, r)
		}))
	}
	s := newScraper(t, n, withBrowsers(t))
	for host, want := range map[string]int{"vain": maxInVain, "worth": 12} {
		req := NewCrawlRequest("http://" + host + ".example/")
		req.Limit, req.FillGaps = 12, true
		opened := 0
		if _, err := s.Crawl(t.Context(), req, func(r CrawlResult) error {
			if strings.Contains(outcomes(&r.Result), "chromium") {
				opened++
			}
			return nil
		}); err != nil || opened != want {
			t.Errorf("%s: %d browsers, %v", host, opened, err)
		}
	}
}

func TestExpect(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page("%s", priced))
	s := newScraper(t, n, c)
	for name, tc := range map[string]struct {
		expect   Expect
		outcomes string
		missing  []string
	}{
		"nothing":              {Expect{}, "http:ok", nil},
		"there already":        {Expect{Contains: []string{"we bake  BREAD"}, Selectors: []string{"h1"}}, "http:ok", nil},
		"text of a script":     {Expect{Contains: []string{"€12.50"}}, "http:incomplete chromium:ok", nil},
		"an element filled in": {Expect{Selectors: []string{".price"}}, "http:incomplete chromium:ok", nil},
		"never there": {
			Expect{Contains: []string{"€12.50", "Free delivery"}, Selectors: []string{".vat"}},
			"http:incomplete chromium:incomplete", []string{"Free delivery", ".vat"},
		},
	} {
		req := NewRequest("http://a.example/")
		req.Expect = tc.expect
		r := get(t, s, req)
		if outcomes(r) != tc.outcomes || r.OK != (tc.missing == nil) {
			t.Errorf("%s: got %s, %v", name, outcomes(r), r.Error)
			continue
		}
		if !strings.Contains(*r.Markdown, "Bakery") {
			t.Errorf("%s: the content is gone: %+v", name, r)
		}
		if tc.missing != nil && (code(r) != fault.Incomplete || !slices.Equal(r.Error.Missing, tc.missing) || !strings.Contains(*r.Markdown, "€12.50")) {
			t.Errorf("%s: got %+v, %s", name, r.Error, *r.Markdown)
		}
	}
}

// The browser knows that the menu is hidden, and the plain read does not. That must not make the plain read
// look like the better one.
func TestBrowserIsNotJudgedByWhatItLeavesOut(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page("%s", `<style>.menu{display:none}</style><div class="menu">`+strings.Repeat("Lamps and shades. ", 100)+`</div>`+words+
		strings.Repeat(`<div class="skeleton"></div>`, 5)+`<div id="list"></div>
		<script>document.getElementById("list").textContent = "Three lamps that others looked at. ".repeat(20)</script>`))
	r := get(t, newScraper(t, n, c), NewRequest("http://a.example/"))
	if r.Engine != Chromium || !strings.Contains(*r.Markdown, "Three lamps") {
		t.Errorf("%s read %q", r.Engine, *r.Markdown)
	}
}

func TestExpectWithoutABrowser(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page("%s", priced+`<a href="/next">Next</a>`))
	n.Serve(t, "t.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "Open daily")
	}))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	req := NewRequest("http://a.example/")
	req.Expect.Contains, req.MaxAgeMS = []string{"€12.50"}, 60_000
	for range 2 { // and it is not kept
		if r := get(t, s, req); code(r) != fault.Incomplete || r.Cached || outcomes(r) != "http:incomplete" || r.Markdown == nil {
			t.Errorf("got %+v, %s", r, outcomes(r))
		}
	}
	req.URL, req.Expect = "http://t.example/", Expect{Contains: []string{"open daily"}, Selectors: []string{"h1"}}
	if r := get(t, s, req); code(r) != fault.Incomplete || !slices.Equal(r.Error.Missing, []string{"h1"}) || *r.Markdown != "Open daily" {
		t.Errorf("got %+v", r)
	}

	// The start page of a crawl need not have what is looked for.
	crawl := NewCrawlRequest("http://a.example/")
	crawl.Expect.Contains = []string{"€12.50"}
	sum, err := s.Crawl(t.Context(), crawl, func(CrawlResult) error { return nil })
	if err != nil || sum.Pages != 2 {
		t.Errorf("got %+v, %v", sum, err)
	}
	for _, bad := range []Expect{{Contains: []string{" "}}, {Selectors: []string{"div["}}, {Contains: make([]string, 101)}} {
		req.Expect = bad
		if _, err := s.Scrape(t.Context(), req); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

func TestPageThatKeepsMoving(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	release := make(chan struct{})
	var asked, waiting, most atomic.Int32
	for i := range 60 {
		n.Serve(t, fmt.Sprintf("s%d.example", i), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/robots.txt" {
				asked.Add(1)
				if now := waiting.Add(1); now > most.Load() {
					most.Store(now)
				}
				select {
				case <-release:
				case <-r.Context().Done():
				}
				waiting.Add(-1)
			}
		}))
	}
	n.Serve(t, "evil.example", testnet.Page(`<p>x</p><script>let i = 0; setInterval(() => { if (i < 60) location.href = 'http://s' + i++ + '.example/' }, 30)</script>`))
	s := newScraper(t, n, c)
	time.AfterFunc(3500*time.Millisecond, func() { close(release) })
	req := NewRequest("http://evil.example/")
	req.Engine, req.TimeoutMS = Chromium, 8000
	r := get(t, s, req)
	if r.OK || code(r) != fault.TooManyRedirects {
		t.Errorf("got %v", r.Error)
	}
	if asked.Load() < 2 || most.Load() > 3 {
		t.Errorf("%d sites were asked, %d at once", asked.Load(), most.Load())
	}
}

func TestCache(t *testing.T) {
	n := testnet.New(t)
	var hits atomic.Int32
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/robots.txt" {
			hits.Add(1)
		}
		testnet.Page(words)(w, r)
	}))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	req := NewRequest("http://a.example/")
	get(t, s, req)
	if get(t, s, req); hits.Load() != 2 {
		t.Error("a copy was used without being asked for")
	}
	req.MaxAgeMS = 60_000
	if r := get(t, s, req); !r.Cached || r.Usage.Bytes != 0 || r.Markdown == nil || hits.Load() != 2 {
		t.Errorf("got %+v after %d hits", r, hits.Load())
	}
	other := req
	other.Formats = []Format{Text}
	if r := get(t, s, other); r.Cached {
		t.Error("a copy with other formats was used")
	}
	req.Headers = map[string]string{"Authorization": "Bearer x"}
	get(t, s, req)
	if r := get(t, s, req); r.Cached {
		t.Error("a read with a login was kept")
	}
}

func TestCachedPagesCannotBeChanged(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(words+`<a href="/x">x</a>`))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	req := NewRequest("http://a.example/")
	req.Formats, req.MaxAgeMS = append(req.Formats, Links), 60_000
	for range 3 {
		r := get(t, s, req)
		if !strings.HasPrefix(*r.Markdown, "# Bakery") || r.Links[0].Text != "x" {
			t.Fatalf("an earlier caller changed the copy: %q, %v", *r.Markdown, r.Links)
		}
		*r.Markdown, r.Links[0].Text = "changed", "changed"
	}
}

func TestCacheIsBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCache(10_000)
		put := func(url string) {
			c.put(&reading{req: NewRequest(url), result: &Result{URL: url, RawHTML: new(strings.Repeat("x", 1500))}})
		}
		has := func(url string) bool {
			r := &reading{req: NewRequest(url)}
			r.req.MaxAgeMS = 1000
			return c.get(r) != nil
		}
		for i := range 10 {
			put(fmt.Sprint(i))
		}
		if c.size > c.max || !has("9") || has("0") {
			t.Errorf("size %d, %d pages", c.size, len(c.pages))
		}
		time.Sleep(2 * time.Second)
		if has("9") {
			t.Error("an old copy was used")
		}
	})
}

func TestBatch(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(words))
	n.Serve(t, "b.example", testnet.Page(words))
	s := newScraper(t, n, Config{Concurrency: 2})
	req := BatchRequest{Options: DefaultOptions(), URLs: []string{"http://a.example/1", "http://127.0.0.1/", "http://b.example/", "http://a.example/2"}}
	got := map[int]string{}
	if err := s.Batch(t.Context(), req, func(r BatchResult) error { got[r.Index] = r.URL + string(code(&r.Result)); return nil }); err != nil {
		t.Fatal(err)
	}
	for i, url := range req.URLs {
		if i == 1 {
			url += "address_not_allowed"
		}
		if got[i] != url {
			t.Errorf("%d: got %q", i, got[i])
		}
	}

	stop := errors.New("enough")
	calls := 0
	if err := s.Batch(t.Context(), req, func(BatchResult) error { calls++; return stop }); err != stop || calls != 1 {
		t.Errorf("got %v after %d calls", err, calls)
	}
}

// busiest wraps a handler and remembers how many requests were open at once.
func busiest(h http.HandlerFunc) (http.HandlerFunc, *atomic.Int32) {
	var now, most atomic.Int32
	return func(w http.ResponseWriter, r *http.Request) {
		n := now.Add(1)
		defer now.Add(-1)
		for old := most.Load(); n > old && !most.CompareAndSwap(old, n); old = most.Load() {
		}
		time.Sleep(30 * time.Millisecond)
		h(w, r)
	}, &most
}

func TestConcurrencyCoversEveryDownload(t *testing.T) {
	n := testnet.New(t)
	h, most := busiest(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		testnet.Page(words)(w, r)
	})
	req := BatchRequest{Options: DefaultOptions()}
	for i := range 60 {
		host := fmt.Sprintf("s%d.example", i)
		n.Serve(t, host, h)
		req.URLs = append(req.URLs, "http://"+host+"/")
	}
	s := newScraper(t, n, Config{Concurrency: 2})
	ok := 0
	if err := s.Batch(t.Context(), req, func(r BatchResult) error {
		if r.OK {
			ok++
		}
		return nil
	}); err != nil || ok != 60 {
		t.Errorf("%d pages, %v", ok, err)
	}
	// Two pages, and the robots.txt of two more.
	if most.Load() > 4 {
		t.Errorf("%d requests at once", most.Load())
	}

	h, most = busiest(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sitemap.xml" {
			time.Sleep(100 * time.Millisecond)
			io.WriteString(w, "<urlset></urlset>")
			return
		}
		http.NotFound(w, r)
	})
	var all sync.WaitGroup
	for i := range 20 {
		host := fmt.Sprintf("m%d.example", i)
		n.Serve(t, host, h)
		all.Go(func() { s.Map(t.Context(), NewMapRequest("http://"+host+"/")) })
	}
	all.Wait()
	// One map, two robots.txt and two home pages.
	if most.Load() > 5 {
		t.Errorf("%d requests at once for maps", most.Load())
	}
}

func site(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/":
		testnet.Page(words+`<a href="/a">a</a><a href="/b?utm_source=x">b</a><a href="/b#part">b</a><a href="/skip/1">s</a><a href="/moved">m</a>
			<a href="http://other.example/">o</a><a href="/x.pdf">pdf</a><a href="/private">p</a>`)(w, r)
	case "/a":
		testnet.Page(words+`<a href="/">home</a><a href="/deep">deep</a>`)(w, r)
	case "/moved":
		http.Redirect(w, r, "/b", http.StatusFound)
	case "/robots.txt":
		io.WriteString(w, "User-agent: *\nDisallow: /private\nSitemap: http://a.example/map.xml")
	case "/map.xml":
		io.WriteString(w, `<urlset><url><loc>http://a.example/blog/one</loc></url><url><loc>http://other.example/x</loc></url><url><loc>http://shop.a.example/y</loc></url></urlset>`)
	default:
		testnet.Page(words+`<a href="/end">end</a>`)(w, r)
	}
}

// TestSlowReaderHoldsUpNobody stops in the middle of a batch and a crawl, as a caller with a slow
// connection does.
func TestSlowReaderHoldsUpNobody(t *testing.T) {
	n := testnet.New(t)
	var pages atomic.Int32
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/robots.txt" {
			pages.Add(1)
		}
		testnet.Page(words+`<a href="/1">1</a><a href="/2">2</a><a href="/3">3</a><a href="/4">4</a>`)(w, r)
	}
	req := BatchRequest{Options: DefaultOptions()}
	for i := range 40 {
		host := fmt.Sprintf("s%d.example", i)
		n.Serve(t, host, http.HandlerFunc(h))
		req.URLs = append(req.URLs, "http://"+host+"/")
	}
	n.Serve(t, "other.example", testnet.Page(words))
	s := newScraper(t, n, Config{Concurrency: 2})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stalled := make(chan bool, 2)
	stall := func() error {
		stalled <- true
		<-ctx.Done()
		return ctx.Err()
	}
	var both sync.WaitGroup
	both.Go(func() { s.Batch(ctx, req, func(BatchResult) error { return stall() }) })
	both.Go(func() {
		s.Crawl(ctx, NewCrawlRequest("http://s0.example/"), func(CrawlResult) error { return stall() })
	})
	<-stalled
	time.Sleep(500 * time.Millisecond)
	ask := NewRequest("http://other.example/")
	ask.TimeoutMS = 2000
	if r := get(t, s, ask); !r.OK {
		t.Errorf("another caller got %v", r.Error)
	}
	for _, url := range req.URLs {
		ask.URL = url
		if r := get(t, s, ask); !r.OK {
			t.Errorf("another caller of %s got %v", url, r.Error)
		}
	}
	pages.Add(-int32(len(req.URLs)))
	// Results that nobody takes stay in memory, so there must not be many.
	if pages.Load() > 4+crawlWorkers {
		t.Errorf("%d pages were read for callers who took none", pages.Load())
	}
	cancel()
	both.Wait()
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	for value, want := range map[string]time.Duration{
		"5": 5 * time.Second, " 7 ": 7 * time.Second, "Tue, 29 Dec 2026 10:01:00 GMT": time.Minute, "Tue, 29 Dec 2026 09:00:00 GMT": 0,
		"": 0, "-5": 0, "soon": 0, "4000000000": maxRetryAfter, "99999999999999999999": 0,
	} {
		if got := retryAfter(value, now); got != want {
			t.Errorf("%q: got %v, want %v", value, got, want)
		}
	}

	n := testnet.New(t)
	var mu sync.Mutex
	var busy time.Time
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/robots.txt":
			http.NotFound(w, r)
		case r.URL.Path == "/busy":
			busy = time.Now()
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			if since := time.Since(busy); since < 900*time.Millisecond {
				t.Errorf("%s was read %v after the site asked for a second", r.URL.Path, since)
			}
			testnet.Page(words)(w, r)
		}
	}))
	n.Serve(t, "b.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "http://a.example/x", http.StatusFound)
	}))
	s := newScraper(t, n, Config{})
	r := get(t, s, NewRequest("http://a.example/busy"))
	if code(r) != fault.RateLimited || r.Error.RetryAfterMS != 1000 {
		t.Errorf("got %+v", r.Error)
	}
	if r := get(t, s, NewRequest("http://b.example/")); code(r) != fault.RateLimited || r.Error.RetryAfterMS == 0 {
		t.Errorf("a redirect into the pause gave %+v", r.Error)
	}
	batch := BatchRequest{Options: DefaultOptions(), URLs: []string{"http://a.example/1", "http://a.example/2", "http://a.example/3"}}
	if err := s.Batch(t.Context(), batch, func(r BatchResult) error {
		if !r.OK {
			t.Errorf("got %v", r.Error)
		}
		return nil
	}); err != nil {
		t.Error(err)
	}
}

// TestLongCrawlDelay reads a site that wants a minute between two reads.
func TestLongCrawlDelay(t *testing.T) {
	n := testnet.New(t)
	var pages atomic.Int32
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			io.WriteString(w, "User-agent: *\nCrawl-delay: 60")
			return
		}
		pages.Add(1)
		testnet.Page(words+`<a href="/a">a</a><a href="/b">b</a>`)(w, r)
	}))
	s := newScraper(t, n, Config{})
	var got []string
	sum, err := s.Crawl(t.Context(), NewCrawlRequest("http://a.example/"), func(r CrawlResult) error {
		got = append(got, string(code(&r.Result)))
		if !r.OK && (r.Error.RetryAfterMS < 50_000 || r.Error.RetryAfterMS > 60_000) {
			t.Errorf("got %+v", r.Error)
		}
		return nil
	})
	if err != nil || !slices.Equal(got, []string{"", "rate_limited", "rate_limited"}) || pages.Load() != 1 || sum.Failed != 2 {
		t.Errorf("got %q, %d pages, %+v, %v", got, pages.Load(), sum, err)
	}
}

func TestCrawl(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(site))
	s := newScraper(t, n, Config{})
	req := NewCrawlRequest("http://a.example")
	req.MaxDepth, req.Exclude = 2, []string{"/skip/*"}
	var got []string
	sum, err := s.Crawl(t.Context(), req, func(r CrawlResult) error {
		got = append(got, fmt.Sprintf("%d %s %s", r.Depth, strings.TrimPrefix(r.URL, "http://a.example"), code(&r.Result)))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{"0 / ", "1 /a ", "1 /b ", "1 /moved ", "1 /private robots_disallowed", "2 /deep ", "2 /end "}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if sum.Pages != 7 || sum.OK != 6 || sum.Failed != 1 || sum.LimitReached {
		t.Errorf("got %+v", sum)
	}

	req.Limit = 2
	count := 0
	sum, err = s.Crawl(t.Context(), req, func(CrawlResult) error { count++; return nil })
	if err != nil || count != 2 || sum.Pages != 2 || !sum.LimitReached {
		t.Errorf("got %d pages, %+v, %v", count, sum, err)
	}
	stop := errors.New("enough")
	if _, err = s.Crawl(t.Context(), req, func(CrawlResult) error { return stop }); err != stop {
		t.Errorf("got %v", err)
	}
}

func TestCrawlTakesNoLinksFromPagesThatAreNotThere(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			testnet.Page(words+`<a href="/gone">Gone</a> <a href="/account">Account</a> <a href="/old">Old</a>`)(w, r)
		case "/gone":
			testnet.Page(`<title>Page not found</title><a href="/from-gone">Shop</a>`)(w, r)
		case "/account":
			testnet.Page(`<title>Sign in</title><form><input type="password"></form><a href="/from-login">Help</a>`)(w, r)
		case "/old":
			http.Redirect(w, r, "/", http.StatusFound)
		default:
			testnet.Page(words)(w, r)
		}
	}))
	got := map[string]fault.Code{}
	_, err := newScraper(t, n, Config{}).Crawl(t.Context(), NewCrawlRequest("http://a.example/"), func(r CrawlResult) error {
		got[r.URL] = code(&r.Result)
		return nil
	})
	want := map[string]fault.Code{
		"http://a.example/": "", "http://a.example/gone": fault.NotFoundPage, "http://a.example/account": fault.LoginRequired, "http://a.example/old": fault.NotFoundPage,
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestCrawlSendsHeadersOnlyToTheStart(t *testing.T) {
	for _, engine := range []Engine{HTTP, Chromium} {
		t.Run(string(engine), func(t *testing.T) {
			c := Config{}
			if engine == Chromium {
				c = withBrowsers(t)
			}
			n := testnet.New(t)
			var mu sync.Mutex
			got := map[string]string{}
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" || r.URL.Path == "/favicon.ico" {
					http.NotFound(w, r)
					return
				}
				scheme := "http"
				if r.TLS != nil {
					scheme = "https"
				}
				mu.Lock()
				got[scheme+"://"+r.Host+r.URL.Path] = r.Header.Get("Authorization")
				mu.Unlock()
				testnet.Page(words+`<a href="http://a.example/two">1</a><a href="https://a.example/two">2</a>
					<a href="http://shop.a.example/">3</a><a href="https://shop.a.example/">4</a>`)(w, r)
			})
			n.Serve(t, "a.example", h)
			n.Serve(t, "shop.a.example", h)
			s := newScraper(t, n, c)
			// The pretend sites have certificates that nobody trusts.
			s.direct.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
			if s.chromium != nil {
				s.chromium.Args = append(s.chromium.Args, "--ignore-certificate-errors")
			}

			req := NewCrawlRequest("http://a.example:80")
			req.Engine, req.MaxDepth, req.IncludeSubdomains = engine, 1, true
			req.Headers = map[string]string{"Authorization": "Bearer x"}
			if _, err := s.Crawl(t.Context(), req, func(CrawlResult) error { return nil }); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{
				"http://a.example/": "Bearer x", "http://a.example/two": "Bearer x", "https://a.example/two": "",
				"http://shop.a.example/": "", "https://shop.a.example/": "",
			}
			if !maps.Equal(got, want) {
				t.Errorf("got  %v\nwant %v", got, want)
			}
		})
	}
}

func TestMap(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(site))
	s := newScraper(t, n, Config{})
	r, err := s.Map(t.Context(), NewMapRequest("http://a.example/some/page"))
	if err != nil || !r.OK {
		t.Fatalf("%+v, %v", r, err)
	}
	want := []string{"blog/one", "", "a", "b", "skip/1", "moved", "x.pdf", "private"}
	for i := range want {
		want[i] = "http://a.example/" + want[i]
	}
	if !slices.Equal(r.URLs, want) {
		t.Errorf("got %q", r.URLs)
	}

	req := NewMapRequest("http://a.example/")
	req.Search, req.IncludeSubdomains = "Example Y", true
	if r, _ := s.Map(t.Context(), req); !slices.Equal(r.URLs, []string{"http://shop.a.example/y"}) {
		t.Errorf("got %q", r.URLs)
	}
	req = NewMapRequest("http://a.example/")
	req.Limit = 2
	if r, _ := s.Map(t.Context(), req); len(r.URLs) != 2 || !r.Truncated {
		t.Errorf("got %+v", r)
	}
	n.Serve(t, "long.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		for i := range 12_000 {
			fmt.Fprintf(w, "http://long.example/%d%s\n", i, strings.Repeat("a", 3900))
		}
	}))
	req = NewMapRequest("http://long.example/")
	req.Limit = MaxMap
	if r, _ := s.Map(t.Context(), req); len(r.URLs) > 9000 || !r.Truncated {
		t.Errorf("got %d long addresses, truncated %v", len(r.URLs), r.Truncated)
	}
	if r, _ := s.Map(t.Context(), NewMapRequest("http://nowhere.example/")); r.OK || r.Error.Code != fault.DNSFailed {
		t.Errorf("got %+v", r)
	}
}

// TestSlowRobotsHoldUpNobody reads two pages of a site whose robots.txt takes its time. The second
// read has less time than the first.
func TestSlowRobotsHoldUpNobody(t *testing.T) {
	n := testnet.New(t)
	asked := make(chan bool, 5)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- true
		<-r.Context().Done()
	}))
	s := newScraper(t, n, Config{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var first sync.WaitGroup
	defer first.Wait()
	first.Go(func() { s.Scrape(ctx, NewRequest("http://a.example/1")) })
	<-asked
	req := NewRequest("http://a.example/2")
	req.TimeoutMS = 1000
	start := time.Now()
	if r := get(t, s, req); code(r) != fault.Timeout || time.Since(start) > 1500*time.Millisecond {
		t.Errorf("got %v after %v", r.Error, time.Since(start))
	}
	cancel()
}

func TestBusyEngineIsNotTheSitesFault(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(words))
	s := newScraper(t, n, Config{Concurrency: 1})
	slot, _ := s.slots.Enter(t.Context(), "someone", 1)
	req := NewRequest("http://a.example/")
	req.TimeoutMS = 1000
	if r := get(t, s, req); code(r) != fault.Timeout {
		t.Errorf("got %v", r.Error)
	}
	slot.Leave()
}

func TestTimeoutAndCancel(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "slow.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/robots.txt" {
			<-r.Context().Done()
		}
	}))
	s := newScraper(t, n, Config{})
	req := NewRequest("http://slow.example/")
	req.TimeoutMS = 1000
	start := time.Now()
	r := get(t, s, req)
	if code(r) != fault.Timeout || time.Since(start) > 3*time.Second {
		t.Errorf("got %v after %v", r.Error, time.Since(start))
	}

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	r, _ = s.Scrape(ctx, NewRequest("http://slow.example/"))
	if code(r) != fault.Cancelled {
		t.Errorf("got %v", r.Error)
	}
}

// TestNothingLeaks cancels work of every kind and then counts goroutines.
func TestNothingLeaks(t *testing.T) {
	c := withBrowsers(t)
	// The first use of some libraries starts goroutines that stay.
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(site))
	n.Serve(t, "hang.example", testnet.Page(shell+`<script>while (true) {}</script>`))
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	n.Listen("silent.example", 80, silent.Addr().String())
	before := runtime.NumGoroutine()

	c.Worker = testWorker
	s, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	s.guard, s.direct = n.Guard, egress.Route{Guard: n.Guard}.Transport()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var all sync.WaitGroup
	for _, url := range []string{"http://hang.example/", "http://silent.example/", "http://a.example/"} {
		all.Go(func() { s.Scrape(ctx, NewRequest(url)) })
		all.Go(func() { s.Crawl(ctx, NewCrawlRequest(url), func(CrawlResult) error { return nil }) })
	}
	all.Go(func() {
		s.Batch(ctx, BatchRequest{Options: DefaultOptions(), URLs: slices.Repeat([]string{"http://silent.example/"}, 100)}, func(BatchResult) error { return nil })
	})
	all.Wait()
	s.Close()

	deadline := time.Now().Add(10 * time.Second)
	for runtime.NumGoroutine() > before+20 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	// The test servers keep a few connections for a while. Nothing of ours may be among the rest.
	buf := make([]byte, 1<<20)
	stacks := string(buf[:runtime.Stack(buf, true)])
	for _, ours := range []string{"scrape.(*Scraper)", "scrape.(*reading)", "browser.(*", "egress.(*Session)", "pace.(*Pacer)", "worker.("} {
		if strings.Contains(stacks, ours) {
			t.Errorf("a goroutine in %s is left:\n%s", ours, stacks)
			break
		}
	}
	if s.Active() != 0 {
		t.Errorf("%d reads are still active", s.Active())
	}
}

// TestPagesInDoubtComeWithTheirContent is about pages that look like another one than was asked for. That
// can be wrong, so the caller gets to see them.
func TestPagesInDoubtComeWithTheirContent(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gone":
			testnet.Page(`<title>Page not found</title><script src=/a.js></script><p>We could not find it.</p>`)(w, r)
		case "/account":
			testnet.Page(`<title>Sign in</title><p>Members only.</p><form><input type="password"></form>`)(w, r)
		case "/empty":
			testnet.Page(`<title>Sign in</title><form><input type="password"></form>`)(w, r)
		case "/old":
			http.Redirect(w, r, "/", http.StatusFound)
		case "/locked":
			w.WriteHeader(http.StatusUnauthorized)
			testnet.Page(words)(w, r)
		default:
			testnet.Page(words)(w, r)
		}
	}))
	s := newScraper(t, n, Config{})
	for path, want := range map[string]struct {
		code fault.Code
		text string
	}{
		"/gone": {fault.NotFoundPage, "We could not find it."}, "/account": {fault.LoginRequired, "Members only."},
		"/empty": {fault.LoginRequired, ""}, "/old": {fault.NotFoundPage, "# Bakery"},
	} {
		req := NewRequest("http://a.example" + path)
		req.Expect.Contains = []string{"something else"}
		r := get(t, s, req)
		if code(r) != want.code || r.Markdown == nil || !strings.HasPrefix(*r.Markdown, want.text) || outcomes(r) != "http:"+string(want.code) {
			t.Errorf("%s: got %v, %v, %s", path, r.Error, r.Markdown, outcomes(r))
		}
	}
	if r := get(t, s, NewRequest("http://a.example/locked")); code(r) != fault.LoginRequired || r.Markdown != nil {
		t.Errorf("a refusal: got %v", r.Error)
	}
}

// TestProxyLimitAfterAWait has reads that all begin before the first has used up the limit.
func TestProxyLimitAfterAWait(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(words))
	up := n.HTTPProxy(t, "me", "s3cret")
	s := newScraper(t, n, Config{ProxyURL: "http://me:s3cret@" + up.Addr, ProxyMaxBytes: 10})
	req := NewRequest("http://a.example/")
	req.Proxy, req.RespectRobots = Always, false
	batch := BatchRequest{Options: req.Options}
	for i := range 8 {
		batch.URLs = append(batch.URLs, fmt.Sprintf("http://a.example/%d", i))
	}
	outcomes := map[fault.Code]int{}
	if err := s.Batch(t.Context(), batch, func(r BatchResult) error { outcomes[code(&r.Result)]++; return nil }); err != nil {
		t.Fatal(err)
	}
	// Two reads of a site run at once.
	if read := outcomes[""]; read < 1 || read > 3 || outcomes[fault.ProxyUnavailable] != 8-read {
		t.Errorf("got %v", outcomes)
	}
}

func TestNoIndexInHeaders(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header()["X-Robots-Tag"] = r.URL.Query()["tag"]
		if r.URL.Path == "/text" {
			w.Header().Set("Content-Type", "text/plain")
		}
		testnet.Page(words)(w, r)
	}))
	s := newScraper(t, n, Config{UserAgent: "ShopBot/2.0"})
	for query, want := range map[string]bool{
		"/?tag=none": true, "/?tag=nofollow&tag=noindex": true, "/?tag=shopbot:+noindex": true, "/text?tag=none": true,
		"/?tag=googlebot:+noindex": false, "/": false,
	} {
		if r := get(t, s, NewRequest("http://a.example"+query)); !r.OK || r.Metadata.NoIndex != want {
			t.Errorf("%s: got %+v, %v", query, r.Metadata, r.Error)
		}
	}
}
