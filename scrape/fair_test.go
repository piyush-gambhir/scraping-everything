package scrape

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// hang never answers.
func hang(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }

// hangOn answers everything but one path.
func hangOn(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path == "/robots.txt") == (path == "/robots.txt") {
			hang(w, r)
			return
		}
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		testnet.Page(words)(w, r)
	}
}

// TestOneBatchLeavesRoomForOthers sends a batch that gets stuck everywhere, and then one read of
// somebody else.
func TestOneBatchLeavesRoomForOthers(t *testing.T) {
	for name, tc := range map[string]struct {
		stuck   http.HandlerFunc
		same    bool // the batch wants the other caller's site too, after all the others
		browser bool
	}{
		"robots.txt":                       {stuck: hangOn("/robots.txt")},
		"robots.txt, and the same site":    {stuck: hangOn("/robots.txt"), same: true},
		"pages":                            {stuck: hangOn("/")},
		"pages, and the same site":         {stuck: hangOn("/"), same: true},
		"pages in a browser":               {stuck: hangOn("/"), browser: true},
		"pages in a browser, and the site": {stuck: hangOn("/"), browser: true, same: true},
	} {
		t.Run(name, func(t *testing.T) {
			c := Config{}
			if tc.browser {
				c = withBrowsers(t)
			}
			c.Concurrency = 4
			n := testnet.New(t)
			req := BatchRequest{Options: DefaultOptions()}
			for i := range 30 {
				host := fmt.Sprintf("s%d.example", i)
				n.Serve(t, host, tc.stuck)
				req.URLs = append(req.URLs, "http://"+host+"/")
			}
			n.Serve(t, "other.example", testnet.Page(words))
			s := newScraper(t, n, c)
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error)
			if tc.browser {
				req.Engine = Chromium
			}
			if tc.same {
				req.URLs = append(req.URLs, "http://other.example/1", "http://other.example/2", "http://other.example/3")
			}
			go func() { done <- s.Batch(ctx, req, func(BatchResult) error { return nil }) }()
			time.Sleep(300 * time.Millisecond)
			ask := NewRequest("http://other.example/")
			ask.Engine, ask.TimeoutMS = req.Engine, 3000
			if tc.browser {
				ask.TimeoutMS = 8000
			}
			if r := get(t, s, ask); !r.OK {
				t.Errorf("another caller got %v", r.Error)
			}
			cancel()
			<-done
		})
	}
}

// inUse is the memory of this process after a collection.
func inUse() int64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

// TestWaitingReadsHoldNoRules sends a batch to sites with as many rules as fit, whose pages hang.
func TestWaitingReadsHoldNoRules(t *testing.T) {
	n := testnet.New(t)
	rules := "User-agent: *\n" + strings.Repeat("Allow:a\n", 60_000)
	var asked atomic.Int32
	req := BatchRequest{Options: DefaultOptions()}
	for i := range 80 {
		host := fmt.Sprintf("s%d.example", i)
		n.Serve(t, host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/robots.txt" {
				hang(w, r)
				return
			}
			fmt.Fprint(w, rules)
			asked.Add(1)
		}))
		req.URLs = append(req.URLs, "http://"+host+"/")
	}
	s := newScraper(t, n, Config{})
	before := inUse()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- s.Batch(ctx, req, func(BatchResult) error { return nil }) }()
	for asked.Load() < 80 {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if held := (inUse() - before) >> 20; held > 80 {
		t.Errorf("%d MB are held", held)
	}
	cancel()
	<-done
}

// TestPausesStayWithTheirCause looks at who has to wait when a site asks one reader to.
func TestPausesStayWithTheirCause(t *testing.T) {
	n := testnet.New(t)
	up := n.HTTPProxy(t, "me", "s3cret")
	busy := func(w http.ResponseWriter) {
		w.Header().Set("Retry-After", "86400")
		w.WriteHeader(http.StatusTooManyRequests)
	}
	var viaProxy atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/robots.txt":
			http.NotFound(w, r)
		case r.Header.Get("Authorization") != "", r.URL.Path == "/busy", r.URL.Path == "/exit" && viaProxy.Add(1) > 0:
			busy(w)
		default:
			testnet.Page(words)(w, r)
		}
	})
	for _, host := range []string{"login", "busy", "proxy", "batch"} {
		n.Serve(t, host+".example", h)
	}
	s := newScraper(t, n, Config{ProxyURL: "http://me:s3cret@" + up.Addr})
	ask := func(url string, proxy Mode, headers map[string]string) *Result {
		req := NewRequest(url)
		req.Proxy, req.Headers = proxy, headers
		return get(t, s, req)
	}
	const day = 24 * 60 * 60 * 1000
	login := map[string]string{"Authorization": "Bearer used-up"}

	if r := ask("http://login.example/", Never, login); code(r) != fault.RateLimited || r.Error.RetryAfterMS != day {
		t.Errorf("the caller with the login got %+v", r.Error)
	}
	if r := ask("http://login.example/", Never, nil); !r.OK {
		t.Errorf("without the login: %+v", r.Error)
	}

	if r := ask("http://busy.example/busy", Never, nil); code(r) != fault.RateLimited || r.Error.RetryAfterMS != day {
		t.Errorf("the first caller got %+v", r.Error)
	}
	if r := ask("http://busy.example/", Never, nil); code(r) != fault.RateLimited || r.Error.RetryAfterMS > 5*60*1000 {
		t.Errorf("the second caller got %+v", r.Error)
	}
	if r := ask("http://busy.example/", Always, nil); !r.OK {
		t.Errorf("through the proxy: %+v", r.Error)
	}

	if r := ask("http://proxy.example/exit", Always, nil); code(r) != fault.RateLimited {
		t.Errorf("got %+v", r.Error)
	}
	if r := ask("http://proxy.example/", Always, nil); code(r) != fault.RateLimited {
		t.Errorf("a second read through the proxy: %+v", r.Error)
	}
	if r := ask("http://proxy.example/", Never, nil); !r.OK {
		t.Errorf("without the proxy: %+v", r.Error)
	}

	// The rest of a batch has the same login, so it stops.
	batch := BatchRequest{Options: DefaultOptions()}
	batch.Proxy, batch.Headers = Never, login
	for i := range 10 {
		batch.URLs = append(batch.URLs, fmt.Sprintf("http://batch.example/%d", i))
	}
	asked := 0
	s.Batch(t.Context(), batch, func(r BatchResult) error { asked += len(r.Attempts); return nil })
	if asked > 2 {
		t.Errorf("a batch asked %d times", asked)
	}
	if r := ask("http://batch.example/", Never, nil); !r.OK {
		t.Errorf("after the batch: %+v", r.Error)
	}
}

// TestOtherSitesSetTheirOwnPace maps a site that names a sitemap on another one, and wants a day
// between two reads.
func TestOtherSitesSetTheirOwnPace(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "evil.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nCrawl-delay: 86400\nSitemap: http://victim.example/s.xml\nSitemap: http://www.evil.example/s.xml\nSitemap: http://EVIL.example/s.xml")
			return
		}
		testnet.Page(words)(w, r)
	}))
	n.Serve(t, "www.evil.example", testnet.Page(words))
	n.Serve(t, "victim.example", testnet.Page(words))
	s := newScraper(t, n, Config{})
	if _, err := s.Map(t.Context(), NewMapRequest("http://evil.example/")); err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]fault.Code{"victim.example": "", "www.evil.example": "", "evil.example": fault.RateLimited} {
		if r := get(t, s, NewRequest("http://"+host+"/")); code(r) != want {
			t.Errorf("%s: got %v", host, r.Error)
		}
	}
}
