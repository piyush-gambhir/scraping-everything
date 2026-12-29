package browser

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

const (
	// maxTraffic bounds everything one page downloads and sends: scripts, data and frames included.
	maxTraffic = 60 << 20
	// settleTime is how long a page may go on changing before we take it as it is.
	settleTime = 15 * time.Second
	scrollTime = 10 * time.Second
	pollEvery  = 200 * time.Millisecond
	// maxNavigations bounds how often one page may move on to another address, redirects included.
	maxNavigations = 20

	viewportWidth, viewportHeight = 1280, 900
	// maxWindow is how high the window gets, to show a page as a whole.
	maxWindow           = 20_000
	maxScreenshotHeight = 10_000

	// MaxScreenshot is the longest screenshot in base64, a PNG of 30 MB.
	MaxScreenshot = 40 << 20
)

// Request is one page to open.
type Request struct {
	Engine *Engine
	URL    *url.URL
	// Caller shares the browsers with others. All reads of a batch have the same one.
	Caller any
	Route  egress.Route
	// Headers go to requests for the origin of URL only.
	Headers    map[string]string
	MaxBytes   int64
	WaitFor    string
	Scroll     bool
	Screenshot bool
	// OnNavigate may refuse an address that the page goes on to, by returning an error.
	OnNavigate func(ctx context.Context, to *url.URL) error
}

// Response is the page as the browser shows it.
type Response struct {
	URL         *url.URL
	Status      int
	Header      http.Header
	ContentType string
	HTML        string
	// Marked is true when HTML has a page.HiddenMark on what visitors do not see.
	Marked bool
	// Screenshot is a PNG in base64.
	Screenshot string
	Truncated  bool
}

// Read opens a page, waits until it stops changing and returns it. bytes is what the page
// downloaded and sent, also when it failed.
func (p *Pool) Read(ctx context.Context, r Request) (resp *Response, bytes int64, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer context.AfterFunc(p.ctx, func() { cancel(context.Canceled) })()
	b, err := p.acquire(ctx, r.Engine, r.Caller)
	if err != nil {
		return nil, 0, err
	}
	healthy := false
	defer func() { p.release(b, healthy) }()

	way := p.proxy.Open(ctx, r.Route, maxTraffic)
	defer way.Close()

	t := &tab{pipe: b.pipe, request: r, way: way, ctx: ctx, crash: cancel, at: r.URL, loading: map[string]bool{}, apart: map[string]*apart{}}
	defer func() {
		// Cookies, storage and cache go with the context. If that does not work, the process goes.
		clean, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer stop()
		healthy = t.close(clean) == nil
	}()
	resp, err = t.read()
	if err != nil {
		return nil, way.Bytes(), t.explain(err)
	}
	resp.Truncated = resp.Truncated || way.Full()
	return resp, way.Bytes(), nil
}

// tab is one open page.
type tab struct {
	pipe    *pipe
	request Request
	way     *egress.Session
	ctx     context.Context
	crash   context.CancelCauseFunc

	contextID, targetID, session string
	frames                       int // how many were taken

	mu sync.Mutex
	// world is a place in the page for our own scripts, which the page's scripts cannot reach.
	world   int
	at      *url.URL // the address that the main frame last asked for
	refused error    // why OnNavigate said no
	moves   int      // how many addresses the main frame has asked for
	// stopCheck ends the OnNavigate that is still running.
	stopCheck context.CancelFunc
	status    int
	header    http.Header
	mime      string
	loading   map[string]bool
	apart     map[string]*apart // frames in processes of their own, by session
	changed   time.Time         // when a request last started or ended
}

type object = map[string]any

func (t *tab) call(method string, params, result any) error {
	return t.pipe.call(t.ctx, t.session, method, params, result)
}

func (t *tab) read() (*Response, error) {
	if err := t.open(); err != nil {
		return nil, err
	}
	var nav struct {
		ErrorText  string `json:"errorText"`
		IsDownload bool   `json:"isDownload"`
	}
	if err := t.call("Page.navigate", object{"url": t.request.URL.String()}, &nav); err != nil {
		return nil, err
	}
	if nav.IsDownload {
		return nil, fault.New(fault.UnsupportedContent, "the address is a file to download")
	}
	if nav.ErrorText != "" {
		return nil, t.navigationError(nav.ErrorText)
	}
	if err := t.settle(); err != nil {
		return nil, err
	}
	if t.request.Scroll || t.request.Screenshot {
		// Pages that fill the window look odd in a high one, and nothing scrolls there.
		if err := t.window(viewportHeight); err != nil {
			return nil, err
		}
	}
	if t.request.Scroll {
		if err := t.scroll(); err != nil {
			return nil, err
		}
	}
	return t.take()
}

func (t *tab) open() error {
	// JSON can write one byte as six.
	limit := maxMessage + 6*t.request.MaxBytes
	if t.request.Screenshot {
		limit = max(limit, maxMessage+MaxScreenshot)
	}
	t.pipe.limit.Store(limit)
	var out struct {
		BrowserContextID string `json:"browserContextId"`
		TargetID         string `json:"targetId"`
		SessionID        string `json:"sessionId"`
	}
	if err := t.call("Target.createBrowserContext", object{"disposeOnDetach": true}, &out); err != nil {
		return err
	}
	t.contextID = out.BrowserContextID
	if err := t.call("Target.createTarget", object{"url": "about:blank", "browserContextId": t.contextID}, &out); err != nil {
		return err
	}
	t.targetID = out.TargetID
	if err := t.call("Target.attachToTarget", object{"targetId": t.targetID, "flatten": true}, &out); err != nil {
		return err
	}
	if err := t.call("Browser.setDownloadBehavior", object{"behavior": "deny", "browserContextId": t.contextID}, nil); err != nil {
		return err
	}
	t.pipe.mu.Lock()
	t.session = out.SessionID
	t.pipe.onEvent = t.event
	t.pipe.mu.Unlock()
	for _, c := range frameSetup {
		if err := t.call(c.method, c.params, nil); err != nil {
			return err
		}
	}
	if err := t.window(viewportHeight); err != nil {
		return err
	}
	// Not every browser has this one, and nothing depends on it.
	t.pipe.send(t.session, "Network.setBypassServiceWorker", object{"bypass": true}, nil)
	return nil
}

func (t *tab) close(ctx context.Context) error {
	t.pipe.mu.Lock()
	t.pipe.onEvent = nil
	t.pipe.mu.Unlock()
	t.pipe.limit.Store(maxMessage)
	if t.contextID == "" {
		return errGone
	}
	return t.pipe.call(ctx, "", "Target.disposeBrowserContext", object{"browserContextId": t.contextID}, nil)
}

// event runs on the goroutine that reads the pipe, so it must not wait for anything.
func (t *tab) event(session, method string, params json.RawMessage) {
	if !t.known(session) {
		return
	}
	var e struct {
		RequestID string `json:"requestId"`
		LoaderID  string `json:"loaderId"`
		FrameID   string `json:"frameId"`
		Type      string `json:"type"`
		Request   struct {
			URL string `json:"url"`
		} `json:"request"`
		Response struct {
			URL      string            `json:"url"`
			Status   int               `json:"status"`
			Headers  map[string]string `json:"headers"`
			MimeType string            `json:"mimeType"`
		} `json:"response"`
	}
	switch method {
	case "Fetch.requestPaused":
		t.paused(session, params)
		return
	case "Fetch.authRequired":
		t.authenticate(session, params)
		return
	case "Target.attachedToTarget":
		t.attached(params)
		return
	case "Target.targetInfoChanged":
		t.changedTarget(params)
		return
	case "Target.detachedFromTarget":
		t.detached(params)
		return
	case "Page.frameNavigated":
		var moved struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		}
		if json.Unmarshal(params, &moved) == nil && moved.Frame.ID == t.targetID {
			// Another process may use the same number for a world of the page's own.
			t.setWorld(0)
		}
		return
	case "Page.javascriptDialogOpening":
		t.pipe.send(session, "Page.handleJavaScriptDialog", object{"accept": true}, nil)
		return
	case "Inspector.targetCrashed", "Target.targetCrashed", "Inspector.detached":
		if session != t.session {
			return // a frame of its own, and the page goes on
		}
		t.crash(fault.New(fault.BrowserFailed, "the page crashed the browser"))
		return
	case "Network.requestWillBeSent", "Network.loadingFinished", "Network.loadingFailed", "Network.responseReceived":
		if json.Unmarshal(params, &e) != nil {
			return
		}
	default:
		return
	}
	id := session + " " + e.RequestID
	t.mu.Lock()
	defer t.mu.Unlock()
	switch method {
	case "Network.requestWillBeSent":
		// What we do not download brings no text, and counters never stop.
		if u, err := url.Parse(e.Request.URL); err == nil && t.wants(u, e.Type) && e.Type != "Image" && e.Type != "Font" {
			t.loading[id] = true
			t.changed = time.Now()
		}
	case "Network.loadingFinished", "Network.loadingFailed":
		if t.loading[id] {
			delete(t.loading, id)
			t.changed = time.Now()
		}
	case "Network.responseReceived":
		if e.Type != "Document" || e.FrameID != t.targetID {
			return
		}
		t.status, t.mime, t.header = e.Response.Status, e.Response.MimeType, http.Header{}
		for name, value := range e.Response.Headers {
			t.header.Set(name, value)
		}
	}
}

// paused decides about a request before the browser sends it.
func (t *tab) paused(session string, params json.RawMessage) {
	var e struct {
		RequestID    string `json:"requestId"`
		FrameID      string `json:"frameId"`
		ResourceType string `json:"resourceType"`
		Request      struct {
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"request"`
	}
	if json.Unmarshal(params, &e) != nil {
		return
	}
	u, err := url.Parse(e.Request.URL)
	inner := e.ResourceType == "Document" && e.FrameID != t.targetID
	if err != nil || !t.wants(u, e.ResourceType) || inner && !t.request.Screenshot && !page.OwnFrame(t.current(), u, "") {
		t.pipe.send(session, "Fetch.failRequest", object{"requestId": e.RequestID, "errorReason": "BlockedByClient"}, nil)
		return
	}
	proceed := func() {
		answer := object{"requestId": e.RequestID}
		if len(t.request.Headers) > 0 {
			answer["headers"] = t.headersFor(u, e.Request.Headers)
		}
		t.pipe.send(session, "Fetch.continueRequest", answer, nil)
	}
	if e.ResourceType != "Document" || e.FrameID != t.targetID {
		proceed()
		return
	}
	t.mu.Lock()
	t.at = u
	t.moves++
	move := t.moves
	if t.stopCheck != nil {
		// The browser has given up the last address for this one, so nobody waits for that answer.
		t.stopCheck()
	}
	ctx, cancel := context.WithCancel(t.ctx)
	t.stopCheck = cancel
	t.mu.Unlock()
	if move > maxNavigations {
		t.crash(fault.New(fault.TooManyRedirects, "the page moved on more than %d times", maxNavigations))
		return
	}
	if t.request.OnNavigate == nil || u.String() == t.request.URL.String() {
		proceed()
		return
	}
	// This may read a robots.txt, so it cannot run here.
	go func() {
		defer cancel()
		if err := t.request.OnNavigate(ctx, u); err != nil {
			t.mu.Lock()
			if move == t.moves {
				t.refused = err
			}
			t.mu.Unlock()
			t.pipe.send(session, "Fetch.failRequest", object{"requestId": e.RequestID, "errorReason": "AccessDenied"}, nil)
			return
		}
		proceed()
	}()
}

// current is the address of the page.
func (t *tab) current() *url.URL {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.at
}

func (t *tab) wants(u *url.URL, resourceType string) bool {
	switch u.Scheme {
	case "http", "https", "data", "blob":
	default:
		return false
	}
	if resourceType != "Document" && counters.MatchString(u.Hostname()) {
		return false
	}
	switch resourceType {
	case "Image", "Font":
		return t.request.Screenshot
	case "Media", "Ping", "Prefetch", "Manifest", "CSPViolationReport", "TextTrack":
		return false
	}
	return true
}

// headersFor adds the caller's headers for the page's own origin. For any other it takes them out,
// because the browser repeats them when it follows a redirect.
func (t *tab) headersFor(u *url.URL, headers map[string]string) []object {
	own := fetch.SameOrigin(u, t.request.URL)
	ours := http.Header{}
	for name, value := range t.request.Headers {
		ours.Set(name, value)
	}
	list := []object{}
	for name, value := range headers {
		if ours.Get(name) == "" {
			list = append(list, object{"name": name, "value": value})
		}
	}
	if own {
		for name := range ours {
			list = append(list, object{"name": name, "value": ours.Get(name)})
		}
	}
	return list
}

// authenticate gives our own proxy its password. It never answers a site.
func (t *tab) authenticate(session string, params json.RawMessage) {
	var e struct {
		RequestID     string `json:"requestId"`
		AuthChallenge struct {
			Source string `json:"source"`
		} `json:"authChallenge"`
	}
	if json.Unmarshal(params, &e) != nil {
		return
	}
	answer := object{"response": "CancelAuth"}
	if e.AuthChallenge.Source == "Proxy" {
		answer = object{"response": "ProvideCredentials", "username": t.way.User, "password": t.way.Password}
	}
	t.pipe.send(session, "Fetch.continueWithAuth", object{"requestId": e.RequestID, "authChallengeResponse": answer}, nil)
}

func (t *tab) navigationError(text string) error {
	t.mu.Lock()
	at, refused := t.at, t.refused
	t.mu.Unlock()
	if refused != nil {
		return refused
	}
	if f := t.way.Failure(at.Hostname()); f != nil {
		return f
	}
	switch {
	case strings.Contains(text, "ERR_CERT") || strings.Contains(text, "ERR_SSL"):
		return fault.New(fault.TLSFailed, "the site's certificate or encryption is not valid")
	case strings.Contains(text, "ERR_TOO_MANY_REDIRECTS"):
		return fault.New(fault.TooManyRedirects, "the page redirected too many times")
	case strings.Contains(text, "ERR_ABORTED"):
		return fault.New(fault.UnsupportedContent, "the address is not a page")
	case strings.Contains(text, "TIMED_OUT"):
		return fault.New(fault.Timeout, "the server took too long to answer")
	}
	return fault.New(fault.ConnectFailed, "the browser could not load the page")
}

// explain turns a protocol error into one for the caller.
func (t *tab) explain(err error) error {
	if _, ok := errors.AsType[*fault.Error](err); ok || t.ctx.Err() != nil {
		return err
	}
	return fault.Wrap(err, fault.BrowserFailed, "the browser failed")
}

func (t *tab) setWorld(id int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.world = id
}

// lookup makes doc(name), which reads a property of the document itself. A page can put an element
// of the same name in its place.
const lookup = `const doc = name => Object.getOwnPropertyDescriptor(Document.prototype, name).get.call(document);`

// evaluate runs the body of a function in our own world of the page.
func (t *tab) evaluate(body string, result any) error {
	_, err := t.evaluateIn(t.session, t.targetID, body, result)
	return err
}

// evaluateIn does it in a frame of the page, and returns the number of our world there.
func (t *tab) evaluateIn(session, frame, body string, result any) (world int, err error) {
	var out struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct{} `json:"exceptionDetails"`
	}
	main := frame == t.targetID
	run := func() error {
		if main {
			t.mu.Lock()
			world = t.world
			t.mu.Unlock()
		}
		if world == 0 {
			var made struct {
				ExecutionContextID int `json:"executionContextId"`
			}
			if err := t.pipe.call(t.ctx, session, "Page.createIsolatedWorld", object{"frameId": frame, "worldName": "scrape"}, &made); err != nil {
				return err
			}
			world = made.ExecutionContextID
			if main {
				t.setWorld(world)
			}
		}
		return t.pipe.call(t.ctx, session, "Runtime.evaluate", object{"expression": "(() => {" + lookup + body + "})()", "returnByValue": true, "contextId": world}, &out)
	}
	err = run()
	if err != nil && main && t.ctx.Err() == nil {
		// The world ends when the page moves on to another address.
		t.setWorld(0)
		err = run()
	}
	if err != nil {
		if main {
			t.setWorld(0)
		}
		return 0, err
	}
	if out.ExceptionDetails != nil {
		return 0, errScript
	}
	return world, json.Unmarshal(out.Result.Value, result)
}

var errScript = errors.New("a script in the page failed")

// look is what the page is like at one moment.
type look struct {
	Ready string `json:"ready"`
	Text  int    `json:"text"`
	Links int    `json:"links"`
	Found bool   `json:"found"`
	// Height is that of the page, and counts for nothing in settle.
	Height int `json:"height"`
}

// like reports whether two looks show the same page. A clock or a text that types itself changes a little.
func (l look) like(other look) bool {
	some := max(5, l.Text/200)
	return l.Ready == other.Ready && l.Links == other.Links && l.Found == other.Found && l.Text-other.Text <= some && other.Text-l.Text <= some
}

func (t *tab) look() (look, error) {
	found := "true"
	if t.request.WaitFor != "" {
		selector, _ := json.Marshal(t.request.WaitFor)
		found = "Document.prototype.querySelector.call(document, " + string(selector) + ") !== null"
	}
	var l look
	err := t.evaluate(`const body = doc("body");
		return {ready: doc("readyState"), text: body ? body.innerText.length : 0, links: doc("links").length, found: `+found+`,
			height: Math.floor(doc("documentElement").scrollHeight)}`, &l)
	return l, err
}

// quiet is how many requests are running, and how long none has started or ended.
func (t *tab) quiet() (running int, since time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.loading), time.Since(t.changed)
}

func (t *tab) sleep(d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-t.pipe.done:
		return errGone
	case <-t.ctx.Done():
		return context.Cause(t.ctx)
	}
}

// settle waits until the page has loaded, stopped asking for data and stopped changing.
func (t *tab) settle() error {
	start := time.Now()
	limit := settleTime
	if deadline, ok := t.ctx.Deadline(); ok {
		// Some time must be left to take the page.
		limit = min(limit, time.Until(deadline)*3/4)
	}
	var last look
	var steady, failures, stretched int
	height := viewportHeight
	for {
		now, err := t.look()
		switch {
		case err != nil && t.request.WaitFor != "" && errors.Is(err, errScript) && failures > 20:
			return fault.New(fault.BrowserFailed, "the browser does not understand wait_for")
		case err != nil && (errors.Is(err, errGone) || t.ctx.Err() != nil):
			return err
		case err != nil:
			// The page is moving on to another address, so there is nothing to look at yet.
			if failures++; failures > 50 {
				return err
			}
			steady = 0
		case now.like(last):
			steady++
		default:
			steady = 0
			last = now
		}
		waited := time.Since(start)
		if t.request.WaitFor != "" && !last.Found {
			if deadline, ok := t.ctx.Deadline(); ok && time.Until(deadline) < time.Second {
				return fault.New(fault.Timeout, "wait_for never appeared")
			}
		} else {
			running, since := t.quiet()
			calm := running == 0 || since > 1500*time.Millisecond
			// Pages that load slowly also make longer pauses.
			enough := 3 + min(int(waited/(2*time.Second)), 5)
			// Some pages never stop asking for something. If that has changed nothing for long, it will not.
			restless := !calm && last.Text >= 200
			loaded := last.Ready == "complete" || restless && steady >= 2*enough
			if want := min(now.Height, maxWindow); err == nil && loaded && stretched < 2 && want > height && waited < limit {
				stretched++
				height = want
				if err := t.stretch(height); err != nil {
					return err
				}
				steady = 0
			}
			if last.Text < 200 {
				// It is probably still working.
				enough = 10
			}
			if last.Ready == "complete" && calm && steady >= enough || restless && steady >= 3*enough || waited > limit {
				return nil
			}
		}
		if err := t.sleep(pollEvery); err != nil {
			return err
		}
	}
}

// stretch makes the window as high as the page, so that everything that waits for a reader to come by
// loads and fades in at once. First it goes to the end, because some pages only listen to that.
func (t *tab) stretch(height int) error {
	if err := t.evaluate(`window.scrollTo(0, doc("documentElement").scrollHeight); return 1`, new(int)); err != nil && t.ctx.Err() != nil {
		return err
	}
	return t.window(height)
}

func (t *tab) window(height int) error {
	return t.call("Emulation.setDeviceMetricsOverride", object{"width": viewportWidth, "height": height, "deviceScaleFactor": 1, "mobile": false}, nil)
}

// scroll goes to the end again and again, until nothing new appears.
func (t *tab) scroll() error {
	end := time.Now().Add(scrollTime)
	if deadline, ok := t.ctx.Deadline(); ok && time.Until(deadline)/2 < scrollTime {
		end = time.Now().Add(time.Until(deadline) / 2)
	}
	last, same := -1, 0
	for time.Now().Before(end) && same < 3 {
		var height int
		if err := t.evaluate(`const h = Math.floor(doc("documentElement").scrollHeight); window.scrollTo(0, h); return h`, &height); err != nil {
			return err
		}
		if height == last {
			same++
		} else {
			last, same = height, 0
		}
		if err := t.sleep(2 * pollEvery); err != nil {
			return err
		}
	}
	return nil
}

// markHidden sets page.HiddenMark on what visitors do not see, and returns a function that takes the
// marks off again. Only here is it known what the stylesheets hide. hiddenByStyle in internal/page does
// the same for a style attribute.
const markHidden = `const read = (type, name) => { const get = Object.getOwnPropertyDescriptor(type.prototype, name).get; return n => get.call(n) };
	const nodes = read(Node, "childNodes"), rootOf = read(Element, "shadowRoot"), type = read(Node, "nodeType"), name = read(Element, "localName");
	const body = doc("body"), marked = [], roots = [], frames = [], labels = [];
	// children are those that a visitor sees: the shadow root's, and in a slot what was given to it.
	const children = e => {
		const root = rootOf(e);
		if (root) { roots.push(root); return nodes(root) }
		const given = name(e) === "slot" ? HTMLSlotElement.prototype.assignedNodes.call(e) : [];
		return given.length ? given : nodes(e);
	};
	const addFrame = e => {
		const box = Element.prototype.getBoundingClientRect.call(e);
		if (box.width < 50 || box.height < 30 || box.right <= 0 || !Element.prototype.checkVisibility.call(e, {checkOpacity: true, checkVisibilityCSS: true})) return;
		Element.prototype.setAttribute.call(e, frameMark, frames.length);
		frames.push(e);
		labels.push(["id", "name", "title", "class"].map(n => Element.prototype.getAttribute.call(e, n) || "").join(" ").slice(0, 500));
	};
	const without = new Set(["script", "style", "noscript", "template", "svg", "iframe", "textarea", "select", "frame"]);
	const frame = new Set(["iframe", "frame"]);
	const waits = body && getComputedStyle(body).visibility === "hidden";
	const movesIn = s => s.pointerEvents !== "none" && (s.transform && s.transform !== "none" || s.translate && s.translate !== "none" ||
		s.filter && s.filter !== "none" || s.animationName && s.animationName !== "none" || s.willChange && s.willChange !== "auto" ||
		(s.transitionDuration || "").split(",").some(d => parseFloat(d) > 0));
	const clipped = /^(rect\([01](px)?[, ]+[01](px)?[, ]+[01](px)?[, ]+[01](px)?\)|inset\((50|100)%)/;
	const away = s => (s.position === "absolute" || s.position === "fixed") &&
		([s.left, s.top, s.right, s.bottom].some(v => parseFloat(v) <= -999) || clipped.test(s.clip) ||
			parseFloat(s.width) <= 1 && parseFloat(s.height) <= 1 && s.overflow !== "visible") ||
		parseFloat(s.textIndent) <= -999 || clipped.test(s.clipPath);
	// above says whether the element around is shown, because visibility and size are inherited.
	const visit = (e, above) => {
		const s = getComputedStyle(e);
		let mark = s.display === "none" || parseFloat(s.opacity) === 0 && !movesIn(s) ? "all" : away(s) ? "away" : "";
		const shown = (s.visibility !== "hidden" && s.visibility !== "collapse" || waits) && !(parseFloat(s.fontSize) <= 1);
		let text = false, seen = false;
		for (const c of children(e)) {
			if (type(c) === 3) text = text || c.data.trim() !== "";
			else if (type(c) === 1 && !without.has(name(c))) seen = visit(c, shown) || seen;
			else if (type(c) === 1 && frame.has(name(c))) addFrame(c);
		}
		if (!mark && !shown && (above || text)) mark = seen ? "text" : above ? "all" : "below";
		if (mark) marked.push([e, mark]);
		return mark ? mark === "text" : seen || text;
	};
	const unmark = () => { for (const [e] of marked) Element.prototype.removeAttribute.call(e, "` + page.HiddenMark + `");
		for (const e of frames) Element.prototype.removeAttribute.call(e, frameMark) };
	let done = false;
	try {
		if (body) for (const c of children(body)) if (type(c) === 1) {
			if (!without.has(name(c))) visit(c, true);
			else if (frame.has(name(c))) addFrame(c);
		}
		for (const [e, mark] of marked) Element.prototype.setAttribute.call(e, "` + page.HiddenMark + `", mark);
		done = true;
	} catch {}
`

// snapshot takes a document with its shadow roots and frames, as internal/page puts them together.
func (t *tab) snapshot(session, frame string, depth int) (*document, error) {
	// A page may guess the name of a mark and write some itself, so every snapshot has another.
	mark := "data-scrape-" + strings.ToLower(rand.Text())
	limit, _ := json.Marshal(t.request.MaxBytes)
	var d document
	world, err := t.evaluateIn(session, frame, `const frameMark = "`+mark+`";`+markHidden+`const e = doc("documentElement"), max = `+string(limit)+`;
		let h = "";
		if (e && roots.length) {
			const shell = Element.prototype.cloneNode.call(e, false).outerHTML, end = shell.lastIndexOf("</");
			h = shell.slice(0, end) + e.getHTML({shadowRoots: roots}) + shell.slice(end);
		} else if (e) h = e.outerHTML;
		unmark();
		self.scrapeFrames = frames;
		return {html: h.slice(0, max), marked: done, truncated: h.length > max, url: location.href, base: read(Node, "baseURI")(document), frames: labels,
			width: Math.floor(e ? e.scrollWidth : 0), height: Math.floor(e ? e.scrollHeight : 0)}`, &d)
	if err != nil {
		return nil, err
	}
	if int64(len(d.HTML)) > t.request.MaxBytes {
		// The browser counts characters, and we count bytes.
		d.HTML, d.Truncated = strings.ToValidUTF8(d.HTML[:t.request.MaxBytes], ""), true
	}
	if len(d.Frames) > 0 || strings.Contains(d.HTML, page.FrameMark) {
		t.fillFrames(&d, mark, session, frame, world, depth)
	}
	return &d, nil
}

func (t *tab) take() (*Response, error) {
	page, err := t.snapshot(t.session, t.targetID, 0)
	if err != nil {
		return nil, err
	}
	at, err := url.Parse(page.URL)
	if err != nil || (at.Scheme != "http" && at.Scheme != "https") {
		return nil, fault.New(fault.BrowserFailed, "the browser ended up on something that is not a web page")
	}
	resp := &Response{URL: at, HTML: page.HTML, Marked: page.Marked, Truncated: page.Truncated}
	if t.request.Screenshot {
		var shot struct {
			Data string `json:"data"`
		}
		clip := object{
			"x": 0, "y": 0, "scale": 1,
			"width":  min(max(page.Width, viewportWidth), 2*viewportWidth),
			"height": min(max(page.Height, viewportHeight), maxScreenshotHeight),
		}
		if err := t.call("Page.captureScreenshot", object{"format": "png", "captureBeyondViewport": true, "clip": clip}, &shot); err != nil {
			return nil, err
		}
		resp.Screenshot = shot.Data
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	resp.Status, resp.Header, resp.ContentType = t.status, t.header, t.mime
	return resp, nil
}
