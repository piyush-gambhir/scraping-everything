package scrape

import (
	"cmp"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/piyush-gambhir/scraping-everything/htmlpage"
	"github.com/piyush-gambhir/scraping-everything/internal/browser"
	"github.com/piyush-gambhir/scraping-everything/internal/detect"
	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/llm"
	"github.com/piyush-gambhir/scraping-everything/internal/pace"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
	"github.com/piyush-gambhir/scraping-everything/internal/robots"
	"github.com/piyush-gambhir/scraping-everything/internal/worker"
)

// robotsTimeout bounds one robots.txt, so that a slow one leaves time for the page.
const robotsTimeout = 10 * time.Second

// reading is one page on its way through the steps of docs/design.md.
type reading struct {
	s   *Scraper
	req Request
	how how
	who any // shares places with others
	share
	url     *url.URL
	started time.Time
	result  *Result
	kept
	noStore bool // the page is not to be kept: the site does not want it, or it is only a part

	proxyBytes atomic.Int64

	// A browser asks permit about a page's next address while other steps may still be running.
	mu sync.Mutex
	// asked are the ways by which robots.txt files were read. Rules can take megabytes, so a read that
	// waits does not hold on to them.
	asked map[string]egress.Route
	delay time.Duration // what the page's own robots.txt asks for
	// had is how much text the plain read had, if a browser may bring more. known is that text, if the page only has empty places.
	had   int
	known string
	// gained is true when a browser has filled them.
	gained bool
	// refused is set when the direct read was turned away because of our address.
	refused bool
}

// how says what else a caller inside this package wants of a read.
type how struct {
	// patient reads wait for their turn as long as it takes, and their time starts after that.
	// Crawls and batches are patient.
	patient bool
	// caller is the same for all reads of a batch or a crawl, so that they share places as one. A read
	// without one is a caller of its own.
	caller any
	// undelivered are the places for pages that are being read or whose results the caller has not
	// taken yet.
	undelivered *places.Places
	// links asks for the addresses that the page links to, for a crawl.
	links bool
	// noPDF refuses PDF files before they are downloaded.
	noPDF bool
	// model asks for the page as a model should see it.
	model bool
	// gains is what browsers have brought for pages with empty places. The reads of a crawl or a batch share it.
	gains *gains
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
	html        bool      // and not plain text or JSON
	pdf         bool      // source is the file, and answer what is in it
	mark        page.Mark // what a browser wrote its marks with
	truncated   bool
	screenshot  string
	warnings    []Warning // of the browser
	stuck       bool      // its scripts had to be stopped
	// partial is true when something is missing or uncertain that may be there the next time.
	partial bool
	// compared is true for a plain read that was better than what a browser brought.
	compared bool
	// missing is what the caller expects and the document lacks.
	missing []string
	// unchanged is true when the site says that the caller knows this version. Then there is no source.
	unchanged bool
	// answer is what the page holds, if it is HTML or a PDF.
	answer *worker.Answer
}

// score says how much there is to read, and how much there is at all. It compares two versions of one page.
func (d *document) score() (seen, all int) {
	if d.answer == nil {
		return len(d.source), len(d.source)
	}
	seen = d.answer.Characters + 20*d.answer.Links
	return seen, seen + d.answer.Hidden
}

func (d *document) shell() bool { return d.html && d.answer.Shell }

// doubt is why this is probably not the page that was asked for, or nil.
func (d *document) doubt() *fault.Error {
	if d.answer == nil {
		return nil
	}
	return d.answer.Doubt
}

// lacks reports whether the page can be read, but has empty places that a browser may fill.
func (d *document) lacks() bool { return d.engine == HTTP && d.html && d.answer.Lacks }

// wanting reports whether a browser is likely to bring something that is not here.
func (d *document) wanting() bool {
	return !d.pdf && !d.unchanged && d.doubt() == nil && (d.shell() || len(d.missing) > 0)
}

// betterThan compares two versions of one page. The first thing that counts is what the caller expects.
func (d *document) betterThan(other *document) bool {
	if len(d.missing) != len(other.missing) {
		return len(d.missing) < len(other.missing)
	}
	seen, all := d.score()
	before, allBefore := other.score()
	if d.mark != "" && other.mark == "" {
		// A browser knows what is hidden, and what scripts have changed. It may still have been given less.
		return all*10 >= allBefore*9 || seen*10 > before*11 || before == 0
	}
	return seen*10 > before*11 || all*10 > allBefore*11 || before == 0
}

func (d *document) empty() bool {
	return d.answer != nil && d.answer.Characters == 0 && d.answer.Images == 0 && d.screenshot == ""
}

// read reads one page. The request must be valid. The result takes memory until it is delivered.
func (s *Scraper) read(ctx context.Context, req Request, how how) *reading {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()

	r := &reading{s: s, req: req, how: how, started: time.Now(), asked: map[string]egress.Route{}}
	r.who = places.Many{Caller: how.caller}
	if how.caller == nil {
		r.who = r
	}
	r.result = &Result{URL: req.URL, FetchedAt: r.started.UTC(), Warnings: []Warning{}, Attempts: []Attempt{}}
	defer func() {
		r.compare()
		r.finish(r.weight())
	}()
	if !how.patient {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, req.timeout())
		defer stop()
	}
	if s.fromCache(ctx, r) {
		return r
	}

	err := ctx.Err()
	if err == nil {
		err = r.run(ctx)
	}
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
			// The message for the caller says nothing about the cause.
			slog.Error("read failed", "host", host, "error", cmp.Or(errors.Unwrap(r.result.Error), err))
		}
	} else {
		r.result.OK = true
		s.cache.put(r)
	}
	return r
}

// compare leaves out the content if the caller has it. The warnings stay, because they also name what nobody has
// read, and so cannot compare.
func (r *reading) compare() {
	old := r.result
	same := r.req.IfHash != "" && old.ContentHash == r.req.IfHash ||
		old.Cached && r.req.ETag != "" && old.ETag == r.req.ETag // the site would say so
	if !old.OK || !same {
		return
	}
	r.result = &Result{
		OK: true, URL: old.URL, FinalURL: old.FinalURL, Status: old.Status, ContentType: old.ContentType, Engine: old.Engine,
		FetchedAt: old.FetchedAt, Truncated: old.Truncated, Cached: old.Cached, ContentHash: old.ContentHash,
		ETag: old.ETag, LastModified: old.LastModified, Unchanged: true,
		Warnings: old.Warnings, Attempts: old.Attempts, Usage: old.Usage,
	}
	r.kept = kept{}
}

// run waits for a place and reads the page.
func (r *reading) run(ctx context.Context) (err error) {
	defer func() {
		// The decoders meet pages that nobody has tried them on.
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	u, err := parseURL(r.req.URL)
	if err != nil {
		return fault.New(fault.InvalidURL, "the address cannot be read")
	}
	r.url = u
	if err := r.s.guard.CheckURL(u); err != nil {
		return err
	}

	first, second, err := r.routes()
	if err != nil {
		return err
	}
	err = r.permit(ctx, u, *first)
	// Headers of the caller are for the origin that it named.
	if other := sibling(u, err); other != nil && len(r.req.Headers) == 0 && r.permit(ctx, other, *first) == nil {
		u, r.url, err = other, other, nil
	}
	if err != nil && !(r.wasRefused() && second != nil) {
		return err
	}

	// With an error, only the proxy is left to try.
	if err := r.turn(ctx, err != nil || first.Upstream != nil); err != nil {
		return err
	}
	if first.Upstream != nil {
		// Others may have used up the limit while this read waited. One that has begun is not stopped.
		if err := r.s.proxyBudget(); err != nil {
			return err
		}
	}
	if r.how.patient {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.req.timeout())
		defer cancel()
	}

	var doc *document
	if err == nil {
		doc, err = r.climb(ctx, *first)
		// Without a robots.txt to read, this is where a name turns out to be the wrong one.
		if other := sibling(u, err); other != nil && len(r.req.Headers) == 0 && r.permit(ctx, other, *first) == nil {
			r.giveBack()
			u, r.url = other, other
			if err := r.turn(ctx, first.Upstream != nil); err != nil {
				return err
			}
			doc, err = r.climb(ctx, *first)
		}
	}
	if err != nil && r.wasRefused() && second != nil && r.s.proxyBudget() == nil {
		if wait := r.s.pacer.Paused(u.Hostname(), r.lane(true)); wait > 0 {
			return tooSoon(wait)
		}
		if doc, err = nil, r.permit(ctx, u, *second); err == nil {
			doc, err = r.climb(ctx, *second)
		}
	}
	if err != nil {
		return err
	}
	// With these errors the caller gets the content as well, to see what is there instead.
	if err := r.fill(ctx, doc); err != nil {
		return err
	}
	if doubt := doc.doubt(); doubt != nil {
		return doubt
	}
	if len(doc.missing) == 0 {
		return nil
	}
	incomplete := fault.New(fault.Incomplete, "the page lacks something that was expected")
	incomplete.Missing = doc.missing
	return incomplete
}

// sibling is where the page probably is when nobody answers at its address as it was written: at https if
// only http fails to connect, and with or without "www." if the name does not exist or its certificate is
// for the other one. Browsers do most of this too. It is nil if there is no such place.
func sibling(u *url.URL, err error) *url.URL {
	other := *u
	var connect bool
	for e := err; e != nil; e = errors.Unwrap(e) {
		f, ok := e.(*fault.Error)
		connect = connect || ok && f.Code == fault.ConnectFailed && !errors.Is(f, fetch.ErrCutOff)
	}
	_, mismatch := errors.AsType[x509.HostnameError](err)
	dns, _ := errors.AsType[*net.DNSError](err)
	switch {
	case u.Port() != "":
		return nil
	case connect && u.Scheme == "http":
		other.Scheme = "https"
	case mismatch, dns != nil && dns.IsNotFound:
		if bare, ok := strings.CutPrefix(u.Host, "www."); ok {
			other.Host = bare
		} else if owner, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(u.Host)); err == nil && owner == strings.ToLower(u.Host) {
			other.Host = "www." + u.Host
		} else {
			return nil
		}
	default:
		return nil
	}
	return &other
}

// tooSoon is the error for a site that wants no read yet.
func tooSoon(in time.Duration) *fault.Error {
	e := fault.Wrap(&pace.Later{In: in}, fault.RateLimited, "the site asks for a longer pause between two reads")
	e.RetryAfterMS = in.Milliseconds()
	return e
}

// obey keeps to a Retry-After, for every read of the lane. It returns the wait in the header.
func (s *Scraper) obey(host string, lane pace.Lane, header http.Header) time.Duration {
	wait := retryAfter(header.Get("Retry-After"), time.Now())
	if wait > 0 {
		s.pacer.Pause(host, lane, wait)
	}
	return wait
}

func (r *reading) lane(proxied bool) pace.Lane { return pace.Lane{Caller: r.who, Proxied: proxied} }

// obey is for an answer to this read.
func (r *reading) obey(host string, proxied bool, header http.Header) time.Duration {
	lane := pace.Lane{Proxied: proxied}
	if len(r.req.Headers) > 0 {
		// It may be about a login in the headers, which others do not send. Only the rest of the batch or
		// crawl does.
		if r.how.caller == nil {
			return retryAfter(header.Get("Retry-After"), time.Now())
		}
		lane.Caller = r.who
	}
	return r.s.obey(host, lane, header)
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

// turn waits for the site and for everything that is shared with other reads.
func (r *reading) turn(ctx context.Context, proxied bool) (err error) {
	for {
		if r.share.turn, err = r.wait(ctx, proxied); err != nil {
			return err
		}
		if r.takePlaces(over) == nil {
			return nil
		}
		// Others may want this site while we wait for a place, so they go first.
		r.share.turn.GiveBack()
		r.share.turn = nil
		if err := r.takePlaces(ctx); err != nil {
			return err
		}
		// Now others wait for our place, so the site has to be ready soon.
		soon, cancel := context.WithTimeout(ctx, time.Second)
		r.share.turn, err = r.wait(soon, proxied)
		cancel()
		if err == nil {
			return nil
		}
		r.deliver()
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

// wait waits until the site may be read.
func (r *reading) wait(ctx context.Context, proxied bool) (*pace.Turn, error) {
	turn, err := r.s.pacer.Wait(ctx, r.url.Hostname(), r.lane(proxied), r.delay)
	if later, ok := errors.AsType[*pace.Later](err); ok {
		return nil, tooSoon(later.In)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, fault.New(fault.RateLimited, "other reads of this site are still waiting for their turn")
	}
	return turn, err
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
	if before, ok := r.asked[origin(u)]; ok {
		route = before
	}
	r.mu.Unlock()
	rules, err := r.s.rules(ctx, r.who, u, route)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.refused = r.refused || route.Upstream == nil && refusedByAddress(fault.From(err, fault.Internal))
		return err
	}
	r.asked[origin(u)] = route
	if origin(u) == origin(r.url) {
		r.delay = rules.CrawlDelay
	}
	if !rules.Allowed(u) {
		return fault.New(fault.RobotsDisallowed, "robots.txt does not allow %s", u.Path)
	}
	return nil
}

func (s *Scraper) rules(ctx context.Context, who any, u *url.URL, route egress.Route) (*robots.Rules, error) {
	return s.robots.Rules(ctx, who, u, route.Upstream != nil, func(ctx context.Context, u *url.URL) (int, []byte, error) {
		ctx, cancel := context.WithTimeout(ctx, robotsTimeout)
		defer cancel()
		resp, err := s.get(ctx, fetch.Request{URL: u, MaxBytes: robots.MaxBytes, Route: route})
		if err != nil {
			return 0, nil, err
		}
		if resp.Truncated && len(resp.Body) < robots.MaxBytes {
			// What is missing may forbid something.
			return 0, nil, fault.New(fault.ConnectFailed, "robots.txt came only in part")
		}
		if resp.Status == http.StatusTooManyRequests || resp.Status == http.StatusServiceUnavailable {
			s.obey(u.Hostname(), pace.Lane{Proxied: route.Upstream != nil}, resp.Header)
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
		try := doc.wanting()
		if !try && r.fills(doc) && len(rungs) > 0 {
			host := doc.url.Hostname()
			if try = r.how.gains.start(ctx, host); try {
				defer func() { r.how.gains.done(host, r.gained) }()
				r.result.Attempts[len(r.result.Attempts)-1].Outcome = NeedsBrowser
			}
		}
		if !try || r.req.Engine == HTTP || r.req.Render == Never || len(rungs) == 0 && !doc.shell() {
			return doc, nil
		}
		if len(rungs) == 0 {
			return keepShell(doc, fault.New(fault.BrowserUnavailable, "the page needs a browser and none is installed"))
		}
		plain = doc
		if doc.html && doc.answer.Frames == 0 {
			r.had, r.known = doc.answer.Characters, doc.answer.Text
		}
	}
	if len(rungs) == 0 {
		return nil, fault.New(fault.BrowserUnavailable, "no browser is installed")
	}

	best := plain
	var last error
	partial, opened := false, false
	for i, engine := range rungs {
		doc, err := r.try(ctx, engine, route, i < len(rungs)-1)
		opened = opened || err == nil
		if err != nil {
			last = err
			if !worthAnotherBrowser(err) || ctx.Err() != nil {
				break
			}
			continue
		}
		partial = partial || doc.partial
		if doc.doubt() != nil || best == nil || doc.betterThan(best) {
			best = doc
		}
		if !doc.wanting() {
			break
		}
	}
	if plain != nil && plain.lacks() && !plain.wanting() {
		// The page was there without a browser, so nothing that happened in one takes anything from it.
		r.gained = best != plain && best.doubt() == nil && best.answer.Adds
		if best != plain && best.doubt() == nil && !r.gained {
			best = plain
		}
		plain.compared = opened && !partial
		return best, nil
	}
	if best == plain && plain != nil {
		plain.compared = opened
		plain.partial = plain.partial || partial || last != nil // a browser may bring more the next time
	}
	switch {
	case best == nil, last != nil && best.empty():
		return nil, last // an empty page says nothing about the reason
	case best == plain && last != nil && plain.shell():
		return keepShell(plain, last)
	}
	return best, nil
}

// fills reports whether the caller wants a browser for empty places.
func (r *reading) fills(d *document) bool {
	return r.req.FillGaps && r.req.Render == Auto && r.req.Engine == AutoEngine && d.doubt() == nil && d.lacks()
}

// keepShell decides what a shell is worth when no browser could open it. Some short pages only look
// like one.
func keepShell(doc *document, err error) (*document, error) {
	if doc.answer.EmptyRoot && doc.answer.Characters < 1000 || doc.answer.Characters < 50 {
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
			f.RetryAfterMS = r.obey(doc.url.Hostname(), attempt.Proxied, doc.header).Milliseconds()
		}
		err = f
		attempt.Outcome = string(f.Code)
		if !attempt.Proxied {
			r.mu.Lock()
			r.refused = refusedByAddress(f) || doc != nil && doc.status == http.StatusForbidden && f.Code == fault.Blocked
			r.mu.Unlock()
		}
	case doc.doubt() != nil:
		attempt.Outcome = string(doc.doubt().Code)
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
	if d.unchanged {
		return nil
	}
	if d.status == http.StatusPartialContent && d.engine != HTTP {
		// A browser gives us the DOM, so we cannot verify the downloaded length.
		if _, err := fetch.RangeSize(d.header); err != nil {
			return err
		}
		d.truncated, d.partial = true, true
	}
	d.html, d.pdf = isHTML(d.contentType), d.contentType == pdfType
	if d.pdf {
		if refusal := detect.Refusal(d.status, d.header, nil); refusal != nil {
			return refusal
		}
		if r.how.noPDF {
			return noPDF()
		}
		if d.truncated {
			// The list of what is in it comes last.
			return fault.New(fault.TooLarge, "the PDF is larger than max_bytes, or came only in part")
		}
	}
	if d.html || d.pdf {
		if err := r.process(ctx, d, false); err != nil {
			return err
		}
		if d.stuck && d.empty() {
			return fault.New(fault.BrowserFailed, "the page's scripts kept the browser busy, and there was nothing to read when they were stopped")
		}
		return nil
	}
	if refusal := detect.Refusal(d.status, d.header, nil); refusal != nil {
		return refusal
	}
	if err := accept(d.contentType); err != nil {
		return err // the server did not name the type, and it is not text
	}
	if d.truncated && strings.Contains(d.contentType, "json") {
		return fault.New(fault.TooLarge, "the file is larger than max_bytes, or came only in part")
	}
	d.missing = append(page.TextLacks(d.source, r.req.Expect.Contains), r.req.Expect.Selectors...)
	return nil
}

func (r *reading) process(ctx context.Context, d *document, evenShell bool) error {
	job := r.job(d)
	job.EvenShell = evenShell
	answer, err := r.s.workers.Do(ctx, r.who, job, d.source)
	if err != nil {
		return err
	}
	if answer.Refusal != nil {
		return answer.Refusal
	}
	d.answer, d.missing = answer, answer.Missing
	return nil
}

func (r *reading) job(d *document) *worker.Job {
	job := &worker.Job{
		Requested: r.url, URL: d.url, Status: d.status, Header: d.header, Mark: d.mark, PDF: d.pdf, Robot: robots.Token(r.s.config.UserAgent),
		MainContent: r.req.MainContent, NoFrames: !r.req.Frames, Selectors: r.req.Selectors, Follow: r.how.links, Known: r.known, HashKey: r.req.hashKey(),
		Contains: r.req.Expect.Contains, Has: r.req.Expect.Selectors,
	}
	for _, f := range r.req.Formats {
		job.Formats = append(job.Formats, string(f))
	}
	if r.how.model {
		job.ForModel = llm.MaxPage
	}
	job.MaxAnswer = r.req.maxAnswer()
	if r.req.wants(RawHTML) && !d.pdf {
		job.MaxAnswer = max(1, job.MaxAnswer-worker.Weigh(d.source))
	}
	return job
}

func (r *reading) download(ctx context.Context, route egress.Route) (*document, int64, error) {
	resp, err := r.s.get(ctx, fetch.Request{
		URL: r.url, Headers: r.req.conditions(), MaxBytes: r.req.MaxBytes, Route: route, Accept: r.accept,
		OnRedirect: func(ctx context.Context, to *url.URL) error { return r.follow(ctx, to, route) },
	})
	if resp == nil {
		return nil, 0, err
	}
	doc := &document{
		url: resp.URL, status: resp.Status, header: resp.Header, truncated: resp.Truncated, partial: resp.Broken,
		contentType: mediaType(resp.Header.Get("Content-Type"), resp.Body),
	}
	if asked := r.req.conditions(); resp.Status == http.StatusNotModified && resp.Asked &&
		(asked["If-None-Match"] != "" || asked["If-Modified-Since"] != "") {
		doc.unchanged, doc.contentType = true, ""
	}
	if err == nil && doc.contentType == pdfType {
		doc.source = string(resp.Body)
	} else if err == nil {
		// In UTF-8, a page is up to twice as long as in other alphabets' own encodings. Nonsense gets longer.
		var cut bool
		doc.source, cut = worker.Cut(resp.Text(), 2*int(r.req.MaxBytes))
		doc.truncated = doc.truncated || cut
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
		Engine: installed, URL: r.url, Caller: r.who, Route: route, Headers: r.req.Headers, MaxBytes: r.req.MaxBytes,
		Had: r.had, WaitFor: r.req.WaitFor, Scroll: r.req.Scroll, NoFrames: !r.req.Frames, Screenshot: r.req.wants(Screenshot),
		OnNavigate: func(ctx context.Context, to *url.URL) error { return r.follow(ctx, to, route) },
		OnFrame:    func(ctx context.Context, to *url.URL) error { return r.frame(ctx, to, route) },
	})
	if err != nil {
		return nil, size, err
	}
	// Whatever the browser opened, it shows it as HTML.
	return &document{
		url: resp.URL, status: resp.Status, header: resp.Header, contentType: "text/html", source: resp.HTML, mark: resp.Mark,
		truncated: resp.Truncated, screenshot: resp.Screenshot, warnings: resp.Warnings, stuck: resp.Stuck, partial: resp.Partial,
	}, size, nil
}

// follow checks an address that the page leads to.
func (r *reading) follow(ctx context.Context, to *url.URL, route egress.Route) error {
	if err := r.s.guard.CheckURL(to); err != nil {
		return err
	}
	if wait := r.s.pacer.Paused(to.Hostname(), r.lane(route.Upstream != nil)); wait > 0 {
		return tooSoon(wait)
	}
	return r.permit(ctx, to, route)
}

// frame waits until a page may show a page of another site in a frame. That is a read of the other site like any
// other, for its robots.txt and its pace.
func (r *reading) frame(ctx context.Context, to *url.URL, route egress.Route) error {
	if err := r.s.guard.CheckURL(to); err != nil {
		return err
	}
	var delay time.Duration
	if r.req.RespectRobots {
		rules, err := r.s.rules(ctx, r.who, to, route)
		if err != nil {
			return err
		}
		if !rules.Allowed(to) {
			return fault.New(fault.RobotsDisallowed, "robots.txt does not allow %s", to.Path)
		}
		delay = rules.CrawlDelay
	}
	turn, err := r.s.pacer.Wait(ctx, to.Hostname(), r.lane(route.Upstream != nil), delay)
	if err != nil {
		return err
	}
	// The browser may be done with the page long before it is closed, so nobody waits for that.
	turn.Done()
	return nil
}

// mediaType is what a file is. Its first bytes count when the server does not say, says something that
// is no type, or calls a file a text that is none.
func mediaType(header string, body []byte) string {
	named, params, _ := mime.ParseMediaType(header)
	found, _, _ := mime.ParseMediaType(http.DetectContentType(body))
	switch {
	case !strings.Contains(named, "/"), found == pdfType && named != pdfType:
		return found
	case accept(named) != nil || accept(found) == nil:
		return named
	case found == "application/octet-stream" && (isHTML(named) || strings.HasPrefix(strings.ToLower(params["charset"]), "utf-16")):
		return named // it only has a few odd characters
	}
	return found
}

const pdfType = "application/pdf"

func isHTML(media string) bool { return media == "text/html" || media == "application/xhtml+xml" }

// accept refuses files before they are downloaded. Many servers do not know the type of a PDF, so its name
// counts too.
func (r *reading) accept(at *url.URL, contentType string) error {
	media, _, _ := mime.ParseMediaType(contentType)
	unknown := media == "application/octet-stream" || media == "binary/octet-stream"
	switch {
	case media != pdfType && !(unknown && strings.EqualFold(path.Ext(at.Path), ".pdf")):
		return accept(contentType)
	case r.how.noPDF:
		return noPDF()
	}
	return nil
}

func noPDF() error {
	return fault.New(fault.UnsupportedContent, "a crawl reads PDF files only with include_pdfs")
}

// accept says which types are text. An unnamed type is looked at later.
func accept(contentType string) error {
	media, _, _ := mime.ParseMediaType(contentType)
	switch {
	case !strings.Contains(media, "/"), strings.HasPrefix(media, "text/"), strings.HasSuffix(media, "+xml"), strings.HasSuffix(media, "+json"):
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
	r.noStore = d.partial || strings.Contains(strings.ToLower(strings.Join(d.header.Values("Cache-Control"), ",")), "no-store")
	if d.unchanged {
		out.Unchanged = true
		out.ETag = cmp.Or(d.header.Get("ETag"), r.req.ETag)
		out.LastModified = cmp.Or(d.header.Get("Last-Modified"), r.req.LastModified)
		return nil
	}
	if d.empty() && d.doubt() == nil {
		return fault.New(fault.EmptyPage, "the page has nothing to read")
	}
	defer func() {
		// Whoever compares them next time must not take half a page or a wrong one for the page.
		if d.partial || d.doubt() != nil || len(d.missing) > 0 {
			r.result.ContentHash = ""
			return
		}
		// These stand for what was downloaded. Whoever has less than the whole page should not send them back.
		if d.engine == HTTP && !d.shell() && !r.result.Truncated {
			r.result.ETag, r.result.LastModified = d.header.Get("ETag"), d.header.Get("Last-Modified")
		}
	}()
	if d.answer == nil {
		if r.fillText(d); r.weight() > r.req.maxAnswer() {
			r.result = &Result{URL: out.URL, FetchedAt: out.FetchedAt, Warnings: out.Warnings, Attempts: out.Attempts, Usage: out.Usage,
				FinalURL: out.FinalURL, Status: out.Status, ContentType: out.ContentType, Engine: out.Engine}
			return fault.New(fault.TooLarge, "the file's content is longer than we take on")
		}
		return nil
	}
	if d.answer.Content == nil {
		// It looked like a shell or lacks something, and turned out to be the best there is.
		if err := r.process(ctx, d, true); err != nil {
			return err
		}
	}
	out.Truncated = out.Truncated || d.answer.Cut
	r.kept = kept{links: d.answer.Follow, model: d.answer.Model, cut: d.answer.ModelCut}
	out.ContentHash = d.answer.Hash
	c := d.answer.Content
	out.Markdown, out.Text, out.HTML, out.Links, out.Images = c.Markdown, c.Text, c.HTML, c.Links, c.Images
	out.StructuredData, out.Forms, out.Tables, out.Selectors = c.StructuredData, c.Forms, c.Tables, c.Selectors
	out.Details = c.Details
	out.Warnings = append(append(out.Warnings, d.answer.Warnings...), d.warnings...)
	if d.engine == HTTP && d.html && !d.compared && (d.shell() || d.answer.Gaps > 0) {
		out.Warnings = append(out.Warnings, Warning{Code: page.MayNeedBrowser, Count: d.answer.Gaps,
			Message: "no browser has opened the page, and its HTML looks as if scripts bring more of it. Use render: always to be sure"})
	}
	if out.Metadata = c.Metadata; out.Metadata != nil {
		out.Metadata.NoIndex = out.Metadata.NoIndex || r.noIndex(d)
	}
	if r.req.wants(RawHTML) {
		out.RawHTML = &d.source
		switch {
		case d.mark != "":
			out.RawHTML = new(d.mark.Clean(d.source))
		case d.pdf:
			out.RawHTML = new(string)
		}
	}
	if r.req.wants(Screenshot) {
		out.Screenshot = &d.screenshot
	}
	return nil
}

// noIndex reports whether the answer itself asks not to be listed.
func (r *reading) noIndex(d *document) bool {
	return robots.NoIndex(d.header.Values("X-Robots-Tag"), robots.Token(r.s.config.UserAgent))
}

// fillText is fill for plain text, JSON and XML, which have no parts.
func (r *reading) fillText(d *document) {
	out := r.result
	text := page.CleanText(d.source)
	if len(r.req.Formats) > 0 {
		out.ContentHash = worker.Hash(r.req.hashKey(), text)
	}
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
			out.Metadata = &Metadata{NoIndex: r.noIndex(d)}
		case StructuredData:
			out.StructuredData = []any{}
		case Forms:
			out.Forms = []Form{}
		case Tables:
			out.Tables = []Table{}
		case DetailsFormat:
			if empty, err := htmlpage.Parse("", out.FinalURL); err == nil {
				out.Details = empty.Details()
			}
		}
	}
	if len(r.req.Selectors) > 0 {
		out.Selectors = map[string][]string{}
		for name := range r.req.Selectors {
			out.Selectors[name] = []string{}
		}
	}
}
