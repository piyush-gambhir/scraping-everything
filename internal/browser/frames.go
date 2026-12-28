package browser

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/publicsuffix"

	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

// Frames are part of the page that a visitor sees, unless they come from someone else and are there for
// something else: adverts, chats, videos, maps, consent and CAPTCHAs. Those are not even loaded.

// maxFrames is how many frames of one page are taken. Every one costs a few milliseconds.
const maxFrames = 50

// others finds such frames by their address, or by their name if they have none.
var others = regexp.MustCompile(`(?i)doubleclick|googlesyndication|google_ads|googleads|adservice|amazon-adsystem|adnxs|criteo|taboola|outbrain|rubiconproject|pubmatic|openx\.net|teads|/ads?/` +
	`|googletagmanager|analytics|pixel|facebook\.com/(tr|plugins)|platform\.twitter|syndication\.twitter|platform\.linkedin|addthis|sharethis` +
	`|intercom|drift\.com|driftt\.com|tawk\.to|crisp\.chat|zendesk|zdassets|livechat|tidio|olark|freshchat|hubspot\.com/conversations|liveperson|gorgias|chat-?widget` +
	`|youtube|youtu\.be|vimeo|wistia|vidyard|brightcove|jwplayer|jwplatform|dailymotion|loom\.com|spotify|soundcloud` +
	`|google\.[a-z.]+/maps|maps\.google|mapbox|openstreetmap|arcgis|bing\.com/maps` +
	`|onetrust|cookielaw|cookiebot|consent|trustarc|usercentrics|didomi|privacy-mgmt|cmp\.` +
	`|recaptcha|hcaptcha|challenges\.cloudflare|captcha|arkoselabs|js\.stripe|m\.stripe|paypal|accounts\.google`)

// ours reports whether a frame belongs to the page: it is from the same site, or it is for its content.
func ours(at *url.URL, frame *url.URL, name string) bool {
	if frame.Host == "" {
		return !others.MatchString(name)
	}
	return sameSite(at, frame) || !others.MatchString(frame.Host+frame.Path)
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

func sameSite(a, b *url.URL) bool {
	if strings.EqualFold(a.Hostname(), b.Hostname()) {
		return true
	}
	x, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(a.Hostname()))
	y, other := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(b.Hostname()))
	return err == nil && other == nil && x == y
}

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
}

// child is a frame in another one. If the browser runs it in a process of its own, it has a session too.
type child struct {
	id, session string
	url         string
}

// children lists the frames directly in a frame.
func (t *tab) children(session, frame string) []child {
	type node struct {
		Frame struct {
			ID, URL, UnreachableURL string
		}
		ChildFrames []node
	}
	var tree struct{ FrameTree node }
	if t.pipe.call(t.ctx, session, "Page.getFrameTree", object{}, &tree) != nil {
		return nil
	}
	var list []child
	var find func(n node)
	find = func(n node) {
		for _, c := range n.ChildFrames {
			if n.Frame.ID == frame && c.Frame.UnreachableURL == "" {
				list = append(list, child{c.Frame.ID, session, c.Frame.URL})
			}
			find(c)
		}
	}
	find(tree.FrameTree)
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, a := range t.apart {
		if a.parent == frame {
			list = append(list, child{a.frame, id, a.url})
		}
	}
	return list
}

// fillFrames writes the pages in the frames of a document into its HTML, as far as they fit.
func (t *tab) fillFrames(d *document, mark, session, frame string, world, depth int) {
	// The page has none of its own.
	d.HTML = strings.ReplaceAll(d.HTML, page.FrameMark, "data-frame")
	marked := func(i int) string { return " " + mark + `="` + strconv.Itoa(i) + `"` }
	if depth < page.MaxFrameDepth {
		at, _ := url.Parse(d.URL)
		for _, c := range t.children(session, frame) {
			u, err := url.Parse(c.url)
			i := t.number(session, c.id, world)
			if err != nil || at == nil || i < 0 || i >= len(d.Frames) || !ours(at, u, d.Frames[i]) {
				continue
			}
			if t.frames++; t.frames > maxFrames {
				d.Truncated = true
				break
			}
			inner, err := t.snapshot(c.session, c.id, depth+1)
			if err != nil {
				continue // it has just gone, or crashed
			}
			d.Truncated = d.Truncated || inner.Truncated
			text := ` ` + page.FrameMark + `="` + escape.Replace(`<base href="`+escape.Replace(inner.Base)+`">`+inner.HTML) + `"`
			if int64(len(d.HTML)+len(text)) > t.request.MaxBytes {
				d.Truncated = true
				continue
			}
			d.HTML = strings.Replace(d.HTML, marked(i), text, 1)
		}
	}
	for i := range d.Frames {
		d.HTML = strings.Replace(d.HTML, marked(i), "", 1)
	}
}

var escape = strings.NewReplacer("&", "&amp;", `"`, "&quot;")

// number returns which of the marked frames in a document holds this frame, or -1.
func (t *tab) number(session, frame string, world int) int {
	var owner struct{ BackendNodeID int }
	var node struct{ Object struct{ ObjectID string } }
	out := struct{ Result struct{ Value int } }{}
	out.Result.Value = -1
	if t.pipe.call(t.ctx, session, "DOM.getFrameOwner", object{"frameId": frame}, &owner) != nil ||
		t.pipe.call(t.ctx, session, "DOM.resolveNode", object{"backendNodeId": owner.BackendNodeID, "executionContextId": world}, &node) != nil ||
		t.pipe.call(t.ctx, session, "Runtime.callFunctionOn", object{
			"objectId": node.Object.ObjectID, "returnByValue": true, "functionDeclaration": "function() { return self.scrapeFrames.indexOf(this) }",
		}, &out) != nil {
		return -1
	}
	return out.Result.Value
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
