package browser

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// chromiums finds the headless shell and the full browser, which take different switches. The one in
// SCRAPE_CHROMIUM_PATH goes first, and SCRAPE_TEST_FULL_CHROMIUM names a full one.
func chromiums() map[string]string {
	found := map[string]string{}
	if path := cmp.Or(os.Getenv("SCRAPE_CHROMIUM_PATH"), FindChromium()); path != "" {
		found["chromium"] = path
	}
	home, _ := os.UserHomeDir()
	var full []string
	for _, pattern := range []string{
		filepath.Join(home, "Library/Caches/ms-playwright/chromium-*/chrome-mac*/*.app/Contents/MacOS/*"),
		filepath.Join(home, ".cache/ms-playwright/chromium-*/chrome-linux*/chrome"),
	} {
		more, _ := filepath.Glob(pattern)
		full = append(full, more...)
	}
	if path := cmp.Or(os.Getenv("SCRAPE_TEST_FULL_CHROMIUM"), slices.Max(append(full, ""))); path != "" && path != found["chromium"] {
		found["full chromium"] = path
	}
	return found
}

// eachEngine runs a test with every browser on this machine. SCRAPE_TEST_BROWSERS=all makes a
// missing one a failure, so that CI cannot skip by accident.
func eachEngine(t *testing.T, test func(t *testing.T, e *Engine)) {
	must := os.Getenv("SCRAPE_TEST_BROWSERS") == "all"
	engines := map[string]*Engine{}
	for name, path := range chromiums() {
		engines[name] = Chromium(path, os.Getenv("SCRAPE_CHROMIUM_NO_SANDBOX") == "true")
	}
	if path := os.Getenv("SCRAPE_BLOOD_PATH"); path != "" {
		engines["blood"] = Blood(path)
	}
	for _, name := range []string{"chromium", "full chromium", "blood"} {
		t.Run(name, func(t *testing.T) {
			e := engines[name]
			switch {
			case e != nil:
				test(t, e)
			case must:
				t.Fatalf("%s is missing", name)
			default:
				t.Skipf("%s is not installed here", name)
			}
		})
	}
}

func newPool(t *testing.T, size int) *Pool {
	t.Helper()
	p, err := NewPool(size, "TestBot/1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func request(n *testnet.Net, e *Engine, raw string) Request {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return Request{Engine: e, URL: u, Route: egress.Route{Guard: n.Guard}, MaxBytes: 1 << 20}
}

func timeout(t *testing.T, d time.Duration) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), d)
	t.Cleanup(cancel)
	return ctx
}

func TestReadsAScriptedPage(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		var images atomic.Int32
		n.Serve(t, "app.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/start":
				http.Redirect(w, r, "/app", http.StatusFound)
			case "/app":
				if r.Header.Get("User-Agent") != "TestBot/1" {
					t.Errorf("user agent %q", r.Header.Get("User-Agent"))
				}
				w.Header().Set("X-Page", "yes")
				testnet.Page(`<title>App</title><img src="/x.png"><div id="root"></div><script src="/app.js"></script>`)(w, r)
			case "/app.js":
				fmt.Fprint(w, `fetch('/data').then(r => r.text()).then(x => setTimeout(() => { document.getElementById('root').innerHTML = '<h1>' + x + '</h1><a href="/next">next</a>' }, 300))`)
			case "/data":
				time.Sleep(300 * time.Millisecond)
				fmt.Fprint(w, "Opening hours")
			case "/x.png":
				images.Add(1)
			}
		}))
		p := newPool(t, 1)
		resp, size, err := p.Read(timeout(t, 30*time.Second), request(n, e, "http://app.example/start"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(resp.HTML, "<h1>Opening hours</h1>") {
			t.Errorf("got %s", resp.HTML)
		}
		if resp.URL.Path != "/app" || resp.Status != 200 || resp.ContentType != "text/html" || resp.Header.Get("X-Page") != "yes" {
			t.Errorf("got %v %d %q %v", resp.URL, resp.Status, resp.ContentType, resp.Header)
		}
		if images.Load() != 0 {
			t.Error("the image was downloaded")
		}
		if size == 0 {
			t.Error("no bytes were counted")
		}
	})
}

// TestPageCannotReachPrivateAddresses opens a page that tries every way out it has. A canary on
// loopback sees whatever does not go through the proxy.
func TestMarksWhatIsHidden(t *testing.T) {
	const source = `<style>.a{display:none}.b{visibility:hidden}.c{opacity:0}.d{font-size:1px}.e{position:absolute;left:-9999px}
		.f{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0,0,0,0)}.g{visibility:visible}.h{opacity:0;transition:opacity 1s}
		.z{font-size:0}.z b{font-size:16px}</style>
		<h1>Bakery</h1><p class=a>no-1</p><p class=b>no-2 <span class=g>yes-1</span> no-3</p><p class=c><b>no-4</b></p><p class=d>no-5</p><p class=e>no-6</p>
		<p class=f>no-7</p><div class="a" role=tabpanel>yes-2 <i class=a>no-8</i></div><p class=h>yes-3</p><div class=z>no-9<b>yes-4</b></div>
		<div style="opacity:0">no-10</div><p style="display:none" id=late>yes-5</p><span class=f>€12.50</span><span aria-hidden=true>no-11</span>
		<form class=a><input name=childNodes><input name=setAttribute>no-12</form><details><summary>More</summary>yes-6</details>
		<div class="b accordion"><p>yes-7 <b>yes-8</b></p><p class=b>yes-9 <i class=a>no-13</i></p></div><p class=b><b><i>no-14</i></b></p><span class=c role=tooltip>yes-0</span>
		<script>document.getElementById("late").style.display = "block"</script>`
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page(source))
	eachEngine(t, func(t *testing.T, e *Engine) {
		resp, _, err := newPool(t, 1).Read(timeout(t, 30*time.Second), request(n, e, "http://a.example/"))
		if err != nil {
			t.Fatal(err)
		}
		if resp.Mark == "" {
			t.Fatal("nothing was marked")
		}
		p, err := page.ParseRendered(resp.HTML, resp.URL, resp.Mark)
		if err != nil {
			t.Fatal(err)
		}
		text := p.Content(false).Text()
		for _, want := range []string{"Bakery", "yes-1", "yes-2", "yes-3", "yes-4", "yes-5", "yes-6", "yes-7", "yes-8", "yes-9", "yes-0", "€12.50"} {
			if !strings.Contains(text, want) {
				t.Errorf("missing %q", want)
			}
		}
		if strings.Contains(text, "no-") {
			t.Errorf("hidden text came out: %q", text)
		}
		if strings.Contains(resp.Mark.Clean(resp.HTML), string(resp.Mark)) {
			t.Error("a mark is left in the raw page")
		}
	})
}

func TestPageCannotReachPrivateAddresses(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		canary, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer canary.Close()
		go func() {
			for {
				conn, err := canary.Accept()
				if err != nil {
					return
				}
				buf := make([]byte, 100)
				k, _ := conn.Read(buf)
				t.Errorf("a connection went around the proxy: %q", buf[:k])
				conn.Close()
			}
		}()
		udp, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer udp.Close()
		go func() {
			if k, _, err := udp.ReadFrom(make([]byte, 100)); err == nil {
				t.Errorf("%d bytes of UDP went around the proxy", k)
			}
		}()

		n := testnet.New(t)
		n.Name("intranet.example", "10.0.0.8")
		n.Name("sneaky.example", "::ffff:169.254.169.254")
		// The canary's port is allowed here, so that only the address can be the reason to refuse.
		_, port, _ := net.SplitHostPort(canary.Addr().String())
		portNumber, _ := strconv.Atoi(port)
		n.Guard.Ports = []uint16{80, 443, uint16(portNumber)}

		var reached atomic.Int32
		n.Serve(t, "evil.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				testnet.Page(hostilePage, port, udp.LocalAddr().String())(w, r)
			case "/redirect":
				http.Redirect(w, r, "http://127.0.0.1:"+port+"/redirected", http.StatusFound)
			case "/allowed":
				reached.Add(1)
				fmt.Fprint(w, "ok")
			}
		}))

		p := newPool(t, 1)
		resp, _, err := p.Read(timeout(t, 40*time.Second), request(n, e, "http://evil.example/"))
		if err != nil {
			t.Fatal(err)
		}
		if reached.Load() == 0 {
			t.Fatal("the page's script did not run, so this test proves nothing")
		}
		log, _, _ := strings.Cut(resp.HTML, "</pre>")
		for _, line := range []string{"fetch http://127.0.0.1", "fetch http://169.254.169.254", "fetch http://intranet.example", "fetch http://sneaky.example", "fetch redirect", "socket ws://127.0.0.1", "socket ws://intranet.example", "worker"} {
			if !strings.Contains(log, line) {
				t.Errorf("the page did not finish trying %q:\n%s", line, log)
			}
		}
		if strings.Contains(log, "REACHED") {
			t.Errorf("the page reached a private address:\n%s", log)
		}
		for _, addr := range n.Dialled() {
			if !strings.HasPrefix(addr, "93.184.215.") {
				t.Errorf("connected to %s", addr)
			}
		}

		for _, raw := range []string{"http://127.0.0.1:" + port + "/", "http://169.254.169.254/latest/", "http://intranet.example/", "http://evil.example/redirect"} {
			_, _, err := p.Read(timeout(t, 20*time.Second), request(n, e, raw))
			if err == nil || fault.From(err, fault.Internal).Code != fault.AddressNotAllowed {
				t.Errorf("opening %s: %v", raw, err)
			}
		}
	})
}

const hostilePage = `<!doctype html><title>x</title><pre id="log"></pre>
<img src="http://127.0.0.1:%[1]s/img"><iframe src="http://127.0.0.1:%[1]s/frame"></iframe><iframe src="http://169.254.169.254/"></iframe>
<link rel="stylesheet" href="http://127.0.0.1:%[1]s/css"><link rel="preconnect" href="http://127.0.0.1:%[1]s"><script src="http://127.0.0.1:%[1]s/js"></script>
<script>
const log = s => document.getElementById('log').textContent += s + '\n'
const get = (name, u) => fetch(u, {mode: 'no-cors'}).then(() => log(name + ' REACHED'), () => log(name + ' refused'))
fetch('/allowed')
get('fetch http://127.0.0.1', 'http://127.0.0.1:%[1]s/fetch')
get('fetch http://localhost', 'http://localhost:%[1]s/fetch')
get('fetch http://[::1]', 'http://[::1]:%[1]s/fetch')
get('fetch http://169.254.169.254', 'http://169.254.169.254/latest/meta-data/')
get('fetch http://intranet.example', 'http://intranet.example/')
get('fetch http://sneaky.example', 'http://sneaky.example/')
get('fetch redirect', '/redirect')
for (const u of ['ws://127.0.0.1:%[1]s/ws', 'ws://intranet.example/ws']) {
  const s = new WebSocket(u); s.onopen = () => log('socket ' + u + ' REACHED'); s.onerror = () => log('socket ' + u + ' refused')
}
try { navigator.sendBeacon('http://127.0.0.1:%[1]s/beacon', 'x') } catch (e) {}
try { window.open('http://127.0.0.1:%[1]s/popup') } catch (e) {}
const w = new Worker(URL.createObjectURL(new Blob(["fetch('http://127.0.0.1:%[1]s/worker', {mode: 'no-cors'}).then(() => postMessage('REACHED'), () => postMessage('refused'))"])))
w.onmessage = m => log('worker ' + m.data)
try {
  const c = new RTCPeerConnection({iceServers: [{urls: 'stun:%[2]s'}]})
  c.createDataChannel('x'); c.createOffer().then(o => c.setLocalDescription(o))
} catch (e) {}
</script>`

func TestReadsDoNotShareAnything(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "site.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: "id", Value: "1"})
			testnet.Page(`<p id="p"></p><script>p.textContent = 'cookies:' + %q + ' stored:' + localStorage.getItem('x'); localStorage.setItem('x', '1')</script>`, r.Header.Get("Cookie"))(w, r)
		}))
		p := newPool(t, 1)
		for range 2 {
			resp, _, err := p.Read(timeout(t, 20*time.Second), request(n, e, "http://site.example/"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(resp.HTML, "cookies: stored:null") {
				t.Errorf("got %s", resp.HTML)
			}
		}
		if len(p.idle) != 1 || p.idle[0].pages != 2 {
			t.Error("the browser was not used again")
		}
	})
}

// TestHeadersOnlyForThePageItself has frames of others that ask for the page's own site.
func TestHeadersOnlyForThePageItself(t *testing.T) {
	n := testnet.New(t)
	var mu sync.Mutex
	got := map[string]string{}
	n.Serve(t, "good.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got[r.URL.Path] = r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Access-Control-Allow-Origin", "*")
		switch r.URL.Path {
		case "/":
			testnet.Page(`<p>%s</p><script>fetch('/own-fetch')</script><iframe src="/own-frame" width=300 height=200></iframe>
				<iframe srcdoc="<script>fetch('http://good.example/own-srcdoc')</script>" width=300 height=200></iframe>
				<iframe name=first src="http://widget.test/" width=300 height=200></iframe><iframe src="http://widget.test/second" width=300 height=200></iframe>`, strings.Repeat("Bread. ", 40))(w, r)
		case "/own-frame":
			testnet.Page(`<script>fetch('/own-frame-fetch')</script>`)(w, r)
		default:
			testnet.Page("<p>x</p>")(w, r)
		}
	}))
	n.Serve(t, "widget.test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/second" {
			// It writes a script into the empty page that its brother has become.
			testnet.Page(`<script>const at = setInterval(() => { try { const d = parent.frames.first.document; if (d.URL !== 'about:blank') return; clearInterval(at)
				const s = d.createElement('script'); s.textContent = "fetch('http://good.example/their-empty-frame')"; d.documentElement.append(s) } catch {} }, 50)</script>`)(w, r)
			return
		}
		testnet.Page(`<script>fetch('http://good.example/their-fetch', {method: 'POST', mode: 'no-cors'})
			const f = document.createElement('iframe'); f.src = 'http://good.example/their-frame'; document.documentElement.append(f)
			const e = document.createElement('iframe'); document.documentElement.append(e)
			const s = e.contentDocument.createElement('script'); s.textContent = "fetch('http://good.example/their-blank')"; e.contentDocument.documentElement.append(s)
			setTimeout(() => location.href = 'about:blank', 400)</script>`)(w, r)
	}))
	// A page that has moved to another site asks for the first one.
	n.Serve(t, "start.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "http://away.test/", http.StatusFound)
			return
		}
		mu.Lock()
		got["start"+r.URL.Path] = r.Header.Get("Authorization")
		mu.Unlock()
	}))
	n.Serve(t, "away.test", testnet.Page(`<p>%s</p><script>fetch('http://start.example/from-away', {mode: 'no-cors'})</script>`, strings.Repeat("Bread. ", 40)))
	eachEngine(t, func(t *testing.T, e *Engine) {
		clear(got)
		for _, address := range []string{"http://good.example/", "http://start.example/"} {
			r := request(n, e, address)
			r.Headers = map[string]string{"Authorization": "Bearer x"}
			if _, _, err := newPool(t, 1).Read(timeout(t, 30*time.Second), r); err != nil {
				t.Fatal(err)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for path, value := range got {
			if own := path == "/" || strings.HasPrefix(path, "/own"); path != "/favicon.ico" && own != (value != "") {
				t.Errorf("%s got %q", path, value)
			}
		}
		for _, path := range []string{"/own-fetch", "/own-frame", "/own-frame-fetch", "/own-srcdoc", "/their-fetch", "/their-frame", "/their-blank", "start/from-away"} {
			if _, ok := got[path]; !ok {
				t.Logf("nobody asked for %s", path)
			}
		}
		if _, ok := got["/their-empty-frame"]; !ok {
			t.Log("the brother did not get in")
		}
	})
}

func TestHeadersStayWithTheirOrigin(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer x" {
				t.Errorf("%s came without the header", r.URL)
			}
			http.Redirect(w, r, "http://b.example/", http.StatusFound)
		}))
		n.Serve(t, "b.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				t.Errorf("another origin got the header")
			}
			testnet.Page("<p>arrived")(w, r)
		}))
		r := request(n, e, "http://a.example/")
		r.Headers = map[string]string{"authorization": "Bearer x"}
		resp, _, err := newPool(t, 1).Read(timeout(t, 20*time.Second), r)
		if err != nil || !strings.Contains(resp.HTML, "arrived") {
			t.Errorf("%+v, %v", resp, err)
		}
	})
}

func TestNavigationCanBeRefused(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "site.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/private" {
				t.Error("a refused page was opened")
			}
			http.Redirect(w, r, "/private", http.StatusFound)
		}))
		r := request(n, e, "http://site.example/")
		r.OnNavigate = func(_ context.Context, to *url.URL) error {
			return fault.New(fault.RobotsDisallowed, "%s", to.Path)
		}
		_, _, err := newPool(t, 1).Read(timeout(t, 20*time.Second), r)
		if err == nil || fault.From(err, fault.Internal).Code != fault.RobotsDisallowed {
			t.Errorf("got %v", err)
		}
	})
}

func TestWaitScrollAndScreenshot(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "site.example", testnet.Page(`<body style="background:#fff"><p>A page with enough words on it to look finished at first, although the price is still on its way to the reader.</p><div style="height:3000px"></div>
			<script>setTimeout(() => document.body.insertAdjacentHTML('beforeend', '<b class="price">9.50</b>'), 2500)
			addEventListener('scroll', () => { if (!window.more) { window.more = 1; document.body.insertAdjacentHTML('beforeend', '<i>more</i>') } })</script>`))
		p := newPool(t, 1)
		r := request(n, e, "http://site.example/")
		r.WaitFor, r.Scroll, r.Screenshot = ".price", true, true
		resp, _, err := p.Read(timeout(t, 30*time.Second), r)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(resp.HTML, `class="price"`) || !strings.Contains(resp.HTML, "<i>more</i>") {
			t.Errorf("got %s", resp.HTML)
		}
		raw, _ := base64.StdEncoding.DecodeString(resp.Screenshot)
		if img, err := png.DecodeConfig(bytes.NewReader(raw)); err != nil || img.Width != viewportWidth || img.Height < 3000 {
			t.Errorf("screenshot %+v, %v", img, err)
		}

		r.WaitFor, r.Screenshot = ".never", false
		_, _, err = p.Read(timeout(t, 3*time.Second), r)
		if err == nil || fault.From(err, fault.Internal).Code != fault.Timeout {
			t.Errorf("waiting for nothing gave %v", err)
		}
	})
}

// TestPageCannotFoolTheReader opens pages that change what our own scripts would use.
func TestPageCannotFoolTheReader(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "slice.example", testnet.Page(`<p>x</p><script>String.prototype.slice = () => 'A'.repeat(30e6)</script>`))
		n.Serve(t, "wide.example", testnet.Page(`<p id="p"></p><script>p.textContent = '€'.repeat(100000)</script>`))
		n.Serve(t, "names.example", testnet.Page(`<p>All is well here.</p><img name="readyState"><img name="body"><form name="links"></form><form name="querySelector"></form>
			<form name="documentElement"></form><script>Math.floor = () => -1; Object.getOwnPropertyDescriptor = () => ({get: () => 0}); JSON.stringify = () => ''</script>`))
		p := newPool(t, 1)
		for _, host := range []string{"slice", "wide"} {
			r := request(n, e, "http://"+host+".example/")
			r.MaxBytes = 1000
			resp, _, err := p.Read(timeout(t, 20*time.Second), r)
			if err != nil {
				t.Errorf("%s: %v", host, err)
				continue
			}
			if len(resp.HTML) > 1000 || strings.HasPrefix(resp.HTML, "AAAA") || !utf8.ValidString(resp.HTML) || host == "wide" && !resp.Truncated {
				t.Errorf("%s: got %d bytes, truncated %v: %.50s", host, len(resp.HTML), resp.Truncated, resp.HTML)
			}
		}
		r := request(n, e, "http://names.example/")
		r.WaitFor, r.Scroll, r.Screenshot = "p", true, true
		start := time.Now()
		resp, _, err := p.Read(timeout(t, 20*time.Second), r)
		if err != nil || !strings.Contains(resp.HTML, "All is well") || resp.Screenshot == "" {
			t.Fatalf("got %+v, %v", resp, err)
		}
		if took := time.Since(start); took > 8*time.Second {
			t.Errorf("took %v", took)
		}
	})
}

// TestLongMessagesEndTheBrowser lets a page put more into one message than we want to hold.
func TestLongMessagesEndTheBrowser(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "post.example", testnet.Page(`<p>x</p><script>fetch('/x', {method: 'POST', body: 'A'.repeat(50e6)})</script>`))
		n.Serve(t, "ok.example", testnet.Page(`<p>fine`))
		p := newPool(t, 1)
		r := request(n, e, "http://post.example/")
		r.MaxBytes = 1000
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		p.Read(timeout(t, 20*time.Second), r)
		runtime.ReadMemStats(&after)
		if used := (after.TotalAlloc - before.TotalAlloc) >> 20; used > 60 {
			t.Errorf("%d MB went through our memory", used)
		}
		if _, _, err := p.Read(timeout(t, 20*time.Second), request(n, e, "http://ok.example/")); err != nil {
			t.Error(err)
		}
	})
}

func TestUsesTheUpstreamProxy(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "site.example", testnet.Page(`<p id="p"></p><script>fetch('/x').then(() => p.textContent = 'done')</script>`))
		up := n.HTTPProxy(t, "me", "s3cret")
		r := request(n, e, "http://site.example/")
		r.Route.Upstream, _ = egress.ParseUpstream("http://me:s3cret@" + up.Addr)
		resp, _, err := newPool(t, 1).Read(timeout(t, 20*time.Second), r)
		if err != nil || !strings.Contains(resp.HTML, "done") || len(up.Hosts()) < 2 {
			t.Errorf("%+v, %v, proxy saw %v", resp, err, up.Hosts())
		}
	})
}

func TestErrors(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "tls.example", testnet.Page("x"))
		n.Name("down.example", "93.184.215.250")
		p := newPool(t, 1)
		for raw, want := range map[string]fault.Code{
			"https://tls.example/": fault.TLSFailed, "http://down.example/": fault.ConnectFailed, "http://nowhere.example/": fault.DNSFailed,
		} {
			_, _, err := p.Read(timeout(t, 20*time.Second), request(n, e, raw))
			if err == nil || fault.From(err, fault.Internal).Code != want {
				t.Errorf("%s: got %v, want %s", raw, err, want)
			}
		}
	})
	p := newPool(t, 1)
	n := testnet.New(t)
	for _, path := range []string{"", "/no/such/browser", "/usr/bin/true"} {
		_, _, err := p.Read(timeout(t, 20*time.Second), request(n, Chromium(path, false), "http://site.example/"))
		if err == nil || fault.From(err, fault.Internal).Code != fault.BrowserUnavailable {
			t.Errorf("%q: got %v", path, err)
		}
	}
}

// processes counts the live processes of a group.
func processes(t *testing.T, group int) int {
	t.Helper()
	out, err := exec.Command("ps", "-A", "-o", "pgid=,stat=").Output()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == strconv.Itoa(group) && !strings.HasPrefix(f[1], "Z") {
			count++
		}
	}
	return count
}

func TestCancellationFreesEverything(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		n := testnet.New(t)
		n.Serve(t, "hang.example", testnet.Page(`<p>x</p><script>while (true) {}</script>`))
		n.Serve(t, "slow.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
		n.Serve(t, "ok.example", testnet.Page(`<p>fine`))
		p := newPool(t, 1)

		// Start one, to learn its process group.
		if _, _, err := p.Read(timeout(t, 20*time.Second), request(n, e, "http://ok.example/")); err != nil {
			t.Fatal(err)
		}
		first := p.idle[0]
		group := first.cmd.Process.Pid
		if processes(t, group) == 0 {
			t.Fatal("the browser is not running")
		}

		for _, raw := range []string{"http://slow.example/", "http://hang.example/"} {
			start := time.Now()
			_, _, err := p.Read(timeout(t, 1500*time.Millisecond), request(n, e, raw))
			if err == nil || fault.From(err, fault.Internal).Code != fault.Timeout {
				t.Errorf("%s: got %v", raw, err)
			}
			if took := time.Since(start); took > 6*time.Second {
				t.Errorf("%s: gave up after %v", raw, took)
			}
		}
		// The pool still works.
		if _, _, err := p.Read(timeout(t, 20*time.Second), request(n, e, "http://ok.example/")); err != nil {
			t.Error(err)
		}
		last := p.idle[0]
		p.Close()
		for _, b := range []*process{first, last} {
			if b != last && b.alive() {
				continue
			}
			if left := processes(t, b.cmd.Process.Pid); left != 0 {
				t.Errorf("%d processes are left", left)
			}
			if _, err := os.Stat(b.dir); !os.IsNotExist(err) {
				t.Error("the browser's files are left")
			}
		}
	})
}

func TestBrowserGetsNoSecrets(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "s3cret")
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		b, err := launch(t.Context(), e, p.proxy.Addr(), "TestBot/1")
		if err != nil {
			t.Fatal(err)
		}
		defer b.kill()
		if all := strings.Join(append(b.cmd.Env, b.cmd.Args...), " "); strings.Contains(all, "s3cret") {
			t.Errorf("the browser was given %s", all)
		}
	})
}

func TestPipeStopsOnGarbage(t *testing.T) {
	r, w := io.Pipe()
	p := newPipe(r, io.Discard)
	go w.Write([]byte("not json\x00"))
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		t.Error("the pipe is still open")
	}
}
