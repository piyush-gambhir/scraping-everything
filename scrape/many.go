package scrape

import (
	"context"
	"net/url"
	"sync"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/crawl"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

// crawlWorkers is how many pages of a crawl may be under way. The pacer decides how many of them
// really run, because most are on one host.
const crawlWorkers = 8

// Batch reads many pages with the same options and hands each result to emit as it finishes. emit
// is never called twice at once. If it returns an error, the batch stops and returns that error.
func (s *Scraper) Batch(ctx context.Context, req BatchRequest, emit func(BatchResult) error) error {
	if err := req.Validate(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var mu sync.Mutex
	var all sync.WaitGroup
	undelivered := places.NewGreedy(int64(2 * s.config.Concurrency))
	worth := &gains{}
	for i, url := range req.URLs {
		// Waiting costs next to nothing, so every page waits for its own host and none for another's.
		all.Go(func() {
			r := s.read(ctx, Request{URL: url, Options: req.Options}, how{patient: true, caller: undelivered, undelivered: undelivered, gains: worth})
			defer r.deliver()
			mu.Lock()
			defer mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			if err := emit(BatchResult{Index: i, Result: *r.result}); err != nil {
				cancel(err)
			}
		})
	}
	all.Wait()
	return context.Cause(ctx)
}

// Crawl reads a page and the pages of the same site that it leads to, nearest first. emit works as
// in Batch.
func (s *Scraper) Crawl(ctx context.Context, req CrawlRequest, emit func(CrawlResult) error) (*CrawlSummary, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	start, _ := parseURL(req.URL) // checked by Validate
	home := crawl.Normalize(start)
	started := time.Now()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	sum := &CrawlSummary{}
	worth := &gains{}
	scope := crawl.NewScope(start, req.IncludeSubdomains, req.Include, req.Exclude)
	scope.PDFs = req.IncludePDFs
	frontier := crawl.Frontier{Scope: scope, MaxDepth: req.MaxDepth}
	frontier.Start(start)

	var mu sync.Mutex
	turn := sync.NewCond(&mu)
	running, depth := 0, 0
	mu.Lock()
	for ctx.Err() == nil {
		if running >= crawlWorkers || sum.Pages+running >= req.Limit && running > 0 {
			turn.Wait()
			continue
		}
		if sum.Pages+running >= req.Limit {
			break
		}
		next, ok := frontier.Next()
		if !ok {
			if running == 0 {
				break
			}
			turn.Wait()
			continue
		}
		// All pages at this depth may run together. A slower one can still
		// supply a shorter route to a page beyond the next layer.
		for next.Depth != depth && running > 0 && ctx.Err() == nil {
			turn.Wait()
		}
		if ctx.Err() != nil {
			break
		}
		depth = next.Depth
		running++
		go func() {
			one := req.Request
			one.URL = next.URL.String()
			if !fetch.SameOrigin(next.URL, home) {
				one.Headers = nil // they may hold a login for the first page's site
			}
			r := s.read(ctx, one, how{patient: true, caller: sum, links: true, noPDF: !req.IncludePDFs, gains: worth})
			defer r.deliver()
			mu.Lock()
			defer mu.Unlock()
			defer turn.Signal()
			running--
			if ctx.Err() != nil {
				return
			}
			sum.add(r.result)
			if final, err := url.Parse(r.result.FinalURL); err == nil && (r.result.OK || r.result.Error.Code == fault.Incomplete) {
				frontier.Seen(final)
				if frontier.Scope.Contains(final) {
					frontier.Add(next, r.links)
				}
			}
			if err := emit(CrawlResult{Depth: next.Depth, Result: *r.result}); err != nil {
				cancel(err)
			}
		}()
	}
	for running > 0 {
		turn.Wait()
	}
	_, more := frontier.Next()
	sum.LimitReached = more && sum.Pages >= req.Limit
	sum.Found = frontier.Found()
	mu.Unlock()
	sum.DurationMS = time.Since(started).Milliseconds()
	return sum, context.Cause(ctx)
}

func (c *CrawlSummary) add(r *Result) {
	c.Pages++
	if r.OK {
		c.OK++
	} else {
		c.Failed++
	}
	c.Bytes += r.Usage.Bytes
	c.ProxyBytes += r.Usage.ProxyBytes
}
