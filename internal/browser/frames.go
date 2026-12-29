package browser

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

const (
	// maxFrames is how many frames of one page are looked at. Every one costs a few milliseconds.
	maxFrames = page.MaxFrames
	// frameTime is how long one of them may take, and framesTime all together. Nearly all of them are there at
	// once, but one with a script that never ends does not answer.
	frameTime  = 2 * time.Second
	framesTime = 6 * time.Second
	// maxFramesOfSite is how many frames of one other site are loaded, and maxRequestsOfSite how many pages they
	// may ask it for, redirects included.
	maxFramesOfSite   = 5
	maxRequestsOfSite = 3 * maxFramesOfSite
	// frameWait is how long a frame of another site may take to get its turn there.
	frameWait = 5 * time.Second
)

// maxOwners bounds the frames that are remembered. A page can make them without an end.
const maxOwners = 10_000

// owners knows which frames only ever had pages of the origin that the read is for. Once a frame has gone to
// another one, it counts as a stranger's for good, also when it is empty again: whoever was there may have
// left it like that, and can write into it from another frame.
type owners struct {
	parent map[string]string
	left   map[string]bool
}

func (o *owners) add(frame, parent string) {
	if o.parent == nil {
		o.parent = map[string]string{}
	}
	if len(o.parent) < maxOwners {
		o.parent[frame] = parent
	}
}

// leave is for a frame that asks for a page of another origin.
func (o *owners) leave(frame, page string) {
	if o.left == nil {
		o.left = map[string]bool{}
	}
	if _, ok := o.parent[frame]; ok || frame == page {
		o.left[frame] = true // the others are strangers anyway
	}
}

// own reports whether a frame, and every frame around it up to the page itself, is of the origin.
func (o *owners) own(frame, page string) bool {
	for range 100 {
		if o.left[frame] {
			return false
		}
		if frame == page {
			return true
		}
		parent, ok := o.parent[frame]
		if !ok {
			return false
		}
		frame = parent
	}
	return false
}

// frameCount is what we know of the frames of a page while we take them.
type frameCount struct {
	taken, marked int
	// stuck are the hosts whose frames did not answer. The others of the same host will not either.
	stuck map[string]bool
	// out is how many a visitor sees and we did not read, because we may not.
	out int
	// lost is true when one is missing that may be there the next time.
	lost bool
}

// asked is what became of the frames of other sites, by their ids. The mutex of the tab guards it.
type asked struct {
	refused map[string]bool // also those that still wait
	failed  map[string]bool // those that may come the next time. Not every browser says in the tree that one has failed
	sites   map[string]*askedSite
	loaded  int
	waiting int
	late    bool // one did not get its turn, or its site could not be asked
}

type askedSite struct {
	frames   map[string]bool
	requests int
}

// askForFrame notes that a frame wants a page of another site. It is false if there were too many of them.
func (t *tab) askForFrame(frame, site string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	a := &t.asked
	if a.refused == nil {
		a.refused, a.sites = map[string]bool{}, map[string]*askedSite{}
	}
	if len(a.refused) < maxOwners {
		a.refused[frame] = true
	}
	s := a.sites[site]
	if s == nil {
		s = &askedSite{frames: map[string]bool{}}
	}
	if s.requests == maxRequestsOfSite || !s.frames[frame] && (a.loaded == maxFrames || len(s.frames) == maxFramesOfSite) {
		return false
	}
	if !s.frames[frame] {
		s.frames[frame] = true
		a.loaded++
	}
	a.sites[site] = s
	s.requests++
	a.waiting++
	return true
}

func (t *tab) answerForFrame(frame string, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.asked.waiting--
	t.changed = time.Now()
	if err == nil {
		delete(t.asked.refused, frame)
		return
	}
	// The next time, it will still not be allowed, and a name that does not exist will hardly do so.
	dns, _ := errors.AsType[*net.DNSError](err)
	code := fault.From(err, fault.Internal).Code
	if code != fault.RobotsDisallowed && code != fault.AddressNotAllowed && !(dns != nil && dns.IsNotFound) {
		t.asked.late = true
	}
}

// framesLate reports whether a frame is missing that may be there the next time.
func (t *tab) framesLate() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.asked.late || t.asked.waiting > 0
}

// framesAsked is how many frames wait for their turn.
func (t *tab) framesAsked() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.asked.waiting
}

func (t *tab) refusedFrame(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.asked.refused[id]
}

// counters are the hosts of scripts that only watch visitors, show adverts or open a chat. A page reads the
// same without them, as every visitor with a content blocker knows. Tools that hold the page back until they
// are there, for consent or for experiments, are not among them.
var counters = regexp.MustCompile(`(?i)(^|\.)(google-analytics\.com|googletagmanager\.com|googleadservices\.com|googlesyndication\.com|doubleclick\.net|adservice\.google\.[a-z.]+` +
	`|connect\.facebook\.net|hotjar\.(com|io)|clarity\.ms|bat\.bing\.com|analytics\.tiktok\.com|sc-static\.net|ct\.pinterest\.com|s\.pinimg\.com|snap\.licdn\.com|px\.ads\.linkedin\.com|static\.ads-twitter\.com|analytics\.twitter\.com` +
	`|cdn\.segment\.com|api\.segment\.io|mixpanel\.com|mxpnl\.com|amplitude\.com|fullstory\.com|heapanalytics\.com|mouseflow\.com|crazyegg\.com|luckyorange\.com|inspectlet\.com|logrocket\.(com|io)|lr-ingest\.io` +
	`|quantserve\.com|scorecardresearch\.com|chartbeat\.(com|net)|parsely\.com|criteo\.(com|net)|taboola\.com|outbrain\.com|amazon-adsystem\.com|adnxs\.com|rubiconproject\.com|pubmatic\.com` +
	`|nr-data\.net|js-agent\.newrelic\.com|browser-intake-datadoghq\.(com|eu)|ingest\.(us\.|de\.)?sentry\.io|bugsnag\.com|cloudflareinsights\.com` +
	`|widget\.intercom\.io|js\.intercomcdn\.com|js\.driftt\.com|embed\.tawk\.to|client\.crisp\.chat|static\.zdassets\.com|code\.tidio\.co|cdn\.livechatinc\.com|static\.olark\.com)$`)

// document is one HTML document as the browser shows it.
type document struct {
	HTML      string `json:"html"`
	Marked    bool   `json:"marked"`
	URL       string `json:"url"`
	Base      string `json:"base"`
	Truncated bool   `json:"truncated"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	// Frames are the names of the frames that a visitor sees. Each has a mark with its number.
	Frames []string `json:"frames"`
	// world is where the frames themselves are kept.
	world int
}

// child is a frame in another one. If the browser runs it in a process of its own, it has a session too.
type child struct {
	id, session string
	url         string
	// gone is true when there is an error of the browser in its place, and failed when its page may come the next time.
	gone, failed bool
}

// children lists the frames directly in a frame.
func (t *tab) children(ctx context.Context, session, frame string) ([]child, error) {
	type node struct {
		Frame struct {
			ID, URL, UnreachableURL string
		}
		ChildFrames []node
	}
	var tree struct{ FrameTree node }
	if err := t.pipe.call(ctx, session, "Page.getFrameTree", object{}, &tree); err != nil {
		return nil, err
	}
	var list []child
	var find func(n node)
	find = func(n node) {
		for _, c := range n.ChildFrames {
			if n.Frame.ID == frame {
				url := c.Frame.URL
				if c.Frame.UnreachableURL != "" {
					url = c.Frame.UnreachableURL
				}
				list = append(list, child{id: c.Frame.ID, session: session, url: url, gone: c.Frame.UnreachableURL != ""})
			} else {
				find(c)
			}
		}
	}
	find(tree.FrameTree)
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, a := range t.apart {
		if a.parent == frame {
			list = append(list, child{id: a.frame, session: id, url: a.url})
		}
	}
	for i, c := range list {
		list[i].failed = t.asked.failed[c.id]
	}
	return list, nil
}

// fillFrames writes the pages in the frames of a document into its HTML, as far as they fit.
func (t *tab) fillFrames(ctx context.Context, d *document, session, frame string, depth int) {
	if len(d.Frames) == 0 {
		return
	}
	marked := func(i int) string { return " " + t.mark.Frame() + `="` + strconv.Itoa(i) + `"` }
	if depth < page.MaxFrameDepth {
		at, _ := url.Parse(d.URL)
		children, err := t.children(ctx, session, frame)
		if err != nil || len(children) < len(d.Frames) {
			d.Truncated, t.frames.lost = true, true
		}
		for _, c := range children {
			u, err := url.Parse(c.url)
			if err != nil || at == nil || !page.OwnFrame(at, u, "") {
				continue
			}
			if t.frames.taken++; t.frames.taken > maxFrames || ctx.Err() != nil {
				d.Truncated = true
				break
			}
			i, err := t.number(ctx, session, c.id, d.world)
			if err != nil {
				d.Truncated, t.frames.lost = true, true
				continue
			}
			if i < 0 || i >= len(d.Frames) || !page.OwnFrame(at, u, d.Frames[i]) {
				continue // a visitor does not see it
			}
			if t.refusedFrame(c.id) {
				t.frames.out++
				continue
			}
			if c.failed {
				d.Truncated, t.frames.lost = true, true
				continue
			}
			if c.gone {
				continue // a visitor sees no page there either
			}
			inner, err := t.frame(ctx, c, u.Host)
			if err != nil {
				d.Truncated, t.frames.lost = true, true
				continue // or it has just gone, or crashed
			}
			t.fillFrames(ctx, inner, c.session, c.id, depth+1)
			if !inner.Marked {
				d.Truncated, t.frames.lost = true, true // nobody knows what is hidden in it
				continue
			}
			d.Truncated = d.Truncated || inner.Truncated
			text := ` ` + t.mark.Frame() + `="` + escape.Replace(`<base href="`+escape.Replace(inner.Base)+`">`+inner.HTML) + `"`
			if int64(len(d.HTML)+len(text)) > t.request.MaxBytes {
				d.Truncated = true
				continue
			}
			d.HTML = strings.Replace(d.HTML, marked(i), text, 1)
		}
	}
	d.Truncated = d.Truncated || ctx.Err() != nil
	for i := range d.Frames {
		d.HTML = strings.Replace(d.HTML, marked(i), "", 1)
	}
}

var escape = strings.NewReplacer("&", "&amp;", `"`, "&quot;")

// frame takes the page in a frame.
func (t *tab) frame(ctx context.Context, c child, host string) (*document, error) {
	if t.frames.stuck[host] {
		return nil, context.DeadlineExceeded
	}
	ctx, cancel := context.WithTimeout(ctx, frameTime)
	defer cancel()
	d, err := t.snapshot(ctx, c.session, c.id)
	if errors.Is(err, context.DeadlineExceeded) {
		if t.frames.stuck == nil {
			t.frames.stuck = map[string]bool{}
		}
		t.frames.stuck[host] = true
	}
	return d, err
}

// number returns which of the marked frames in a document holds this frame, or -1.
func (t *tab) number(ctx context.Context, session, frame string, world int) (int, error) {
	var owner struct{ BackendNodeID int }
	var node struct{ Object struct{ ObjectID string } }
	var out struct{ Result struct{ Value *int } }
	if err := t.pipe.call(ctx, session, "DOM.getFrameOwner", object{"frameId": frame}, &owner); err != nil {
		return -1, err
	}
	if err := t.pipe.call(ctx, session, "DOM.resolveNode", object{"backendNodeId": owner.BackendNodeID, "executionContextId": world}, &node); err != nil {
		return -1, err
	}
	if err := t.pipe.call(ctx, session, "Runtime.callFunctionOn", object{
		"objectId": node.Object.ObjectID, "returnByValue": true, "functionDeclaration": "function() { return self.scrapeFrames.indexOf(this) }",
	}, &out); err != nil {
		return -1, err
	}
	if out.Result.Value == nil {
		return -1, errScript
	}
	return *out.Result.Value, nil
}

// apart is a frame that runs in a process of its own.
type apart struct{ frame, parent, url string }

// attached is called when the browser puts a frame into a process of its own, or starts a worker. It waits until it is
// under the same rules as the page.
func (t *tab) attached(params json.RawMessage) {
	var e struct {
		SessionID  string
		TargetInfo struct{ TargetID, Type, URL, ParentFrameID string }
	}
	if json.Unmarshal(params, &e) != nil {
		return
	}
	if e.TargetInfo.Type == "iframe" {
		t.mu.Lock()
		t.apart[e.SessionID] = &apart{e.TargetInfo.TargetID, e.TargetInfo.ParentFrameID, e.TargetInfo.URL}
		t.mu.Unlock()
		for _, c := range frameSetup {
			t.pipe.send(e.SessionID, c.method, c.params, nil)
		}
	}
	// Workers wait too, and have nothing to show.
	t.pipe.send(e.SessionID, "Runtime.runIfWaitingForDebugger", object{}, nil)
}

func (t *tab) changedTarget(params json.RawMessage) {
	var e struct {
		TargetInfo struct{ TargetID, URL string }
	}
	if json.Unmarshal(params, &e) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, a := range t.apart {
		if a.frame == e.TargetInfo.TargetID {
			a.url = e.TargetInfo.URL
		}
	}
}

func (t *tab) detached(params json.RawMessage) {
	var e struct{ SessionID string }
	if json.Unmarshal(params, &e) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.apart, e.SessionID)
	for id := range t.loading {
		if strings.HasPrefix(id, e.SessionID+" ") {
			delete(t.loading, id)
		}
	}
}

// known reports whether a session is the page's or that of one of its frames.
func (t *tab) known(session string) bool {
	if session == t.session {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.apart[session] != nil
}

type command struct {
	method string
	params object
}

// frameSetup are the commands that put a page or a frame under our rules.
var frameSetup = []command{
	{"Page.enable", object{}},
	{"Network.enable", object{}},
	{"Fetch.enable", object{"handleAuthRequests": true, "patterns": []object{{"urlPattern": "*"}}}},
	{"Target.setAutoAttach", object{"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true}},
}
