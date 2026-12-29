package scrape

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/crawl"
	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/pace"
	"github.com/piyush-gambhir/scraping-everything/internal/sitemap"
	"github.com/piyush-gambhir/scraping-everything/internal/worker"
)

const mapTimeout = time.Minute

// Map lists the addresses of a site from its sitemaps and its home page. It reads no other page.
func (s *Scraper) Map(ctx context.Context, req MapRequest) (out *MapResult, err error) {
	err = s.MapFunc(ctx, req, func(r *MapResult) { out = r })
	return out, err
}

// MapFunc is to Map what ScrapeFunc is to Scrape.
func (s *Scraper) MapFunc(ctx context.Context, req MapRequest, use func(*MapResult)) error {
	if err := req.Validate(); err != nil {
		return err
	}
	var taken share
	defer taken.deliver()
	use(s.mapSite(ctx, req, &taken))
	return nil
}

func (s *Scraper) mapSite(ctx context.Context, req MapRequest, taken *share) *MapResult {
	ctx, cancel := context.WithTimeout(ctx, mapTimeout)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()

	out := &MapResult{URL: req.URL, URLs: []string{}}
	fail := func(err error) *MapResult {
		out.Error = fault.From(err, fault.Internal)
		return out
	}
	start, err := parseURL(req.URL)
	if err != nil {
		return fail(fault.New(fault.InvalidURL, "the address cannot be read"))
	}
	if err := s.guard.CheckURL(start); err != nil {
		return fail(err)
	}

	scope := crawl.NewScope(start, req.IncludeSubdomains, nil, nil)
	words := strings.Fields(strings.ToLower(req.Search))
	seen := map[string]bool{}
	bytes := 0
	add := func(raw string) bool {
		u, err := url.Parse(raw)
		if len(raw) > crawl.MaxAddress || err != nil || !scope.Contains(u) {
			return true
		}
		address := crawl.Normalize(u).String()
		if seen[address] || !containsAll(strings.ToLower(address), words) {
			return true
		}
		if bytes += len(address) + crawl.Overhead; len(out.URLs) >= req.Limit || bytes > crawl.MaxBytes {
			out.Truncated = true
			return false
		}
		seen[address] = true
		out.URLs = append(out.URLs, address)
		return true
	}

	direct := egress.Route{Guard: s.guard}
	rules, err := s.rules(ctx, out, start, direct)
	if other := sibling(start, err); other != nil {
		if theirs, wrong := s.rules(ctx, out, other, direct); wrong == nil {
			start, rules, err = other, theirs, nil
		}
	}
	if err != nil {
		return fail(err)
	}
	home := &url.URL{Scheme: start.Scheme, Host: start.Host, Path: "/"}
	sitemaps := []string{home.JoinPath("sitemap.xml").String(), home.JoinPath("sitemap_index.xml").String()}
	if len(rules.Sitemaps) > 0 {
		sitemaps = rules.Sitemaps
	}
	leave, err := enter(ctx, s.maps)
	if err != nil {
		return fail(err)
	}
	defer leave()
	if taken.memory, err = s.memory.Enter(ctx, out, copies*crawl.MaxBytes); err != nil {
		return fail(err)
	}
	defer func() { taken.finish(worker.Weigh(out)) }()
	sitemap.Walk(ctx, sitemaps, func(ctx context.Context, u *url.URL) []byte {
		// A site can name sitemaps on any other, and only speaks for itself.
		delay := time.Duration(0)
		if strings.EqualFold(u.Hostname(), start.Hostname()) {
			delay = rules.CrawlDelay
		}
		turn, err := s.pacer.Wait(ctx, u.Hostname(), pace.Lane{Caller: out}, delay)
		if err != nil {
			return nil
		}
		defer turn.Done()
		resp, err := s.get(ctx, fetch.Request{URL: u, MaxBytes: sitemap.MaxBytes, Route: direct})
		if err != nil || resp.Status != http.StatusOK {
			return nil
		}
		return resp.Body
	}, func(e sitemap.Entry) bool { return add(e.URL) })

	if !out.Truncated {
		page := NewRequest(home.String())
		page.Formats = []Format{Links}
		r := s.read(ctx, page, how{})
		defer r.deliver()
		out.Error = r.result.Error
		if r.result.OK {
			add(r.result.FinalURL)
			for _, l := range r.result.Links {
				if !add(l.URL) {
					break
				}
			}
		}
	}
	// The sitemaps are enough. Without them, the home page has to work.
	if len(out.URLs) > 0 {
		out.Error = nil
	}
	out.OK = out.Error == nil
	return out
}

func containsAll(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}
