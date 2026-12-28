package browser

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// textOf is the page as a caller gets it, on one line.
func textOf(t *testing.T, resp *Response) (text string, links []string) {
	t.Helper()
	p, err := page.ParseRendered(resp.HTML, resp.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range p.Links() {
		links = append(links, l.URL)
	}
	return strings.Join(strings.Fields(p.Content(false).Text()), " "), links
}

func TestShadowRootsAndFrames(t *testing.T) {
	n := testnet.New(t)
	n.Name("intranet.example", "10.0.0.8")
	var mu sync.Mutex
	asked := map[string]bool{}
	serve := func(host string, pages map[string]string) {
		n.Serve(t, host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			asked[host+r.URL.Path] = true
			mu.Unlock()
			testnet.Page("%s", pages[r.URL.Path])(w, r)
		}))
	}
	serve("a.example", map[string]string{
		"/": `<title>Shop</title><p>1</p>
			<x-card><span slot=price>3</span><b slot=title>2</b><i slot=none>no-1</i></x-card><p>4</p>
			<iframe src="/same" width=400 height=200></iframe><p>7</p>
			<iframe src="http://book.example/" width=400 height=200></iframe><p>12</p>
			<iframe srcdoc="<p id=x>no-2</p><script>x.textContent = '13'</script>" width=400 height=200></iframe>
			<iframe src="http://ad.doubleclick.net/" width=300 height=250></iframe>
			<iframe id="google_ads_iframe_1" srcdoc="no-3" width=300 height=250></iframe>
			<iframe src="/hidden" style="display:none"></iframe><iframe src="/tiny" width=1 height=1></iframe>
			<div style="visibility:hidden"><iframe src="/unseen" width=300 height=250></iframe></div>
			<iframe src="http://intranet.example/" width=300 height=250></iframe><p>14</p>
			<script>customElements.define('x-card', class extends HTMLElement { constructor() { super()
				this.attachShadow({mode: 'open'}).innerHTML = '<style>.h{display:none}</style><h2><slot name=title></slot></h2><p class=h>no-4</p><slot name=price></slot>' } })</script>`,
		"/same":   `<p>5</p><a href="next">6</a><p style="opacity:0">no-5</p>`,
		"/hidden": "no-6", "/tiny": "no-7", "/unseen": "no-8",
	})
	serve("book.example", map[string]string{
		"/":     `<base href="/table/"><p>8</p><script>document.write('<a href="late">9</a>')</script><iframe src="/deep" width=200 height=80></iframe><p>11</p>`,
		"/deep": `<p>10</p>`,
	})
	serve("ad.doubleclick.net", map[string]string{"/": "no-9"})
	eachEngine(t, func(t *testing.T, e *Engine) {
		clear(asked)
		resp, _, err := newPool(t, 1).Read(timeout(t, 30*time.Second), request(n, e, "http://a.example/"))
		if err != nil {
			t.Fatal(err)
		}
		text, links := textOf(t, resp)
		if text != "1 2 3 4 5 6 7 8 9 10 11 12 13 14" {
			t.Errorf("got %q", text)
		}
		if got := strings.Join(links, " "); got != "http://a.example/next http://book.example/table/late" {
			t.Errorf("links %s", got)
		}
		if asked["ad.doubleclick.net/"] {
			t.Error("an advert was loaded")
		}
		if raw := page.WithoutMarks(resp.HTML); strings.Contains(raw, "data-scrape") || !strings.Contains(raw, `shadowrootmode="open"`) {
			t.Errorf("the raw page: %s", raw)
		}
	})
}

func TestFramesStayInsideTheLimits(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			testnet.Page(`<p>start</p>%s<p>end</p>`, strings.Repeat(`<iframe src="/in" width=200 height=100></iframe>`, 5))(w, r)
			return
		}
		testnet.Page(`<p>inside</p><p>%s</p>`, strings.Repeat("x", 300_000))(w, r)
	}))
	// A page that puts itself into itself, and one that marks its own elements like us.
	n.Serve(t, "self.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inner := ""
		if len(r.URL.RawQuery) < 6 {
			inner = `<iframe src="/?` + r.URL.RawQuery + `x" width=300 height=200></iframe>`
		}
		testnet.Page("<p>me</p>%s", inner)(w, r)
	}))
	n.Serve(t, "many.example", testnet.Page("%s", strings.Repeat(`<iframe srcdoc="<p>one" width=60 height=40></iframe>`, 120)))
	n.Serve(t, "marks.example", testnet.Page(`<iframe data-scrape-frame="<p>fake</p>" src="/x.html" width=300 height=100 style="display:none"></iframe><p data-scrape-hidden=all>shown</p>`))
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		resp, _, err := p.Read(timeout(t, 30*time.Second), request(n, e, "http://a.example/"))
		if err != nil {
			t.Fatal(err)
		}
		if text, _ := textOf(t, resp); !resp.Truncated || len(resp.HTML) > 1<<20 || strings.Count(text, "inside") != 3 || !strings.HasSuffix(text, "end") {
			t.Errorf("%d bytes, truncated %v, %d frames", len(resp.HTML), resp.Truncated, strings.Count(text, "inside"))
		}
		if resp, _, err = p.Read(timeout(t, 30*time.Second), request(n, e, "http://self.example/?")); err != nil {
			t.Fatal(err)
		}
		if text, _ := textOf(t, resp); strings.Count(text, "me") > page.MaxFrameDepth+1 {
			t.Errorf("got %q", text)
		}
		if resp, _, err = p.Read(timeout(t, 30*time.Second), request(n, e, "http://many.example/")); err != nil {
			t.Fatal(err)
		}
		if text, _ := textOf(t, resp); strings.Count(text, "one") != maxFrames || !resp.Truncated {
			t.Errorf("%d of many frames, truncated %v", strings.Count(text, "one"), resp.Truncated)
		}
		if resp, _, err = p.Read(timeout(t, 30*time.Second), request(n, e, "http://marks.example/")); err != nil {
			t.Fatal(err)
		}
		if text, _ := textOf(t, resp); strings.Contains(text, "fake") {
			t.Errorf("got %q", text)
		}
	})
}

func TestWhichFramesCount(t *testing.T) {
	at := &url.URL{Scheme: "https", Host: "www.bakery.co.uk", Path: "/"}
	for frame, want := range map[string]bool{
		"https://booking.bakery.co.uk/ads/x":                   true,
		"https://widget.resdiary.example/book":                 true,
		"https://www.youtube.com/embed/x":                      false,
		"https://www.google.com/maps/embed?pb=1":               false,
		"https://td.doubleclick.net/td/rul/1":                  false,
		"https://widget.intercom.io/x":                         false,
		"https://www.google.com/recaptcha/api2/anchor":         false,
		"https://other.co.uk/menu":                             true,
		"https://cdn.privacy-mgmt.com/index.html?message_id=1": false,
		"about:srcdoc": true,
	} {
		u, _ := url.Parse(frame)
		if got := ours(at, u, ""); got != want {
			t.Errorf("%s: got %v", frame, got)
		}
	}
	if ours(at, &url.URL{Scheme: "about", Opaque: "srcdoc"}, fmt.Sprint("google_ads_iframe_", 1)) {
		t.Error("an advert without an address counts")
	}
}

func TestWhatIsNotDownloaded(t *testing.T) {
	tab := &tab{}
	for _, tc := range []struct {
		address, kind string
		want          bool
	}{
		{"https://www.googletagmanager.com/gtm.js?id=x", "Script", false}, {"https://region1.google-analytics.com/g/collect", "Fetch", false},
		{"https://bakery.example/app.js", "Script", true}, {"https://bakery.example/site.css", "Stylesheet", true}, {"https://api.bakery.example/menu", "XHR", true},
		{"https://bakery.example/a.jpg", "Image", false}, {"https://bakery.example/a.woff2", "Font", false}, {"https://bakery.example/a.mp4", "Media", false},
		{"https://cdn.cookielaw.org/otSDKStub.js", "Script", true}, {"https://cdn.optimizely.com/js/1.js", "Script", true},
		{"https://notgoogle-analytics.com/x.js", "Script", true}, {"https://www.googletagmanager.com/", "Document", true}, {"ftp://x.example/", "Script", false},
	} {
		u, _ := url.Parse(tc.address)
		if got := tab.wants(u, tc.kind); got != tc.want {
			t.Errorf("%s: got %v", tc.address, got)
		}
	}
}
