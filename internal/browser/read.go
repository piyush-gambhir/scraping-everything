package browser

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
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
	// stuckTime is how long a page may keep us waiting for a look at it, and copyTime for a copy. After that
	// its scripts are stopped for good.
	stuckTime = 5 * time.Second
	copyTime  = 10 * time.Second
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
	// NoFrames leaves out what is in frames. They are only loaded for a screenshot.
	NoFrames bool
	// Had is how much text a plain read of this page had, if that looked unfinished. While the browser shows no more, it has
	// more patience.
	Had int
	// OnNavigate may refuse an address that the page goes on to, by returning an error.
	OnNavigate func(ctx context.Context, to *url.URL) error
	// OnFrame is the same for the address of a frame of another site. It may wait for that site's turn.
	OnFrame func(ctx context.Context, to *url.URL) error
}

// Response is the page as the browser shows it.
type Response struct {
	URL         *url.URL
	Status      int
	Header      http.Header
	ContentType string
	HTML        string
	// Mark is what the marks in HTML start with. It is empty if the browser could not write any.
	Mark page.Mark
	// Warnings are about what is in HTML, or is not.
	Warnings []page.Warning
	// Screenshot is a PNG in base64.
	Screenshot string
	Truncated  bool
	// Partial is true when something is missing or uncertain that may be there the next time.
	Partial bool
	// Stuck is true when the page's scripts had to be stopped.
	Stuck bool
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
	limit := p.pageTime
	if r.Scroll || r.WaitFor != "" {
		limit = max(limit, longTime)
	}
	ctx, stop := context.WithTimeout(ctx, limit)
	defer stop()

	way := p.proxy.Open(ctx, r.Route, maxTraffic)
	defer way.Close()

	t := &tab{pipe: b.pipe, request: r, way: way, ctx: ctx, mark: page.Mark("m" + strings.ToLower(rand.Text())), crash: cancel, at: r.URL, loading: map[string]asking{}, apart: map[string]*apart{}}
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
	resp.Partial = resp.Partial || way.Full()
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
	frames                       frameCount
	mark                         page.Mark
	// stuck is true when the page's scripts had to be stopped, and cut when it did not come to rest in time.
	stuck, cut bool
	// shown is how much text the page had when it came to rest.
	shown int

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
	loading   map[string]asking
	apart     map[string]*apart // frames in processes of their own, by session
	owners    owners
	asked     asked
	changed   time.Time // when a request last started or ended
	// lost counts the scripts and data that did not come, and lostOwn the data of the page's own site among them.
	lost, lostOwn int
}

// asking is a request that has no answer yet.
type asking struct {
	since time.Time
	frame string // for a document request in a child frame
	data  bool   // that can change what the page says
	page  bool   // for the page itself, and not in a frame
	own   bool   // data of the page's own site
	// wanted is true for a request whose answer the page needs, and false for one that tells something.
	wanted bool
}

// reports are paths that a page tells its counters. Their answers change nothing in it.
var reports = regexp.MustCompile(`(?i)(^|[/._-])(track(ing|er)?|analytics|collect|beacon|pixel|metrics|telemetry|rum|logs?|stats|events?)([/._-]|$)`)

// longRequest is how long a request may stay open before nobody waits for it any more.
const longRequest = 1500 * time.Millisecond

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
			URL    string `json:"url"`
			Method string `json:"method"`
		} `json:"request"`
		Response struct {
			URL      string            `json:"url"`
			Status   int               `json:"status"`
			Headers  map[string]string `json:"headers"`
			MimeType string            `json:"mimeType"`
		} `json:"response"`
		ErrorText     string `json:"errorText"`
		BlockedReason string `json:"blockedReason"`
		Canceled      bool   `json:"canceled"`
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
	case "Page.frameAttached":
		var made struct{ FrameID, ParentFrameID string }
		if json.Unmarshal(params, &made) == nil {
			t.mu.Lock()
			t.owners.add(made.FrameID, made.ParentFrameID)
			t.mu.Unlock()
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
			t.changed = time.Now()
			r := asking{since: t.changed, data: slices.Contains([]string{"XHR", "Fetch", "Script", "Document"}, e.Type)}
			r.page = session == t.session && (e.FrameID == t.targetID || e.FrameID == "")
			r.own = (e.Type == "XHR" || e.Type == "Fetch") && page.SameSite(t.at, u)
			// What a page only reports is no loss to it.
			asks := e.Request.Method == "" || e.Request.Method == http.MethodGet || strings.Contains(strings.ToLower(u.Path), "graphql")
			r.wanted = r.data && asks && !reports.MatchString(u.Path)
			if e.Type == "Document" && e.FrameID != t.targetID {
				r.frame = e.FrameID
				delete(t.asked.failed, e.FrameID)
			}
			t.loading[id] = r
		}
	case "Network.loadingFinished", "Network.loadingFailed":
		if r, ok := t.loading[id]; ok {
			// What the browser or the site has forbidden, will be forbidden the next time too.
			again := !e.Canceled && e.BlockedReason == "" && !strings.HasPrefix(e.ErrorText, "net::ERR_BLOCKED_BY_")
			if method == "Network.loadingFailed" && again && r.frame != "" && len(t.asked.failed) < maxOwners {
				if t.asked.failed == nil {
					t.asked.failed = map[string]bool{}
				}
				t.asked.failed[r.frame] = true
			}
			if method == "Network.loadingFailed" && again {
				t.lose(r)
			}
			delete(t.loading, id)
			t.changed = time.Now()
		}
	case "Network.responseReceived":
		if e.Type != "Document" || e.FrameID != t.targetID {
			if e.Response.Status == http.StatusTooManyRequests || e.Response.Status >= 500 {
				t.lose(t.loading[id])
			}
			return
		}
		t.status, t.mime, t.header = e.Response.Status, e.Response.MimeType, http.Header{}
		for name, value := range e.Response.Headers {
			t.header.Set(name, value)
		}
	}
}

// lose counts a request that did not bring what the page had asked for.
func (t *tab) lose(r asking) {
	if r.wanted && r.page && r.frame == "" {
		t.lost++
		if r.own {
			t.lostOwn++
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
	if err != nil || !t.wants(u, e.ResourceType) || inner && !t.request.Screenshot && (t.request.NoFrames || !page.OwnFrame(t.current(), u, "")) {
		t.pipe.send(session, "Fetch.failRequest", object{"requestId": e.RequestID, "errorReason": "BlockedByClient"}, nil)
		return
	}
	t.mu.Lock()
	own := fetch.SameOrigin(u, t.request.URL)
	byOwn := t.owners.own(e.FrameID, t.targetID)
	if e.ResourceType == "Document" && !own {
		t.owners.leave(e.FrameID, t.targetID)
	}
	t.mu.Unlock()
	proceed := func() {
		answer := object{"requestId": e.RequestID}
		if len(t.request.Headers) > 0 {
			answer["headers"] = t.headersFor(own && byOwn, e.Request.Headers)
		}
		t.pipe.send(session, "Fetch.continueRequest", answer, nil)
	}
	if inner && u.Host != "" && t.request.OnFrame != nil && !page.SameSite(t.current(), u) {
		if !t.askForFrame(e.FrameID, page.Site(u)) {
			t.pipe.send(session, "Fetch.failRequest", object{"requestId": e.RequestID, "errorReason": "AccessDenied"}, nil)
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(t.ctx, frameWait)
			defer cancel()
			err := t.request.OnFrame(ctx, u)
			t.answerForFrame(e.FrameID, err)
			if err != nil {
				t.pipe.send(session, "Fetch.failRequest", object{"requestId": e.RequestID, "errorReason": "AccessDenied"}, nil)
				return
			}
			proceed()
		}()
		return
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

// headersFor adds the caller's headers to a request of the page's own origin to itself. It takes them out of any
// other, because the browser repeats them when it follows a redirect.
func (t *tab) headersFor(own bool, headers map[string]string) []object {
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
	return t.unstuck(stuckTime, func(ctx context.Context) error {
		_, err := t.evaluateIn(ctx, t.session, t.targetID, body, result)
		return err
	})
}

// unstuck does something with the page. A script that never ends would keep us waiting, also one in a frame, because
// some browsers run them all in one process. So if there is no answer in time, the scripts are stopped, and
// we ask again.
func (t *tab) unstuck(limit time.Duration, do func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(t.ctx, limit)
	defer cancel()
	err := do(ctx)
	if err == nil || ctx.Err() == nil || t.ctx.Err() != nil || t.stuck {
		return err
	}
	t.stuck = true
	t.pipe.send(t.session, "Runtime.terminateExecution", object{}, nil)
	t.pipe.send(t.session, "Emulation.setScriptExecutionDisabled", object{"value": true}, nil)
	return do(t.ctx)
}

// evaluateIn does it in a frame of the page, and returns the number of our world there.
func (t *tab) evaluateIn(ctx context.Context, session, frame, body string, result any) (world int, err error) {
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
			if err := t.pipe.call(ctx, session, "Page.createIsolatedWorld", object{"frameId": frame, "worldName": "scrape"}, &made); err != nil {
				return err
			}
			world = made.ExecutionContextID
			if main {
				t.setWorld(world)
			}
		}
		return t.pipe.call(ctx, session, "Runtime.evaluate", object{"expression": "(() => {" + lookup + body + "})()", "returnByValue": true, "contextId": world}, &out)
	}
	err = run()
	if err != nil && main && ctx.Err() == nil {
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

// waitsForData reports whether the page has asked for data that is taking long.
func (t *tab) waitsForData() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.loading {
		if r.data && time.Since(r.since) >= longRequest {
			return true
		}
	}
	return false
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
			if deadline, ok := t.ctx.Deadline(); ok && time.Until(deadline) < time.Second || t.stuck {
				return fault.New(fault.Timeout, "wait_for never appeared")
			}
		} else {
			running, since := t.quiet()
			calm := t.framesAsked() == 0 && (running == 0 || since > longRequest)
			// Pages that load slowly also make longer pauses.
			enough := 3 + min(int(waited/(2*time.Second)), 5)
			// Some pages never stop asking for something. If that has changed nothing for long, it will not.
			restless := !calm && last.Text >= 200 && t.framesAsked() == 0
			loaded := last.Ready == "complete" || restless && steady >= 2*enough
			if want := min(now.Height, maxWindow); err == nil && loaded && stretched < 2 && want > height && waited < limit {
				stretched++
				height = want
				if err := t.stretch(height); err != nil {
					return err
				}
				steady = 0
			}
			still := 3 * enough // for a page that never stops asking
			if last.Text < 200 {
				// It is probably still working.
				enough, still = 10, 30
			} else if t.nothingNew(last.Text) {
				enough, still = max(enough, 10), max(still, 10)
			}
			if t.stuck || last.Ready == "complete" && calm && steady >= enough || restless && steady >= still || waited > limit {
				t.cut, t.shown = waited > limit, last.Text
				return nil
			}
		}
		if err := t.sleep(pollEvery); err != nil {
			return err
		}
	}
}

// nothingNew reports whether the page shows no more than the plain read had.
func (t *tab) nothingNew(length int) bool { return t.request.Had > 0 && length*10 <= t.request.Had*11 }

// stretch makes the window as high as the page, so that everything that waits for a reader to come by
// loads and fades in at once. First it goes to the end, because some pages only listen to that.
func (t *tab) stretch(height int) error {
	if err := t.evaluate(`window.scrollTo(0, doc("documentElement").scrollHeight); return 1`, new(int)); err != nil && t.ctx.Err() != nil {
		return err
	}
	return t.window(height)
}

func (t *tab) window(height int) error {
	// scale is how large the page is drawn. The page itself cannot tell. In full size, the picture of a long page takes
	// 100 MB and much of the time, and without a screenshot nobody sees it.
	scale := 0.1
	if t.request.Screenshot {
		scale = 1
	}
	return t.unstuck(stuckTime, func(ctx context.Context) error {
		return t.pipe.call(ctx, t.session, "Emulation.setDeviceMetricsOverride", object{"width": viewportWidth, "height": height, "deviceScaleFactor": 1, "mobile": false, "scale": scale}, nil)
	})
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

// findHidden works out what visitors do not see. Only here is it known what the stylesheets hide.
// hiddenByStyle in internal/page does the same for a style attribute. It fills in marks, by element, roots, by
// the element that has the shadow root, and frames, and it changes nothing in the page. It is only changed by a test.
var findHidden = `const read = (type, name) => { const get = Object.getOwnPropertyDescriptor(type.prototype, name).get; return n => get.call(n) };
	const nodes = read(Node, "childNodes"), rootOf = read(Element, "shadowRoot"), type = read(Node, "nodeType"), name = read(Element, "localName");
	const space = e => read(Element, "namespaceURI")(e) || "", isHTML = e => space(e) === "http://www.w3.org/1999/xhtml", attribute = (e, n) => Element.prototype.getAttribute.call(e, n) || "";
	const body = doc("body"), marks = new Map(), roots = new Map(), frames = [], labels = [];
	// children are those that a visitor sees: the shadow root's, and in a slot what was given to it.
	const children = e => {
		const root = rootOf(e);
		if (root) { roots.set(e, root); return nodes(root) }
		const given = name(e) === "slot" && isHTML(e) ? HTMLSlotElement.prototype.assignedNodes.call(e) : [];
		return given.length ? given : nodes(e);
	};
	const addFrame = e => {
		if (noFrames) return;
		const box = Element.prototype.getBoundingClientRect.call(e);
		if (box.width < 50 || box.height < 30 || box.right <= 0 || !Element.prototype.checkVisibility.call(e, {checkOpacity: true, checkVisibilityCSS: true})) return;
		if (frames.length >= frameLimit) { framesCut = true; return }
		frames.push(e);
		labels.push(["id", "name", "title", "class"].map(n => attribute(e, n)).join(" ").slice(0, 500));
	};
	const without = new Set(["script", "style", "noscript", "template", "svg", "iframe", "textarea", "select", "frame", "progress", "meter"]);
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
	const noBox = /^(inline$|contents|table|ruby)/;
	// flat has no height or no width, and cuts off what is in it.
	const flat = s => (s.overflowX !== "visible" || s.overflowY !== "visible") && !noBox.test(s.display) && (
		s.overflowY !== "visible" && parseFloat(s.height) + (s.boxSizing === "border-box" ? 0 : parseFloat(s.paddingTop) + parseFloat(s.paddingBottom)) <= 1 ||
		s.overflowX !== "visible" && parseFloat(s.width) + (s.boxSizing === "border-box" ? 0 : parseFloat(s.paddingLeft) + parseFloat(s.paddingRight)) <= 1);
	const shrunk = s => {
		if (noBox.test(s.display)) return false;
		if (/(^| )0( |$)/.test(s.scale || "")) return true;
		if (!s.transform || s.transform === "none") return false;
		const v = s.transform.slice(s.transform.indexOf("(") + 1).split(",").map(parseFloat);
		return Math.abs(v.length > 6 ? v[0] * v[5] - v[1] * v[4] : v[0] * v[3] - v[1] * v[2]) < 1e-6;
	};
	// Blood Browser hides the content of closed details in this way, and says so. Chromium does it out of sight.
	const folded = (e, p = read(Node, "parentNode")(e)) => blood && name(e) !== "summary" && p && type(p) === 1 && name(p) === "details" && !Element.prototype.hasAttribute.call(p, "open");
	const off = (e, s) => s.display === "none" || parseFloat(s.opacity) === 0 && !movesIn(s) || shrunk(s) ||
		s.contentVisibility === "hidden" && attribute(e, "hidden").toLowerCase() !== "until-found" && !folded(e);
	// above says whether the element around is shown, because visibility and size are inherited.
	const visit = (e, above) => {
		const s = getComputedStyle(e);
		let mark = off(e, s) ? "all" : away(s) ? "away" : flat(s) ? "flat" : "";
		const shown = (s.visibility !== "hidden" && s.visibility !== "collapse" || waits) && !(parseFloat(s.fontSize) <= 1);
		let text = false, seen = false;
		for (const c of children(e)) {
			if (type(c) === 3) text = text || c.data.trim() !== "";
			else if (type(c) === 1) seen = enter(c, shown) || seen;
		}
		if (!mark && !shown && (above || text)) mark = seen ? "text" : above ? "all" : "below";
		if (mark) marks.set(e, mark);
		return mark ? mark === "text" : seen || text;
	};
	const enter = (e, above) => {
		if (frame.has(name(e))) addFrame(e);
		else if (space(e).endsWith("/svg") && name(e) !== "svg") marks.set(e, "all"); // a part of a drawing, outside of one
		else if (!without.has(name(e))) return visit(e, above);
		return false;
	};
	// Many pages hide the body itself until their scripts have run. In a frame, it is one more thing to hide. Its size says
	// nothing, because a body that cuts off what is in it does so at the edge of the window.
	if (body && self !== top && off(body, getComputedStyle(body))) marks.set(body, "all");
	else if (body) for (const c of children(body)) if (type(c) === 1) enter(c, true);
`

// copyPage writes what findHidden found into a copy of the page, with names that start with mark, and returns the
// copy as HTML. The copy is in a document of its own, where nothing runs, and the page does not know of it.
const copyPage = `const made = DOMImplementation.prototype.createHTMLDocument.call(doc("implementation"), "");
	const set = (e, n, v) => Element.prototype.setAttribute.call(e, mark + n, v), text = read(Node, "textContent"), inside = read(HTMLTemplateElement, "content");
	const first = read(Element, "firstElementChild"), all = (n, what) => (type(n) === 1 ? Element : DocumentFragment).prototype.querySelectorAll.call(n, what);
	// instead puts an element with another name in the place of one.
	const instead = (e, n) => { const other = made.createElement(n); for (const c of [...nodes(e)]) other.append(c); Element.prototype.replaceWith.call(e, other); return other };
	// settle makes sure that the HTML of a copy, read tag by tag, is that copy.
	const settle = root => {
		const others = made.createTreeWalker(root, NodeFilter.SHOW_COMMENT | NodeFilter.SHOW_PROCESSING_INSTRUCTION), gone = [];
		while (others.nextNode()) {
			const n = others.currentNode;
			if (type(n) === 7) gone.push(n);
			else if (n.data.includes(">")) n.data = n.data.replaceAll(">", "");
		}
		for (const n of gone) n.remove();
		for (const e of all(root, "template")) if (isHTML(e)) settle(inside(e));
		// Elements that are written without an end.
		for (const e of all(root, "area,base,basefont,bgsound,br,col,embed,frame,hr,img,input,keygen,link,meta,param,source,track,wbr")) if (!isHTML(e)) e.remove();
		// The text in these is written as it is, so it could end them.
		for (const e of all(root, "script,style,xmp,iframe,noembed,noframes,noscript,plaintext,textarea,title")) {
			let t = text(e);
			if (name(e) === "noscript" && isHTML(e)) {
				if (!t.includes("<")) continue;
				e.innerHTML = t; // scripts are off in the copy, so these are elements there
				settle(e);
				if (/<\/noscript/i.test(e.innerHTML)) e.textContent = "";
				continue;
			}
			if (first(e) || t.includes("</") || t.includes("<!--")) {
				if (t.includes("<!--")) t = t.replace(/<(?=script)/gi, "< ");
				e.textContent = t.replace(/<\/(?=[a-z])/gi, "<\\/");
			}
			if (name(e) === "plaintext") instead(e, "pre");
		}
		return root;
	};
	const write = (from, to) => {
		const theirs = all(from, "*"), ours = all(to, "*");
		if (theirs.length !== ours.length) throw new Error("not a copy");
		for (let i = 0; i < ours.length; i++) {
			const e = theirs[i], hidden = marks.get(e), root = roots.get(e);
			let c = ours[i];
			// Only a name that starts with a letter is one in HTML.
			if (!/^[a-z]/i.test(read(Element, "tagName")(c))) c = instead(c, "div");
			if (hidden) set(c, "-hidden", hidden);
			if (numbers.has(e)) {
				Element.prototype.removeAttribute.call(c, "srcdoc");
				set(c, "-frame", numbers.get(e));
			}
			if (!root) continue;
			const shadow = made.createElement("template");
			shadow.setAttribute("shadowrootmode", "open");
			set(shadow, "-root", "");
			for (const n of nodes(root)) shadow.content.append(made.importNode(n, true));
			const slots = all(shadow.content, "slot"); // write may move some of them
			write(root, shadow.content);
			if (root.slotAssignment === "manual") {
				// Put each assignment in the copied slot as its fallback, in the order the browser gives it.
				const light = nodes(c), parts = new Map([...nodes(e)].map((n, i) => [n, light[i]]));
				c.replaceChildren();
				all(root, "slot").forEach((slot, i) => {
					if (!isHTML(slot)) return;
					const given = HTMLSlotElement.prototype.assignedNodes.call(slot);
					if (given.length) slots[i].replaceChildren();
					for (const n of given) slots[i].append(parts.get(n));
				});
			}
			c.prepend(shadow);
		}
		return settle(to);
	};
	const numbers = new Map(frames.map((e, i) => [e, i]));
	const copied = e => read(Element, "outerHTML")(write(e, made.importNode(e, true)));
`

// snapshot takes a document with its shadow roots and frames, as internal/page puts them together.
func (t *tab) snapshot(ctx context.Context, session, frame string) (*document, error) {
	limit, _ := json.Marshal(t.request.MaxBytes)
	var d document
	world, err := t.evaluateIn(ctx, session, frame, `const mark = "`+string(t.mark)+`", e = doc("documentElement"), max = `+string(limit)+`;
		const blood = `+strconv.FormatBool(t.request.Engine.Name == "blood")+`, noFrames = `+strconv.FormatBool(t.request.NoFrames)+`, frameLimit = `+strconv.Itoa(maxFrames-t.frames.marked)+`;
		let h = "", marked = false, seen = [], names = [], framesCut = false;
		try {
			`+findHidden+copyPage+`
			if (e) h = copied(e);
			seen = frames; names = labels; marked = true;
		} catch { if (e) h = Object.getOwnPropertyDescriptor(Element.prototype, "outerHTML").get.call(e) }
		self.scrapeFrames = seen;
		return {html: h.slice(0, max), marked, truncated: framesCut || h.length > max, url: location.href, base: Object.getOwnPropertyDescriptor(Node.prototype, "baseURI").get.call(document),
			frames: names, width: Math.floor(e ? e.scrollWidth : 0), height: Math.floor(e ? e.scrollHeight : 0)}`, &d)
	if err != nil {
		return nil, err
	}
	if int64(len(d.HTML)) > t.request.MaxBytes {
		// The browser counts characters, and we count bytes.
		d.HTML, d.Truncated = strings.ToValidUTF8(d.HTML[:t.request.MaxBytes], ""), true
	}
	t.frames.marked += len(d.Frames)
	d.world = world
	return &d, nil
}

func (t *tab) take() (*Response, error) {
	t.mu.Lock()
	lost := t.lostOwn > 0 || t.lost > 0 && t.nothingNew(t.shown)
	t.mu.Unlock()
	unfinished := t.cut || t.waitsForData() || lost
	var d *document
	err := t.unstuck(copyTime, func(ctx context.Context) (err error) {
		d, err = t.snapshot(ctx, t.session, t.targetID)
		return err
	})
	if err != nil {
		return nil, err
	}
	at, err := url.Parse(d.URL)
	if err != nil || (at.Scheme != "http" && at.Scheme != "https") {
		return nil, fault.New(fault.BrowserFailed, "the browser ended up on something that is not a web page")
	}
	resp := &Response{URL: at, Stuck: t.stuck}
	ctx, cancel := context.WithTimeout(t.ctx, framesTime)
	defer cancel()
	t.fillFrames(ctx, d, t.session, t.targetID, 0)
	if unfinished || t.stuck {
		resp.Warnings = append(resp.Warnings, page.Warning{Code: page.PageUnfinished, Message: "the page was still loading when it was taken, or did not get what it asked for, so something may be missing. Use wait_for or expect for what has to be there"})
	}
	if t.frames.out > 0 {
		resp.Warnings = append(resp.Warnings, page.Warning{Code: page.FramesLeftOut, Message: "frames of other sites were left out, because their robots.txt does not allow them, there were too many, or their turn did not come in time", Count: t.frames.out})
	}
	resp.HTML, resp.Truncated = d.HTML, d.Truncated
	late := !t.request.NoFrames && t.framesLate()
	resp.Partial = unfinished || t.stuck || !d.Marked || t.frames.lost || ctx.Err() != nil || late
	if t.frames.lost || ctx.Err() != nil || late && t.frames.out == 0 {
		// Nothing else says so, for example about a frame that nobody sees and whose site could not be asked.
		resp.Truncated = true
	}
	if d.Marked {
		resp.Mark = t.mark
	} else {
		resp.Warnings = append(resp.Warnings, page.Warning{Code: page.HiddenTextUnchecked, Message: "the browser could not work out what visitors do not see, so the content may hold such text"})
	}
	if t.request.Screenshot {
		var shot struct {
			Data string `json:"data"`
		}
		clip := object{
			"x": 0, "y": 0, "scale": 1,
			"width":  min(max(d.Width, viewportWidth), 2*viewportWidth),
			"height": min(max(d.Height, viewportHeight), maxScreenshotHeight),
		}
		if err := t.unstuck(copyTime, func(ctx context.Context) error {
			return t.pipe.call(ctx, t.session, "Page.captureScreenshot", object{"format": "png", "captureBeyondViewport": true, "clip": clip}, &shot)
		}); err != nil {
			return nil, err
		}
		resp.Screenshot = shot.Data
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	resp.Status, resp.Header, resp.ContentType = t.status, t.header, t.mime
	return resp, nil
}
