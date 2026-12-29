package scrape

import (
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

const plans = `<title>Plans</title><nav>%s</nav><main><h1>Plans</h1><p>Every plan has bread every morning, and you can stop at the end of any month.</p>
	<div class="card">Small <b>%s</b></div><div class="card">Large <b>%s</b></div></main>%s`

// hashOf reads a page with this HTML.
func hashOf(t *testing.T, html string, change func(*Request)) string {
	t.Helper()
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page("%s", html))
	req := NewRequest("http://a.example/")
	if change != nil {
		change(&req)
	}
	r := get(t, newScraper(t, n, Config{}), req)
	if !r.OK || r.Unchanged {
		t.Fatalf("got %+v, %v", r, r.Error)
	}
	return r.ContentHash
}

func TestContentHash(t *testing.T) {
	page := func(menu, small, large, end string) string { return fmt.Sprintf(plans, menu, small, large, end) }
	before := hashOf(t, page("Menu", "$12", "$30", ""), nil)
	if len(before) != 32 {
		t.Fatalf("got %q", before)
	}
	for name, tc := range map[string]struct {
		html string
		same bool
	}{
		"the same":            {page("Menu", "$12", "$30", ""), true},
		"spaces and markup":   {strings.ReplaceAll(page("Menu", "\n $12 ", "<!-- 7 -->$30", ""), `class="card"`, `class="x91" data-id="88"`), true},
		"menu":                {page("Other menu", "$12", "$30", ""), true},
		"script and token":    {page("Menu", "$12", "$30", `<script nonce="r4nd">var t = 1</script><form><input type="hidden" name="csrf" value="9f3"></form>`), true},
		"the same digits":     {page("Menu", "$21", "$30", ""), false},
		"prices swapped":      {page("Menu", "$30", "$12", ""), false},
		"cents":               {page("Menu", "$12.01", "$30", ""), false},
		"currency":            {page("Menu", "€12", "$30", ""), false},
		"moved decimal point": {page("Menu", "$1.2", "$30", ""), false},
		"one more space":      {page("Menu", "$1 2", "$30", ""), false},
	} {
		if got := hashOf(t, tc.html, nil); (got == before) != tc.same {
			t.Errorf("%s: got %s after %s", name, got, before)
		}
	}
	html := page("Menu", "$12", "$30", "")
	for name, change := range map[string]func(*Request){
		"formats":      func(r *Request) { r.Formats = []Format{Text} },
		"main_content": func(r *Request) { r.MainContent = false },
		"frames":       func(r *Request) { r.Frames = false },
		"selectors":    func(r *Request) { r.Selectors = map[string]string{"price": "b"} },
	} {
		if hashOf(t, html, change) == before {
			t.Errorf("another choice of %s has the same hash", name)
		}
	}
	for name, change := range map[string]func(*Request){
		"time":             func(r *Request) { r.TimeoutMS = 20_000 },
		"order of formats": func(r *Request) { r.Formats = []Format{MetadataFormat, Markdown} },
	} {
		if hashOf(t, html, change) != before {
			t.Errorf("another %s has another hash", name)
		}
	}
	// With selectors alone, nothing else on the page counts.
	only := func(r *Request) { r.Formats, r.Selectors = nil, map[string]string{"price": "b"} }
	if a, b := hashOf(t, html, only), hashOf(t, strings.Replace(html, "Every plan", "Each plan", 1), only); a != b {
		t.Error("a text beside the selector counts")
	}
	if a, b := hashOf(t, html, only), hashOf(t, page("Menu", "$21", "$30", ""), only); a == b {
		t.Error("a text in the selector does not count")
	}
}

func TestIfHash(t *testing.T) {
	n := testnet.New(t)
	price := "$12"
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data.json":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"price": %q}`, price)
		case "/list.pdf":
			w.Write(testnet.PDF("", testnet.PDFText(50, 700, 10, "Rye "+price)))
		case "/picture":
			testnet.Page(`<img src="/a.png">`)(w, r)
		default:
			testnet.Page(plans, "", price, "$30", "")(w, r)
		}
	}))
	s := newScraper(t, n, Config{CacheBytes: 1 << 20})
	for _, path := range []string{"/", "/data.json", "/list.pdf"} {
		price = "$12"
		req := NewRequest("http://a.example" + path)
		req.Selectors = map[string]string{"price": "b"}
		req.IfHash = get(t, s, req).ContentHash
		r := get(t, s, req)
		if !r.OK || !r.Unchanged || r.ContentHash != req.IfHash || r.Markdown != nil || r.Metadata != nil || r.Selectors != nil || r.Status != 200 {
			t.Errorf("%s: got %+v, %v", path, r, r.Error)
		}
		req.MaxAgeMS = 60_000
		if r := get(t, s, req); !r.Cached || !r.Unchanged || r.Markdown != nil {
			t.Errorf("%s: the copy: %+v", path, r)
		}
		other := req
		other.IfHash = "x"
		if r := get(t, s, other); !r.Cached || r.Unchanged || r.Markdown == nil {
			t.Errorf("%s: the copy for another caller: %+v", path, r)
		}
		req.MaxAgeMS = 0
		price = "$21"
		if r := get(t, s, req); !r.OK || r.Unchanged || r.ContentHash == req.IfHash || r.Markdown == nil {
			t.Errorf("%s: after a new price: %+v", path, r)
		}
		req.Expect.Contains = []string{"croissant"}
		req.IfHash = get(t, s, req).ContentHash
		if r := get(t, s, req); code(r) != fault.Incomplete || r.Unchanged || r.Markdown == nil {
			t.Errorf("%s: incomplete: %+v", path, r)
		}
	}
	if r := get(t, s, NewRequest("http://a.example/picture")); !r.OK || r.ContentHash != "" || r.Unchanged {
		t.Errorf("a page without text: %+v", r)
	}
	crawl := NewCrawlRequest("http://a.example/")
	crawl.IfHash = "x"
	if err := crawl.Validate(); err == nil {
		t.Error("a crawl took if_hash")
	}
}

func TestExtractOfAnUnchangedPageCostsNothing(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(words))
	asked := 0
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"c","model":"m","choices":[{"message":{"role":"assistant","content":"{}"},"finish_reason":"stop"}]}`)
	}))
	defer model.Close()
	s := newScraper(t, n, Config{LLMBaseURL: model.URL, LLMModel: "m"})
	req := NewExtractRequest("http://a.example/", map[string]any{"type": "object"})
	req.Provider = "openai_compatible"
	first, err := s.Extract(t.Context(), req)
	if err != nil || !first.OK || asked != 1 {
		t.Fatalf("got %+v, %v", first, err)
	}
	req.IfHash = first.Page.ContentHash
	r, err := s.Extract(t.Context(), req)
	if err != nil || !r.OK || !r.Page.Unchanged || r.Data != nil || r.Valid || asked != 1 {
		t.Errorf("got %+v, %v, asked %d times", r, err, asked)
	}
}

// noise changes what differs on every load of a real page, and nobody sees.
func noise(html string) string {
	id := func() string { return fmt.Sprintf("%08x", rand.Uint32()) }
	html = strings.Replace(html, "</head>", `<meta name="csrf-token" content="`+id()+`"><script nonce="`+id()+`">window.id="`+id()+`"</script></head>`, 1)
	html = strings.ReplaceAll(html, "<p", `<p data-render="`+id()+`"`)
	return html + "<!-- " + id() + ` --><img src="https://count.example/p.gif?r=` + id() + `" width="1" height="1" alt="">`
}

// TestHashIsStable reads the recorded pages several times, with new noise each time.
func TestHashIsStable(t *testing.T) {
	files, _ := filepath.Glob("../internal/page/testdata/*.html")
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := os.ReadFile("../internal/page/testdata" + r.URL.Path)
		testnet.Page("%s", noise(string(raw)))(w, r)
	}))
	s := newScraper(t, n, Config{})
	for _, file := range files {
		req := NewRequest("http://a.example/" + filepath.Base(file))
		req.Render = Never
		first := get(t, s, req)
		if !first.OK {
			t.Logf("%s: %v", file, first.Error) // a shell
			continue
		}
		for range 4 {
			if r := get(t, s, req); r.ContentHash != first.ContentHash {
				t.Errorf("%s: %s, then %s", file, first.ContentHash, r.ContentHash)
			}
		}
	}
}
