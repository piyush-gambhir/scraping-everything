package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// This is the reference: Chromium with all the time it needs, and a script that asks for each text whether
// it can be seen. It has its own driver and its own rules, and shares only the network guard with the
// engine. A mistake in the engine cannot hide in it, and it stays the same when the engine changes.

//go:embed visible.js
var visible string

// seen is what a visitor can see on a page.
type seen struct {
	Status int
	Title  string
	Blocks []string
	Links  []string
	// Early are the blocks before the page was scrolled.
	Early []string
	// Framed is how many of the blocks are in frames, Shadowed how many in open shadow roots.
	Framed, Shadowed int
	// Closed is how many closed shadow roots hold text.
	Closed  int
	Notices int // cookie notices that were left out
}

// view is what visible.js returns for one document.
type view struct {
	Title    string   `json:"title"`
	Blocks   []string `json:"blocks"`
	Links    []string `json:"links"`
	Shadowed int      `json:"shadowed"`
	Notices  int      `json:"notices"`
}

const (
	loadTime  = 20 * time.Second
	quietTime = 10 * time.Second
	readTime  = 75 * time.Second
	traffic   = 200 << 20
)

type chromium struct {
	proxy *egress.Proxy
	path  string
	args  []string
}

func newChromium(path string, noSandbox bool) (*chromium, error) {
	proxy, err := egress.Listen()
	if err != nil {
		return nil, err
	}
	c := &chromium{proxy: proxy, path: path, args: []string{
		"--headless", "--remote-debugging-pipe", "--no-startup-window", "--disable-quic", "--disable-gpu", "--mute-audio", "--no-first-run",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp", "--host-resolver-rules=MAP egress.scrape.invalid 127.0.0.1 , MAP * ~NOTFOUND",
		"--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-extensions", "--disable-dev-shm-usage",
		"--password-store=basic", "--block-new-web-contents", "--no-pings", "--hide-scrollbars",
		// One process for the page and its frames, so that one connection reaches them all.
		"--disable-site-isolation-trials", "--disable-features=IsolateOrigins,site-per-process,Translate,OptimizationHints,MediaRouter",
		"--user-agent=" + scrape.DefaultUserAgent,
		"--proxy-server=http://" + strings.Replace(proxy.Addr(), "127.0.0.1", "egress.scrape.invalid", 1), "--proxy-bypass-list=<-loopback>",
	}}
	if noSandbox {
		c.args = append(c.args, "--no-sandbox")
	}
	return c, nil
}

// connection is one browser with one page.
type connection struct {
	ctx     context.Context
	way     *egress.Session
	write   *os.File
	session string
	page    string

	mu      sync.Mutex
	last    int
	waiting map[int]chan reply
	loading map[string]bool
	moved   time.Time
	loaded  bool
	status  int
}

type reply struct {
	Result json.RawMessage
	Error  *struct{ Message string }
}

type object = map[string]any

func (c *chromium) read(ctx context.Context, address string) (*seen, error) {
	ctx, cancel := context.WithTimeout(ctx, readTime)
	defer cancel()
	folder, err := os.MkdirTemp("", "score-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	in, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer write.Close()
	read, out, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer read.Close()
	cmd := exec.Command(c.path, append([]string{"--user-data-dir=" + folder}, c.args...)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + folder, "TMPDIR=" + folder, "LANG=en_US.UTF-8", "TZ=UTC"}
	cmd.ExtraFiles = []*os.File{in, out}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	in.Close()
	out.Close()
	defer func() {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		cmd.Wait()
	}()
	way := c.proxy.Open(ctx, egress.Route{Guard: &netguard.Guard{}}, traffic)
	defer way.Close()
	p := &connection{ctx: ctx, way: way, write: write, waiting: map[int]chan reply{}, loading: map[string]bool{}}
	go p.listen(read)
	return p.look(address)
}

func (p *connection) send(method string, params object, answer chan reply) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last++
	if answer != nil {
		p.waiting[p.last] = answer
	}
	message := object{"id": p.last, "method": method, "params": params}
	if p.session != "" {
		message["sessionId"] = p.session
	}
	raw, _ := json.Marshal(message)
	p.write.Write(append(raw, 0))
}

func (p *connection) call(method string, params object, result any) error {
	answer := make(chan reply, 1)
	p.send(method, params, answer)
	select {
	case r := <-answer:
		if r.Error != nil {
			return errors.New(method + ": " + r.Error.Message)
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(r.Result, result)
	case <-p.ctx.Done():
		return p.ctx.Err()
	}
}

func (p *connection) listen(from *os.File) {
	r := bufio.NewReaderSize(from, 1<<20)
	for {
		raw, err := r.ReadBytes(0)
		if err != nil {
			return
		}
		var m struct {
			ID     int
			Method string
			Params json.RawMessage
			reply
		}
		if json.Unmarshal(bytes.TrimSuffix(raw, []byte{0}), &m) != nil {
			continue
		}
		if m.ID != 0 {
			p.mu.Lock()
			answer := p.waiting[m.ID]
			delete(p.waiting, m.ID)
			p.mu.Unlock()
			if answer != nil {
				answer <- m.reply
			}
			continue
		}
		p.event(m.Method, m.Params)
	}
}

func (p *connection) event(method string, params json.RawMessage) {
	var e struct {
		RequestID, FrameID, Type, ResourceType string
		Request                                struct{ URL string }
		Response                               struct{ Status int }
		AuthChallenge                          struct{ Source string }
	}
	json.Unmarshal(params, &e)
	switch method {
	case "Fetch.requestPaused":
		if e.ResourceType == "Media" {
			go p.send("Fetch.failRequest", object{"requestId": e.RequestID, "errorReason": "BlockedByClient"}, nil)
			return
		}
		go p.send("Fetch.continueRequest", object{"requestId": e.RequestID}, nil)
	case "Fetch.authRequired":
		answer := object{"response": "CancelAuth"}
		if e.AuthChallenge.Source == "Proxy" {
			answer = object{"response": "ProvideCredentials", "username": p.way.User, "password": p.way.Password}
		}
		go p.send("Fetch.continueWithAuth", object{"requestId": e.RequestID, "authChallengeResponse": answer}, nil)
	case "Page.javascriptDialogOpening":
		go p.send("Page.handleJavaScriptDialog", object{"accept": true}, nil)
	default:
		p.mu.Lock()
		defer p.mu.Unlock()
		switch method {
		case "Page.loadEventFired":
			p.loaded = true
		case "Network.requestWillBeSent":
			p.loading[e.RequestID], p.moved = true, time.Now()
		case "Network.loadingFinished", "Network.loadingFailed":
			delete(p.loading, e.RequestID)
			p.moved = time.Now()
		case "Network.responseReceived":
			if e.Type == "Document" && e.FrameID == p.page {
				p.status = e.Response.Status
			}
		}
	}
}

// wait returns when the page has loaded, and when nothing has moved on the network for a while or the longest
// time is over. A request may stay open for as long as the page is.
func (p *connection) wait(longest time.Duration) {
	load, end := time.Now().Add(loadTime), time.Time{}
	for ; p.ctx.Err() == nil; time.Sleep(100 * time.Millisecond) {
		p.mu.Lock()
		still := time.Since(p.moved)
		quiet := len(p.loading) == 0 && still > 1500*time.Millisecond || still > 4*time.Second
		if end.IsZero() && (p.loaded || time.Now().After(load)) {
			end = time.Now().Add(longest)
		}
		p.mu.Unlock()
		if !end.IsZero() && (quiet || time.Now().After(end)) {
			return
		}
	}
}

func (p *connection) look(address string) (*seen, error) {
	var ids struct{ TargetID, SessionID string }
	if err := p.call("Target.createTarget", object{"url": "about:blank"}, &ids); err != nil {
		return nil, err
	}
	p.page = ids.TargetID
	if err := p.call("Target.attachToTarget", object{"targetId": p.page, "flatten": true}, &ids); err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.session = ids.SessionID
	p.mu.Unlock()
	for _, method := range []string{"Page.enable", "Network.enable", "DOM.enable"} {
		if err := p.call(method, object{}, nil); err != nil {
			return nil, err
		}
	}
	p.call("Fetch.enable", object{"handleAuthRequests": true}, nil)
	p.call("Emulation.setDeviceMetricsOverride", object{"width": 1280, "height": 900, "deviceScaleFactor": 1, "mobile": false}, nil)
	var nav struct{ ErrorText string }
	if err := p.call("Page.navigate", object{"url": address}, &nav); err != nil {
		return nil, err
	}
	if nav.ErrorText != "" {
		return nil, errors.New(nav.ErrorText)
	}
	p.wait(quietTime)
	early, err := p.see()
	if err != nil {
		return nil, err
	}
	// Go down like a reader, so that whatever waits for one appears.
	for step := range 80 {
		var end bool
		if p.run(p.page, fmt.Sprintf(`window.scrollTo(0, %d); return innerHeight + scrollY >= document.documentElement.scrollHeight - 2`, step*700), &end) != nil || end {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	p.wait(quietTime)
	p.run(p.page, `window.scrollTo(0, 0); return 1`, nil)
	time.Sleep(500 * time.Millisecond)
	s, err := p.see()
	if err != nil {
		return nil, err
	}
	s.Early = early.Blocks
	s.Closed = p.closed()
	p.mu.Lock()
	s.Status = p.status
	p.mu.Unlock()
	return s, nil
}

// run evaluates the body of a function in a frame, out of reach of the page's scripts.
func (p *connection) run(frame, body string, result any) error {
	var world struct{ ExecutionContextID int }
	if err := p.call("Page.createIsolatedWorld", object{"frameId": frame, "worldName": "score"}, &world); err != nil {
		return err
	}
	var out struct {
		Result           struct{ Value json.RawMessage }
		ExceptionDetails *struct{ Exception struct{ Description string } }
	}
	if err := p.call("Runtime.evaluate", object{"expression": "(() => {" + body + "})()", "returnByValue": true, "contextId": world.ExecutionContextID}, &out); err != nil {
		return err
	}
	if out.ExceptionDetails != nil {
		return errors.New(out.ExceptionDetails.Exception.Description)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(out.Result.Value, result)
}

type frame struct {
	Frame       struct{ ID, URL string }
	ChildFrames []frame
}

// elsewhere are frames that visitors do not come for: adverts, chats, videos, maps, consent and CAPTCHAs.
var elsewhere = regexp.MustCompile(`(?i)doubleclick|googlesyndication|googleads|adservice|amazon-adsystem|criteo|taboola|outbrain|adnxs|/ads?/|googletagmanager|youtube|vimeo|wistia|vidyard|brightcove|jwplayer|spotify\.com/embed|soundcloud|/maps|maps\.|mapbox|openstreetmap|intercom|drift\.com|tawk\.to|crisp\.chat|zendesk|zdassets|livechat|tidio|hubspot\.com/conversations|consent|cookie|onetrust|trustarc|recaptcha|hcaptcha|challenges\.cloudflare|turnstile|facebook\.com|platform\.twitter|stripe\.(com|network)|paypal|accounts\.google`)

func (p *connection) see() (*seen, error) {
	var v view
	if err := p.run(p.page, visible, &v); err != nil {
		return nil, err
	}
	s := &seen{Title: v.Title, Blocks: v.Blocks, Links: v.Links, Shadowed: v.Shadowed, Notices: v.Notices}
	var tree struct{ FrameTree frame }
	if p.call("Page.getFrameTree", object{}, &tree) == nil {
		p.frames(tree.FrameTree, s, 0)
	}
	return s, nil
}

func (p *connection) frames(f frame, s *seen, depth int) {
	for _, c := range f.ChildFrames {
		if u, err := url.Parse(c.Frame.URL); depth > 2 || err != nil || elsewhere.MatchString(u.Host+u.Path) || !p.shown(c.Frame.ID) {
			continue
		}
		var v view
		if p.run(c.Frame.ID, visible, &v) != nil {
			continue
		}
		s.Blocks, s.Links = append(s.Blocks, v.Blocks...), append(s.Links, v.Links...)
		s.Framed += len(v.Blocks)
		p.frames(c, s, depth+1)
	}
}

// shown reports whether a visitor sees the frame.
func (p *connection) shown(id string) bool {
	var owner struct{ BackendNodeID int }
	var node struct{ Object struct{ ObjectID string } }
	var out struct{ Result struct{ Value bool } }
	return p.call("DOM.getFrameOwner", object{"frameId": id}, &owner) == nil &&
		p.call("DOM.resolveNode", object{"backendNodeId": owner.BackendNodeID}, &node) == nil &&
		p.call("Runtime.callFunctionOn", object{"objectId": node.Object.ObjectID, "returnByValue": true, "functionDeclaration": `function() {
			const r = this.getBoundingClientRect();
			return r.width >= 50 && r.height >= 30 && r.right > 0 && r.left < innerWidth && this.checkVisibility({checkOpacity: true, checkVisibilityCSS: true}) }`}, &out) == nil &&
		out.Result.Value
}

// closed counts the closed shadow roots with text in them, which no script can look into.
func (p *connection) closed() (count int) {
	type node struct {
		NodeName, NodeValue, ShadowRootType string
		NodeType                            int
		Children, ShadowRoots               []*node
	}
	var doc struct{ Root *node }
	if p.call("DOM.getDocument", object{"depth": -1, "pierce": true}, &doc) != nil {
		return 0
	}
	var text func(n *node) int
	text = func(n *node) (size int) {
		if n.NodeName == "STYLE" || n.NodeName == "SCRIPT" {
			return 0
		}
		if n.NodeType == 3 {
			size = len(strings.TrimSpace(n.NodeValue))
		}
		for _, c := range n.Children {
			size += text(c)
		}
		for _, c := range n.ShadowRoots {
			inside := text(c)
			if c.ShadowRootType == "closed" && inside > 0 {
				count++
			}
			size += inside
		}
		return size
	}
	text(doc.Root)
	return count
}
