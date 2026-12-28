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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/browser"
	"github.com/piyush-gambhir/scraping-everything/internal/detect"
	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/llm"
	"github.com/piyush-gambhir/scraping-everything/internal/pace"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/robots"
	"github.com/piyush-gambhir/scraping-everything/internal/worker"
)

// robotsTimeout bounds one robots.txt, so that a slow one leaves time for the page.
const robotsTimeout = 10 * time.Second

// reading is one page on its way through the steps of docs/design.md.
type reading struct {
	s       *Scraper
	req     Request
	how     how
	deliver func()
	url     *url.URL
	started time.Time
	result  *Result
	kept

	proxyBytes atomic.Int64

	// A browser asks permit about a page's next address while other steps may still be running.
	mu    sync.Mutex
	rules map[string]*robots.Rules
	// refused is set when the direct read was turned away because of our address.
	refused bool
}

// how says what else a caller inside this package wants of a read.
type how struct {
	// patient reads wait for their turn as long as it takes, and their time starts after that.
	// Crawls and batches are patient.
	patient bool
	// undelivered are the places for pages that are being read or whose results the caller has not
	// taken yet. The caller gives a place back with deliver.
	undelivered chan struct{}
	// links asks for the addresses that the page links to, for a crawl.
	links bool
	// model asks for the page as a model should see it.
	model bool
}

// kept is what a caller inside this package needs besides the result.
type kept struct {
	links []string // when how.links is set
	model string   // when how.model is set
	cut   bool     // model is not the whole page
}

// document is what one attempt brought back.
type document struct {
	engine      Engine
	url         *url.URL
	status      int
	contentType string
	header      http.Header
	source      string
	html        bool // and not plain text or JSON
	marked      bool // by a browser: what is hidden
	truncated   bool
	screenshot  string
	// missing is what the caller expects and the document lacks.
	missing []string
	// answer is what the page holds, if it is HTML.
	answer *worker.Answer
}

// score says how much there is to read, and how much there is at all. It compares two versions of one page.
func (d *document) score() (seen, all int) {
	if !d.html {
		return len(d.source), len(d.source)
	}
	seen = d.answer.Characters + 20*d.answer.Links
	return seen, seen + d.answer.Hidden
}

func (d *document) shell() bool { return d.html && d.answer.Shell }

// wanting reports whether a browser is likely to bring something that is not here.
func (d *document) wanting() bool { return d.shell() || len(d.missing) > 0 }

// betterThan compares two versions of one page. The first thing that counts is what the caller expects.
func (d *document) betterThan(other *document) bool {
	if len(d.missing) != len(other.missing) {
		return len(d.missing) < len(other.missing)
	}
	// A browser has to add something. Otherwise the page as the site sent it is kept. It may show less
	// only because it knows more of what is hidden.
	seen, all := d.score()
	before, allBefore := other.score()
	return seen*10 > before*11 || all*10 > allBefore*11 || before == 0
}

func (d *document) empty() bool {
	return d.html && d.answer.Characters == 0 && d.answer.Images == 0 && d.screenshot == ""
}

// read reads one page. The request must be valid.
func (s *Scraper) read(ctx context.Context, req Request, how how) *reading {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()

	r := &reading{s: s, req: req, how: how, deliver: func() {}, started: time.Now(), rules: map[string]*robots.Rules{}}
	r.result = &Result{URL: req.URL, FetchedAt: r.started.UTC(), Warnings: []Warning{}, Attempts: []Attempt{}}
	if s.cache.get(r) {
		return r
	}

	release, err := r.run(ctx)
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
		s.cache.put(r)
	}
	return r
}

// run waits for a place and reads the page. release gives the place back.
func (r *reading) run(ctx context.Context) (release func(), err error) {
	release = func() {}
	defer func() {
		// The decoders meet pages that nobody has tried them on.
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
	if !r.how.patient {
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
	// With an error, only the proxy is left to try. That does not wait for a pause, neither here nor when
	// the page itself is refused.
	leave, waitErr := r.turn(wait, delay, err != nil)
	if waitErr != nil {
		return release, waitErr
	}
	release = leave
	if r.how.patient {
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
	if err := r.fill(ctx, doc); err != nil || len(doc.missing) == 0 {
		return release, err
	}
	// The caller gets the content as well, to see what is there instead.
	incomplete := fault.New(fault.Incomplete, "the page lacks something that was expected")
	incomplete.Missing = doc.missing
	return release, incomplete
}

// tooSoon is the error for a site that wants no read yet.
func tooSoon(in time.Duration) *fault.Error {
	e := fault.Wrap(&pace.Later{In: in}, fault.RateLimited, "the site asks for a longer pause between two reads")
	e.RetryAfterMS = in.Milliseconds()
	return e
}

// obey keeps to a Retry-After, for every read of the host. It returns the wait in the header.
func (s *Scraper) obey(host string, header http.Header) time.Duration {
	wait := retryAfter(header.Get("Retry-After"), time.Now())
	if wait > 0 {
		s.pacer.Pause(host, wait)
	}
	return wait
}

// maxRetryAfter keeps a nonsense date from blocking a site for good.
const maxRetryAfter = 24 * time.Hour

// retryAfter reads both forms of the header: a number of seconds and a date.
func retryAfter(value string, now time.Time) time.Duration {
	var wait time.Duration
	if seconds, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32); err == nil {
		wait = time.Duration(seconds) * time.Second
	} else if at, err := http.ParseTime(value); err == nil {
		wait = at.Sub(now)
	}
	return min(max(wait, 0), maxRetryAfter)
}

// turn waits for the site, for room among the results that the caller has not taken yet, and for a
// place among all reads.
func (r *reading) turn(ctx context.Context, delay time.Duration, evenPaused bool) (leave func(), err error) {
	host := r.url.Hostname()
	for {
		done, err := r.s.pacer.Wait(ctx, host, delay, evenPaused)
		if later, ok := errors.AsType[*pace.Later](err); ok {
			return nil, tooSoon(later.In)
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fault.New(fault.RateLimited, "other reads of this site are still waiting for their turn")
		}
		if err != nil {
			return nil, err
		}
		if r.how.undelivered != nil {
			select {
			case r.how.undelivered <- struct{}{}:
				r.deliver = func() { <-r.how.undelivered }
			default:
				// A slow caller must not hold up others who want the same site.
				done()
				back, err := enter(ctx, r.how.undelivered)
				if err != nil {
					return nil, err
				}
				back()
				continue
			}
		}
		free, err := enter(ctx, r.s.slots)
		if err != nil {
			done()
			return nil, err
		}
		if evenPaused || r.s.pacer.Paused(host) == 0 {
			return func() { free(); done() }, nil
		}
		// The site asked for a pause while we waited for the place.
		free()
		done()
		r.deliver()
		r.deliver = func() {}
	}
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
		leave, err := enter(ctx, s.lookups)
		if err != nil {
			return 0, nil, err
		}
		defer leave()
		ctx, cancel := context.WithTimeout(ctx, robotsTimeout)
		defer cancel()
		resp, err := s.get(ctx, fetch.Request{URL: u, MaxBytes: robots.MaxBytes, Route: route})
		if err != nil {
			return 0, nil, err
		}
		if resp.Status == http.StatusTooManyRequests || resp.Status == http.StatusServiceUnavailable {
			s.obey(u.Hostname(), resp.Header)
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
	if _, ok := errors.AsType[*pace.Later](e); ok {
		return false // the site was not even asked
	}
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
		if !doc.wanting() || r.req.Engine == HTTP || r.req.Render == Never || len(rungs) == 0 && !doc.shell() {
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
		if best == nil || doc.betterThan(best) {
			best = doc
		}
		if !doc.wanting() {
			break
		}
	}
	switch {
	case best == nil:
		return nil, last
	case best == plain && last != nil && plain.shell():
		return keepShell(plain, last)
	}
	return best, nil
}

// keepShell decides what a shell is worth when no browser could open it. Some short pages only look
// like one.
func keepShell(doc *document, err error) (*document, error) {
	if doc.answer.EmptyRoot || doc.answer.Characters < 50 {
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
		err = r.inspect(ctx, doc)
	}
	switch {
	case err != nil:
		f := fault.From(err, fault.Internal)
		if doc != nil && (doc.status == http.StatusTooManyRequests || doc.status == http.StatusServiceUnavailable) {
			f.RetryAfterMS = r.s.obey(doc.url.Hostname(), doc.header).Milliseconds()
		}
		err = f
		attempt.Outcome = string(f.Code)
		if !attempt.Proxied {
			r.mu.Lock()
			r.refused = refusedByAddress(f) || doc != nil && doc.status == http.StatusForbidden && f.Code == fault.Blocked
			r.mu.Unlock()
		}
	case engine == HTTP && doc.shell():
		attempt.Outcome = NeedsBrowser
	case len(doc.missing) > 0:
		attempt.Outcome = string(fault.Incomplete)
	}
	attempt.DurationMS = time.Since(start).Milliseconds()
	r.result.Attempts = append(r.result.Attempts, attempt)
	r.result.Usage.Bytes += attempt.Bytes
	return doc, err
}

// inspect checks that the document is the page and not a refusal. If it is a page to keep, it also
// takes the content, so that a page is parsed once.
func (r *reading) inspect(ctx context.Context, d *document) error {
	if d.html = isHTML(d.contentType); d.html {
		var err error
		if d.answer, err = r.s.workers.Do(ctx, r.job(d), d.source); err != nil {
			return err
		}
		if d.answer.Refusal != nil {
			return d.answer.Refusal
		}
		d.missing = d.answer.Missing
		return nil
	}
	if refusal := detect.Refusal(r.url, d.url, d.status, d.header, nil); refusal != nil {
		return refusal
	}
	if err := accept(d.contentType); err != nil {
		return err // the server did not name the type, and it is not text
	}
	if d.truncated && strings.Contains(d.contentType, "json") {
		return fault.New(fault.TooLarge, "the file is larger than max_bytes")
	}
	d.missing = append(page.TextLacks(d.source, r.req.Expect.Contains), r.req.Expect.Selectors...)
	return nil
}

func (r *reading) job(d *document) *worker.Job {
	job := &worker.Job{
		Requested: r.url, URL: d.url, Status: d.status, Header: d.header, Marked: d.marked,
		MainContent: r.req.MainContent, Selectors: r.req.Selectors, Follow: r.how.links,
		Contains: r.req.Expect.Contains, Has: r.req.Expect.Selectors,
	}
	for _, f := range r.req.Formats {
		job.Formats = append(job.Formats, string(f))
	}
	if r.how.model {
		job.ForModel = llm.MaxPage
	}
	return job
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
		url: resp.URL, status: resp.Status, header: resp.Header, contentType: "text/html", source: resp.HTML, marked: resp.Marked,
		truncated: resp.Truncated, screenshot: resp.Screenshot,
	}, size, nil
}

// follow checks an address that the page leads to.
func (r *reading) follow(ctx context.Context, to *url.URL, route egress.Route) error {
	if err := r.s.guard.CheckURL(to); err != nil {
		return err
	}
	if wait := r.s.pacer.Paused(to.Hostname()); wait > 0 && route.Upstream == nil {
		return tooSoon(wait)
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
func (r *reading) fill(ctx context.Context, d *document) error {
	out := r.result
	out.FinalURL, out.Status, out.ContentType, out.Engine, out.Truncated = d.url.String(), d.status, d.contentType, d.engine, d.truncated
	if d.empty() {
		return fault.New(fault.EmptyPage, "the page has nothing to read")
	}
	if !d.html {
		r.fillText(d)
		return nil
	}
	if d.answer.Content == nil {
		// It looked like a shell or lacks something, and turned out to be the best there is.
		job := r.job(d)
		job.EvenShell = true
		var err error
		if d.answer, err = r.s.workers.Do(ctx, job, d.source); err != nil {
			return err
		}
	}
	r.kept = kept{links: d.answer.Follow, model: d.answer.Model, cut: d.answer.ModelCut}
	c := d.answer.Content
	out.Markdown, out.Text, out.HTML, out.Links, out.Images = c.Markdown, c.Text, c.HTML, c.Links, c.Images
	out.StructuredData, out.Forms, out.Tables, out.Selectors = c.StructuredData, c.Forms, c.Tables, c.Selectors
	out.Warnings = append(out.Warnings, d.answer.Warnings...)
	if out.Metadata = c.Metadata; out.Metadata != nil &&
		strings.Contains(strings.ToLower(strings.Join(d.header.Values("X-Robots-Tag"), ",")), "noindex") {
		out.Metadata.NoIndex = true
	}
	if r.req.wants(RawHTML) {
		out.RawHTML = &d.source
		if d.marked {
			out.RawHTML = new(page.WithoutMarks(d.source))
		}
	}
	if r.req.wants(Screenshot) {
		out.Screenshot = &d.screenshot
	}
	return nil
}

// fillText is fill for plain text, JSON and XML, which have no parts.
func (r *reading) fillText(d *document) {
	out := r.result
	text := page.CleanText(d.source)
	if r.how.model {
		r.model, r.cut = worker.Cut(text, llm.MaxPage)
	}
	for _, format := range r.req.Formats {
		switch format {
		case Markdown:
			out.Markdown = &text
		case Text:
			out.Text = &text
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
