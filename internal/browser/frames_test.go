package browser

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// textOf is the page as a caller gets it, on one line.
func textOf(t *testing.T, resp *Response) (text string, links []string) {
	t.Helper()
	p, err := page.ParseRendered(resp.HTML, resp.URL, resp.Mark)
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
		if raw := resp.Mark.Clean(resp.HTML); strings.Contains(raw, "no-2") || strings.Contains(raw, string(resp.Mark)) || !strings.Contains(raw, `shadowrootmode="open"`) {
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
	// The way it was done before there were better ones.
	n.Serve(t, "old.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			testnet.Page(`<title>Old</title><frameset cols="200,*"><frame src="/menu"><frameset rows="100,*"><frame src="/top"><frame src="/main"></frameset><noframes>no</noframes></frameset>`)(w, r)
			return
		}
		testnet.Page(`<p>%s</p>`, r.URL.Path[1:])(w, r)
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
		if resp, _, err = p.Read(timeout(t, 30*time.Second), request(n, e, "http://old.example/")); err != nil {
			t.Fatal(err)
		}
		if text, _ := textOf(t, resp); text != "menu top main" {
			t.Errorf("a page of frames only: %q", text)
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

func TestLostFrames(t *testing.T) {
	const failedTree = `{"frameTree":{"frame":{"id":"root"},"childFrames":[{"frame":{"id":"x","url":"chrome-error://chromewebdata/","unreachableURL":"https://a.example/prices"}}]}}`
	const blankTree = `{"frameTree":{"frame":{"id":"root"},"childFrames":[{"frame":{"id":"x","url":"about:blank"}}]}}`
	const owner = `{"backendNodeId":1}`
	const node = `{"object":{"objectId":"x"}}`
	const visible = `{"result":{"value":0}}`
	for _, tc := range []struct {
		name    string
		replies []string
		lost    bool
	}{
		{"tree failure", nil, true},
		{"owner failure", []string{failedTree}, true},
		{"network failure", []string{blankTree, owner, node, visible}, true},
		{"frame went away", []string{`{"frameTree":{"frame":{"id":"root"}}}`}, true},
		{"owner script failed", []string{failedTree, owner, node, `{"exceptionDetails":{}}`}, true},
		{"forbidden", []string{failedTree, owner, node, visible}, false},
		{"hidden", []string{failedTree, owner, node, `{"result":{"value":-1}}`}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replies, w := io.Pipe()
			commands, out := io.Pipe()
			p := newPipe(replies, out)
			defer p.close()
			defer replies.Close()
			defer commands.Close()
			go func() {
				defer w.Close()
				b := bufio.NewReader(commands)
				for i, result := range tc.replies {
					if _, err := b.ReadBytes(0); err != nil {
						return
					}
					fmt.Fprintf(w, "{\"id\":%d,\"result\":%s}\x00", i+1, result)
				}
				b.ReadBytes(0)
			}()
			tab := tab{pipe: p, mark: "m", loading: map[string]asking{}, targetID: "root"}
			if reason := map[string]string{"network failure": "net::ERR_EMPTY_RESPONSE", "forbidden": "net::ERR_BLOCKED_BY_RESPONSE"}[tc.name]; reason != "" {
				tab.event("", "Network.requestWillBeSent", []byte(`{"requestId":"r","type":"Document","request":{"url":"https://a.example/prices"},"frameId":"x"}`))
				tab.event("", "Network.loadingFailed", []byte(`{"requestId":"r","type":"Document","errorText":"`+reason+`"}`))
			}
			d := &document{URL: "https://a.example/", Frames: []string{"prices"}, HTML: `<iframe m-frame="0"></iframe>`}
			tab.fillFrames(t.Context(), d, "", "root", 0)
			if tc.name == "network failure" && p.lastID > 4 {
				t.Error("tried to read a failed document")
			}
			if tab.frames.lost != tc.lost || d.Truncated != tc.lost {
				t.Errorf("lost %v, truncated %v", tab.frames.lost, d.Truncated)
			}
		})
	}
}

// TestFramesThatDoNotCome has frames whose page may come the next time, and others that never do.
func TestFramesThatDoNotCome(t *testing.T) {
	n := testnet.New(t)
	hangUp := func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
	n.Serve(t, "down.a.example", http.HandlerFunc(hangUp))
	n.Serve(t, "deny.a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		testnet.Page("no page")(w, r)
	}))
	n.Serve(t, "gone.a.example", http.NotFoundHandler())
	n.Serve(t, "csp.a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		testnet.Page("no page")(w, r)
	}))
	n.Serve(t, "file.a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte("no"))
	}))
	frames := map[string]string{
		"down":            `<iframe src="http://down.a.example/" width=300 height=200></iframe>`,
		"deny":            `<iframe src="http://deny.a.example/" width=300 height=200></iframe>`,
		"csp":             `<iframe src="http://csp.a.example/" width=300 height=200></iframe>`,
		"gone":            `<iframe src="http://gone.a.example/" width=300 height=200></iframe>`,
		"file":            `<iframe src="http://file.a.example/" width=300 height=200></iframe>`,
		"ad":              `<iframe src="http://ad.doubleclick.net/" width=300 height=200></iframe>`,
		"lazy":            `<div style="height:30000px"></div><iframe loading=lazy src="http://gone.a.example/" width=300 height=200></iframe>`,
		"none":            `<iframe width=300 height=200></iframe><object data="http://gone.a.example/" type="text/html" width=300 height=200></object>`,
		"hidden and down": `<iframe src="http://down.a.example/" style="display:none"></iframe>`,
	}
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testnet.Page("<p>%s</p>%s", strings.Repeat("Bread. ", 40), frames[r.URL.Query().Get("f")])(w, r)
	}))
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		for name := range frames {
			resp, _, err := p.Read(timeout(t, 30*time.Second), request(n, e, "http://a.example/?f="+url.QueryEscape(name)))
			if err != nil {
				t.Fatal(err)
			}
			if lost := name == "down"; resp.Partial != lost || resp.Truncated != lost {
				t.Errorf("%s: partial %v, truncated %v", name, resp.Partial, resp.Truncated)
			}
			if text, _ := textOf(t, resp); strings.Contains(text, "no page") || !strings.HasPrefix(text, "Bread. ") {
				t.Errorf("%s: got %q", name, text)
			}
		}
	})
}

// TestSaysThatAFrameIsMissing has a frame that nobody could ask for. Without a word about it, the caller only sees that the
// page has no hash.
func TestSaysThatAFrameIsMissing(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "other.test", testnet.Page("no"))
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testnet.Page(`<p>%s</p><iframe src="http://other.test/" %s></iframe>`, strings.Repeat("Bread. ", 40), r.URL.Query().Get("f"))(w, r)
	}))
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		for _, attributes := range []string{"width=300 height=200", "width=1 height=1", "style=display:none"} {
			r := request(n, e, "http://a.example/?f="+url.QueryEscape(attributes))
			r.OnFrame = func(context.Context, *url.URL) error { return fault.New(fault.RobotsUnavailable, "busy") }
			resp, _, err := p.Read(timeout(t, 30*time.Second), r)
			if err != nil {
				t.Fatal(err)
			}
			if !resp.Partial || !resp.Truncated && len(resp.Warnings) == 0 {
				t.Errorf("%s: partial %v, truncated %v, warnings %v", attributes, resp.Partial, resp.Truncated, resp.Warnings)
			}
		}
	})
}

// TestWithoutFrames has a caller that wants only what the page says itself.
func TestWithoutFrames(t *testing.T) {
	n := testnet.New(t)
	var asked atomic.Int32
	count := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		testnet.Page("no")(w, r)
	})
	n.Serve(t, "other.test", count)
	n.Serve(t, "in.a.example", count)
	n.Serve(t, "a.example", testnet.Page(`<p>%s</p><iframe src="http://other.test/" width=300 height=200></iframe><iframe src="http://in.a.example/" width=300 height=200></iframe>
		<iframe srcdoc="<p>no</p>" width=300 height=200></iframe><p>end</p>`, strings.Repeat("Bread. ", 40)))
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		for _, screenshot := range []bool{false, true} {
			asked.Store(0)
			r := request(n, e, "http://a.example/")
			r.NoFrames, r.Screenshot = true, screenshot
			r.OnFrame = func(context.Context, *url.URL) error { return fault.New(fault.RobotsUnavailable, "busy") }
			resp, _, err := p.Read(timeout(t, 30*time.Second), r)
			if err != nil {
				t.Fatal(err)
			}
			if text, _ := textOf(t, resp); strings.Contains(text, "no") || !strings.HasSuffix(text, "end") {
				t.Errorf("got %q", text)
			}
			if resp.Partial || resp.Truncated || len(resp.Warnings) > 0 || !screenshot && asked.Load() > 0 {
				t.Errorf("partial %v, truncated %v, warnings %v, %d frames loaded", resp.Partial, resp.Truncated, resp.Warnings, asked.Load())
			}
			if raw := resp.Mark.Clean(resp.HTML); !strings.Contains(raw, `src="http://other.test/"`) || !strings.Contains(raw, "srcdoc=") {
				t.Errorf("the raw page: %s", raw)
			}
		}
	})
}
