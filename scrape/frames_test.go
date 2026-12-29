package scrape

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/browser"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// TestFramesOfOthersObeyTheirSites has a page with many frames of two other sites. One forbids everything, and
// the other wants some time between two reads.
func TestFramesOfOthersObeyTheirSites(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	var mu sync.Mutex
	asked := map[string][]time.Time{}
	serve := func(host, rules string) {
		n.Serve(t, host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/robots.txt" {
				fmt.Fprint(w, rules)
				return
			}
			mu.Lock()
			asked[host] = append(asked[host], time.Now())
			mu.Unlock()
			testnet.Page("<p>frame of %s</p>", host)(w, r)
		}))
	}
	serve("victim.test", "User-agent: *\nDisallow: /")
	serve("friend.test", "")
	serve("own.site.example", "User-agent: *\nDisallow: /") // a part of the page's own site
	frames := func(host string, n int) (all string) {
		for i := range n {
			all += fmt.Sprintf("<iframe src='http://%s/private?%d' width=300 height=100></iframe>", host, i)
		}
		return all
	}
	n.Serve(t, "site.example", testnet.Page("%s%s%s%s<iframe src='http://victim.test/' width=1 height=1></iframe>", words,
		frames("victim.test", 20), frames("friend.test", 10), frames("own.site.example", 1)))
	engines := []Engine{Chromium}
	if c.BloodPath = os.Getenv("SCRAPE_BLOOD_PATH"); c.BloodPath != "" {
		engines = append(engines, Blood)
	}
	for _, engine := range engines {
		clear(asked)
		s := newScraper(t, n, c)
		s.pacer.Gap = 100 * time.Millisecond
		req := NewRequest("http://site.example/")
		req.Engine = engine
		r := get(t, s, req)
		if !r.OK {
			t.Fatal(r.Error)
		}
		if got := len(asked["victim.test"]); got != 0 {
			t.Errorf("%s: the site that forbids it was asked %d times", engine, got)
		}
		if strings.Contains(*r.Markdown, "victim") || strings.Count(*r.Markdown, "friend.test") != 5 || strings.Count(*r.Markdown, "own.site.example") != 1 {
			t.Errorf("%s: got %s", engine, *r.Markdown)
		}
		times := asked["friend.test"]
		if len(times) != 5 || times[4].Sub(times[0]) < 350*time.Millisecond {
			t.Errorf("%s: the other site was asked at %v", engine, times)
		}
		if last := r.Warnings[len(r.Warnings)-1]; last.Code != "frames_left_out" || last.Count != 25 {
			t.Errorf("%s: got %+v", engine, r.Warnings)
		}
	}
}

// TestSaysWhyNothingCame has a page that never lets go of the browser.
func TestSaysWhyNothingCame(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	n.Serve(t, "busy.example", testnet.Page(`<title>App</title><div id="root"></div><script>for (;;) {}</script>`))
	s := newScraper(t, n, c)
	r := get(t, s, NewRequest("http://busy.example/"))
	if code(r) != fault.BrowserFailed || outcomes(r) != "http:needs_browser chromium:browser_failed" {
		t.Errorf("got %v, %s", r.Error, outcomes(r))
	}
}

// TestAnEmptyPageDoesNotHideAnError has a first browser that brings nothing, and a second that fails.
func TestAnEmptyPageDoesNotHideAnError(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	n.Serve(t, "empty.example", testnet.Page(`<title>App</title><div id="root"></div><script src="/a.js"></script>`))
	c.BloodPath = c.ChromiumPath // another Chromium will do
	s := newScraper(t, n, c)
	s.blood = browser.Chromium(c.ChromiumPath, c.ChromiumNoSandbox)
	s.chromium = browser.Chromium("/nowhere", false)
	if r := get(t, s, NewRequest("http://empty.example/")); code(r) != fault.BrowserUnavailable {
		t.Errorf("got %v, %s", r.Error, outcomes(r))
	}
}

// TestAFrameThatMovesOn goes through another site page by page, in one frame.
func TestAFrameThatMovesOn(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	var asked atomic.Int32
	n.Serve(t, "victim.test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			return
		}
		testnet.Page("<script>location = '/%d'</script>", asked.Add(1))(w, r)
	}))
	n.Serve(t, "site.example", testnet.Page("%s<iframe src='http://victim.test/' width=300 height=100></iframe>", words))
	req := NewRequest("http://site.example/")
	req.Engine = Chromium
	r := get(t, newScraper(t, n, c), req)
	if got := asked.Load(); !r.OK || got < 5 || got > 15 {
		t.Errorf("the other site was asked %d times, %v", got, r.Error)
	}
}
