package scrape

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/piyush-gambhir/scraping-everything/internal/browser"
	"github.com/piyush-gambhir/scraping-everything/internal/detect"
	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/robots"
)

// robotsTimeout bounds one robots.txt, so that a slow one leaves time for the page.
const robotsTimeout = 10 * time.Second

// reading is one page on its way through the steps of docs/design.md.
type reading struct {
	s       *Scraper
	req     Request
	url     *url.URL
	started time.Time
	result  *Result
	// doc is the page that was kept, for callers that need more than the result.
	doc *document

	proxyBytes atomic.Int64

	// A browser asks permit about a page's next address while other steps may still be running.
	mu    sync.Mutex
	rules map[string]*robots.Rules
	// refused is set when the direct read was turned away because of our address.
	refused bool
}

// document is what one attempt brought back.
type document struct {
	engine      Engine
	url         *url.URL
	status      int
	contentType string
	header      http.Header
	source      string
	page        *page.Page // nil for plain text and JSON
	shape       page.Shape
	shell       bool
	truncated   bool
	screenshot  string
}

// score says how much there is to read. It compares two versions of one page.
func (d *document) score() int {
	if d.page == nil {
		return len(d.source)
	}
	return utf8.RuneCountInString(d.shape.Text) + 20*d.shape.Links
}

func (d *document) empty() bool {
	return d.page != nil && d.shape.Text == "" && d.shape.Images == 0 && d.screenshot == ""
}

// read reads one page and hands it to done, before it gives up its place among the running reads.
// A patient read waits for its turn as long as it takes, and its time starts after that. Crawls
// and batches are patient. The request must be valid.
func (s *Scraper) read(ctx context.Context, req Request, patient bool, done func(*reading)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()

	r := &reading{s: s, req: req, started: time.Now(), rules: map[string]*robots.Rules{}}
	r.result = &Result{URL: req.URL, FetchedAt: r.started.UTC(), Attempts: []Attempt{}}
	if cached := s.cache.get(req); cached != nil {
		r.result, r.doc = cached.result, cached.doc
		done(r)
		return
	}

	release, err := r.run(ctx, patient)
	defer release()
	r.result.Usage.DurationMS = time.Since(r.started).Milliseconds()
	r.result.Usage.ProxyBytes = r.proxyBytes.Load()
	s.proxySpent.Add(r.proxyBytes.Load())
	if err != nil {
		r.result.Error = fault.From(err, fault.Internal)
		if r.result.Error.Code == fault.Internal {
			// Only the host, because the rest of an address can hold a secret.
			host := ""
			if r.url != nil {
				host = r.url.Host
			}
			slog.Error("read failed", "host", host, "error", err)
		}
	} else {
		r.result.OK = true
		s.cache.put(req, r)
	}
	done(r)
}

// run waits for a place and reads the page. release gives the place back.
func (r *reading) run(ctx context.Context, patient bool) (release func(), err error) {
	release = func() {}
	defer func() {
		// The HTML libraries meet pages that nobody has tried them on.
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	u, err := parseURL(r.req.URL)
	if err != nil {
		return release, fault.New(fault.InvalidURL, "the address cannot be read")
	}
	r.url = u
	if err := r.s.guard.CheckURL(u); err != nil {
		return release, err
	}

	wait := ctx
	if !patient {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.req.timeout())
		defer cancel()
		wait = ctx
	}
	first, second, err := r.routes()
	if err != nil {
		return release, err
	}
	err = r.permit(ctx, u, *first)
	if err != nil && !(r.wasRefused() && second != nil) {
		return release, err
	}

	var delay time.Duration
	r.mu.Lock()
	if rules := r.rules[origin(u)]; rules != nil {
		delay = rules.CrawlDelay
	}
	r.mu.Unlock()
	leave, waitErr := r.s.pacer.Wait(wait, u.Hostname(), delay)
	if waitErr != nil {
		if errors.Is(waitErr, context.DeadlineExceeded) {
			return release, fault.New(fault.RateLimited, "other reads of this site are still waiting for their turn")
		}
		return release, waitErr
	}
	release = leave
	select {
	case r.s.slots <- struct{}{}:
		release = func() { <-r.s.slots; leave() }
	case <-wait.Done():
		return release, wait.Err()
	}
	if patient {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.req.timeout())
		defer cancel()
	}

	var doc *document
	if err == nil {
		doc, err = r.climb(ctx, *first)
	}
	if err != nil && r.wasRefused() && second != nil {
		if doc, err = nil, r.permit(ctx, u, *second); err == nil {
			doc, err = r.climb(ctx, *second)
		}
	}
	if err != nil {
		return release, err
	}
	return release, r.fill(doc)
}

// routes returns the way to try first, and the one to try if the first is refused by address.
func (r *reading) routes() (first, second *egress.Route, err error) {
	direct := egress.Route{Guard: r.s.guard}
	proxied, proxyErr := r.s.proxyRoute(r.req.Country, &r.proxyBytes)
	switch {
	case r.req.Proxy == Always || r.req.Country != "":
		return &proxied, nil, proxyErr
	case r.req.Proxy == Auto && proxyErr == nil:
		return &direct, &proxied, nil
	}
	return &direct, nil, nil
}

func (r *reading) wasRefused() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refused
}

func origin(u *url.URL) string { return u.Scheme + "://" + strings.ToLower(u.Host) }

// permit asks robots.txt about an address.
func (r *reading) permit(ctx context.Context, u *url.URL, route egress.Route) error {
	if !r.req.RespectRobots {
		return nil
	}
	r.mu.Lock()
	rules := r.rules[origin(u)]
	r.mu.Unlock()
	if rules == nil {
		var err error
		rules, err = r.s.rules(ctx, u, route)
		r.mu.Lock()
		if err != nil {
			f := fault.From(err, fault.Internal)
			r.refused = r.refused || route.Upstream == nil && refusedByAddress(f)
		} else {
			r.rules[origin(u)] = rules
		}
		r.mu.Unlock()
		if err != nil {
			return err
		}
	}
	if !rules.Allowed(u) {
		return fault.New(fault.RobotsDisallowed, "robots.txt does not allow %s", u.Path)
	}
	return nil
}

func (s *Scraper) rules(ctx context.Context, u *url.URL, route egress.Route) (*robots.Rules, error) {
	return s.robots.Rules(ctx, u, route.Upstream != nil, func(ctx context.Context, u *url.URL) (int, []byte, error) {
		ctx, cancel := context.WithTimeout(ctx, robotsTimeout)
		defer cancel()
		resp, err := s.get(ctx, fetch.Request{URL: u, MaxBytes: robots.MaxBytes, Route: route})
		if err != nil {
			return 0, nil, err
		}
		return resp.Status, resp.Body, nil
	})
}

func (s *Scraper) get(ctx context.Context, r fetch.Request) (*fetch.Response, error) {
	r.UserAgent = s.config.UserAgent
	if r.Route.Upstream == nil {
		r.Transport = s.direct
	}
	return fetch.Get(ctx, r)
}

// refusedByAddress reports whether another address might be let in.
func refusedByAddress(e *fault.Error) bool {
	return e.Code == fault.RateLimited || errors.Is(e, robots.ErrBusy) || errors.Is(e, fetch.ErrCutOff)
}

// climb reads the page with the cheapest engine that is enough.
func (r *reading) climb(ctx context.Context, route egress.Route) (*document, error) {
	var plain *document
	rungs := r.engines()
	if rungs[0] == HTTP {
		rungs = rungs[1:]
		doc, err := r.try(ctx, HTTP, route, len(rungs) > 0)
		if err != nil {
			return nil, err
		}
		if !doc.shell || r.req.Engine == HTTP || r.req.Render == Never {
			return doc, nil
		}
		if len(rungs) == 0 {
			return keepShell(doc, fault.New(fault.BrowserUnavailable, "the page needs a browser and none is installed"))
		}
		plain = doc
	}
	if len(rungs) == 0 {
		return nil, fault.New(fault.BrowserUnavailable, "no browser is installed")
	}

	best := plain
	var last error
	for i, engine := range rungs {
		doc, err := r.try(ctx, engine, route, i < len(rungs)-1)
		if err != nil {
			last = err
			if !worthAnotherBrowser(err) || ctx.Err() != nil {
				break
			}
			continue
		}
		// A browser has to add something. Otherwise the page as the site sent it is kept.
		if best == nil || doc.score()*10 > best.score()*11 || best.score() == 0 {
			best = doc
		}
		if !doc.shell {
			break
		}
	}
	switch {
	case best == nil:
		return nil, last
	case best == plain && last != nil:
		return keepShell(plain, last)
	}
	return best, nil
}

// keepShell decides what a shell is worth when no browser could open it. Some short pages only look
// like one.
func keepShell(doc *document, err error) (*document, error) {
	if doc.shape.EmptyRoot || utf8.RuneCountInString(doc.shape.Text) < 50 {
		return nil, err
	}
	return doc, nil
}

func worthAnotherBrowser(err error) bool {
	switch fault.From(err, fault.Internal).Code {
	case fault.BrowserUnavailable, fault.BrowserFailed, fault.Timeout, fault.ConnectFailed, fault.TLSFailed, fault.EmptyPage:
		return true
	}
	return false
}

// engines lists what may be tried, in order.
func (r *reading) engines() []Engine {
	if r.req.Engine != AutoEngine {
		return []Engine{r.req.Engine}
	}
	list := []Engine{HTTP}
	if r.req.Render == Never {
		return list
	}
	if r.req.Render == Always || r.req.needsBrowser() {
		list = nil
	}
	if r.s.blood != nil {
		list = append(list, Blood)
	}
	if r.s.chromium != nil {
		list = append(list, Chromium)
	}
	if list == nil {
		list = []Engine{Chromium} // it will say that it is not installed
	}
	return list
}

// try makes one attempt and writes it down. If more engines follow, it may use half of the time.
func (r *reading) try(ctx context.Context, engine Engine, route egress.Route, more bool) (*document, error) {
	if deadline, ok := ctx.Deadline(); ok && more {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Until(deadline)/2)
		defer cancel()
	}
	start := time.Now()
	attempt := Attempt{Engine: engine, Proxied: route.Upstream != nil, Outcome: "ok"}
	var doc *document
	var err error
	if engine == HTTP {
		doc, attempt.Bytes, err = r.download(ctx, route)
	} else {
		doc, attempt.Bytes, err = r.open(ctx, engine, route)
	}
	if doc != nil {
		attempt.Status = doc.status
		doc.engine = engine
		// These are worth knowing also when the read failed.
		r.result.FinalURL, r.result.Status, r.result.ContentType, r.result.Engine = doc.url.String(), doc.status, doc.contentType, engine
	}
	if err == nil {
		err = doc.inspect(r.url)
	}
	switch {
	case err != nil:
		f := fault.From(err, fault.Internal)
		err = f
		attempt.Outcome = string(f.Code)
		if !attempt.Proxied {
			r.mu.Lock()
			r.refused = refusedByAddress(f) || doc != nil && doc.status == http.StatusForbidden && f.Code == fault.Blocked
			r.mu.Unlock()
		}
	case engine == HTTP && doc.shell:
		attempt.Outcome = NeedsBrowser
	}
	attempt.DurationMS = time.Since(start).Milliseconds()
	r.result.Attempts = append(r.result.Attempts, attempt)
	r.result.Usage.Bytes += attempt.Bytes
	return doc, err
}

// inspect parses the document and checks that it is the page and not a refusal.
func (d *document) inspect(requested *url.URL) error {
	var shape *page.Shape
	if isHTML(d.contentType) {
		var err error
		if d.page, err = page.Parse(d.source, d.url); err != nil {
			return err
		}
		d.shape = d.page.Shape()
		shape = &d.shape
	}
	if refusal := detect.Refusal(requested, d.url, d.status, d.header, shape); refusal != nil {
		return refusal
	}
	if d.page != nil {
		d.shell = detect.Shell(d.shape) || d.shape.Text == "" && d.page.Refresh() != ""
	} else if d.truncated && strings.Contains(d.contentType, "json") {
		return fault.New(fault.TooLarge, "the file is larger than max_bytes")
	}
	return nil
}

func (r *reading) download(ctx context.Context, route egress.Route) (*document, int64, error) {
	resp, err := r.s.get(ctx, fetch.Request{
		URL: r.url, Headers: r.req.Headers, MaxBytes: r.req.MaxBytes, Route: route, Accept: accept,
		OnRedirect: func(ctx context.Context, to *url.URL) error { return r.follow(ctx, to, route) },
	})
	if resp == nil {
		return nil, 0, err
	}
	doc := &document{
		url: resp.URL, status: resp.Status, header: resp.Header, truncated: resp.Truncated,
		contentType: mediaType(resp.Header.Get("Content-Type"), resp.Body),
	}
	if err == nil {
		doc.source = resp.Text()
	}
	return doc, resp.Bytes, err
}

func (r *reading) open(ctx context.Context, engine Engine, route egress.Route) (*document, int64, error) {
	installed := r.s.chromium
	if engine == Blood {
		installed = r.s.blood
	}
	if installed == nil {
		return nil, 0, fault.New(fault.BrowserUnavailable, "%s is not installed", engine)
	}
	resp, size, err := r.s.browsers.Read(ctx, browser.Request{
		Engine: installed, URL: r.url, Route: route, Headers: r.req.Headers, MaxBytes: r.req.MaxBytes,
		WaitFor: r.req.WaitFor, Scroll: r.req.Scroll, Screenshot: r.req.wants(Screenshot),
		OnNavigate: func(ctx context.Context, to *url.URL) error { return r.follow(ctx, to, route) },
	})
	if err != nil {
		return nil, size, err
	}
	// Whatever the browser opened, it shows it as HTML.
	return &document{
		url: resp.URL, status: resp.Status, header: resp.Header, contentType: "text/html", source: resp.HTML,
		truncated: resp.Truncated, screenshot: resp.Screenshot,
	}, size, nil
}

// follow checks an address that the page leads to.
func (r *reading) follow(ctx context.Context, to *url.URL, route egress.Route) error {
	if err := r.s.guard.CheckURL(to); err != nil {
		return err
	}
	return r.permit(ctx, to, route)
}

func mediaType(header string, body []byte) string {
	media, _, _ := mime.ParseMediaType(cmp.Or(header, http.DetectContentType(body)))
	return media
}

func isHTML(media string) bool { return media == "text/html" || media == "application/xhtml+xml" }

// accept refuses files before they are downloaded. An unnamed type is looked at later.
func accept(contentType string) error {
	media, _, _ := mime.ParseMediaType(contentType)
	switch {
	case media == "", strings.HasPrefix(media, "text/"), strings.HasSuffix(media, "+xml"), strings.HasSuffix(media, "+json"):
		return nil
	case media == "application/json", media == "application/xml":
		return nil
	}
	return fault.New(fault.UnsupportedContent, "%s is not a page", media)
}

// fill writes the document into the result, in the formats that were asked for.
func (r *reading) fill(d *document) error {
	r.doc = d
	out := r.result
	out.FinalURL, out.Status, out.ContentType, out.Engine, out.Truncated = d.url.String(), d.status, d.contentType, d.engine, d.truncated
	if d.empty() {
		return fault.New(fault.EmptyPage, "the page has nothing to read")
	}
	if d.page == nil {
		r.fillText(d)
		return nil
	}
	var content *page.Content
	if r.req.wants(Markdown) || r.req.wants(Text) || r.req.wants(HTML) {
		content = d.page.Content(r.req.MainContent)
	}
	for _, format := range r.req.Formats {
		switch format {
		case Markdown:
			text, err := content.Markdown()
			if err != nil {
				return err
			}
			out.Markdown = &text
		case Text:
			out.Text = new(content.Text())
		case HTML:
			out.HTML = new(content.HTML())
		case RawHTML:
			out.RawHTML = &d.source
		case Links:
			out.Links = d.page.Links()
		case Images:
			out.Images = d.page.Images()
		case MetadataFormat:
			out.Metadata = d.page.Metadata()
			if strings.Contains(strings.ToLower(strings.Join(d.header.Values("X-Robots-Tag"), ",")), "noindex") {
				out.Metadata.NoIndex = true
			}
		case StructuredData:
			out.StructuredData = d.page.StructuredData()
		case Forms:
			out.Forms = d.page.Forms()
		case Tables:
			out.Tables = d.page.Tables()
		case Screenshot:
			out.Screenshot = &d.screenshot
		}
	}
	if len(r.req.Selectors) > 0 {
		out.Selectors = map[string][]string{}
		for name, selector := range r.req.Selectors {
			out.Selectors[name] = d.page.Select(selector)
		}
	}
	return nil
}

// fillText is fill for plain text, JSON and XML, which have no parts.
func (r *reading) fillText(d *document) {
	out := r.result
	for _, format := range r.req.Formats {
		switch format {
		case Markdown:
			out.Markdown = &d.source
		case Text:
			out.Text = &d.source
		case HTML:
			out.HTML = new(string)
		case RawHTML:
			out.RawHTML = &d.source
		case Links:
			out.Links = []Link{}
		case Images:
			out.Images = []Image{}
		case MetadataFormat:
			out.Metadata = &Metadata{}
		case StructuredData:
			out.StructuredData = []any{}
		case Forms:
			out.Forms = []Form{}
		case Tables:
			out.Tables = []Table{}
		}
	}
	if len(r.req.Selectors) > 0 {
		out.Selectors = map[string][]string{}
		for name := range r.req.Selectors {
			out.Selectors[name] = []string{}
		}
	}
}
