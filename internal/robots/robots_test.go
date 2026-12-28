package robots

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
)

func mustParse(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return u
}

func TestToken(t *testing.T) {
	for agent, want := range map[string]string{
		"Mozilla/5.0 (compatible; ScrapingEverything/1.0; +https://x.example)": "ScrapingEverything",
		"MyBot/2.1": "MyBot", "MyBot (contact@x.example)": "MyBot",
	} {
		if got := Token(agent); got != want {
			t.Errorf("%q: got %q", agent, got)
		}
	}
}

func TestStatus(t *testing.T) {
	const deny = "User-agent: *\nDisallow: /"
	for name, tc := range map[string]struct {
		status  int
		body    string
		err     error
		code    fault.Code
		allowed bool
	}{
		"rules":        {status: 200, body: deny},
		"empty":        {status: 200, allowed: true},
		"html":         {status: 200, body: "<html>Not a robots file</html>", allowed: true},
		"missing":      {status: 404, allowed: true},
		"forbidden":    {status: 403, body: deny, allowed: true},
		"unauthorized": {status: 401, allowed: true},
		"busy":         {status: 429, code: fault.RobotsUnavailable},
		"broken":       {status: 503, code: fault.RobotsUnavailable},
		"unreachable":  {err: errors.New("reset"), code: fault.RobotsUnavailable},
		"private":      {err: fault.New(fault.AddressNotAllowed, "no"), code: fault.AddressNotAllowed},
		"no such name": {err: fault.New(fault.DNSFailed, "no"), code: fault.DNSFailed},
	} {
		rules, err := New("Bot/1", 2).Rules(t.Context(), "me", mustParse("https://a.example/x"), false, func(context.Context, *url.URL) (int, []byte, error) {
			return tc.status, []byte(tc.body), tc.err
		})
		if tc.code != "" {
			if err == nil || fault.From(err, fault.Internal).Code != tc.code {
				t.Errorf("%s: got %v, want %s", name, err, tc.code)
			}
			continue
		}
		if err != nil || rules.Allowed(mustParse("https://a.example/x")) != tc.allowed {
			t.Errorf("%s: err %v, allowed %v", name, err, !tc.allowed)
		}
	}
}

func TestRulesForUs(t *testing.T) {
	const body = "User-agent: *\nDisallow: /\n\nUser-agent: ScrapingEverything\nDisallow: /private\nAllow: /private/open\nDisallow: /*?sort=\nCrawl-delay: 3\n\nSitemap: https://a.example/map.xml\nSitemap: /other.xml"
	calls := 0
	c := New("Mozilla/5.0 (compatible; ScrapingEverything/1.0)", 2)
	fetch := func(_ context.Context, u *url.URL) (int, []byte, error) {
		calls++
		if u.String() != "https://a.example/robots.txt" {
			t.Errorf("asked for %s", u)
		}
		return 200, []byte(body), nil
	}
	for path, want := range map[string]bool{"": true, "/shop": true, "/private/x": false, "/private/open/1": true, "/shop?sort=price": false} {
		rules, err := c.Rules(t.Context(), "me", mustParse("https://a.example"+path), false, fetch)
		if err != nil {
			t.Fatal(err)
		}
		if got := rules.Allowed(mustParse("https://a.example" + path)); got != want {
			t.Errorf("%q: got %v", path, got)
		}
		if rules.CrawlDelay != 3*time.Second || len(rules.Sitemaps) != 2 || rules.Sitemaps[1] != "https://a.example/other.xml" {
			t.Errorf("got %+v", rules)
		}
	}
	if calls != 1 {
		t.Errorf("robots.txt was read %d times", calls)
	}
}

// TestMemory keeps the rules of many sites that each send as much as they can.
func TestMemory(t *testing.T) {
	c := New("foo/1", 2)
	files := [][]byte{
		[]byte("User-agent: *\n" + strings.Repeat("Disallow:*1f*a*b*c\n", 26_000)),
		[]byte("User-agent: *\n" + strings.Repeat("Allow:/\n", 60_000)),
		[]byte("User-agent: *\nDisallow: /\n" + strings.Repeat("Sitemap:x\n", 49_000)),
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range 300 {
		rules, err := c.Rules(t.Context(), "me", mustParse(fmt.Sprintf("https://%s%d.example/", strings.Repeat("a", 50), i)), false, func(context.Context, *url.URL) (int, []byte, error) {
			return 200, files[i%3], nil
		})
		if err != nil || rules.Allowed(mustParse("https://a.example/1f-a-b-c")) != (i%3 == 1) {
			t.Fatal("the rules are gone")
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if kept := int64(after.HeapAlloc-before.HeapAlloc) >> 20; kept > 80 {
		t.Errorf("%d MB are kept", kept)
	}
	runtime.KeepAlive(c)
}

func TestMatchingIsQuick(t *testing.T) {
	path := "/" + strings.Repeat("q", 8000)
	for _, line := range []string{"Disallow:*qz\n", "Disallow:*q*q*q*z\n", "Disallow:" + strings.Repeat("*q", 200_000) + "z\n"} {
		rules := New("foo/1", 2).parse(mustParse("https://a.example/"), []byte("User-agent:*\n"+strings.Repeat(line, MaxBytes/len(line))))
		start := time.Now()
		if !rules.Allowed(mustParse("https://a.example" + path)) {
			t.Error("the page was refused")
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%.20q took %v", line, took)
		}
	}
}
