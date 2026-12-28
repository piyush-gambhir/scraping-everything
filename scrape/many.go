package scrape

import (
	"context"
	"sync"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/crawl"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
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
	for i, url := range req.URLs {
		// Waiting costs next to nothing, so every page waits for its own host and none for another's.
		all.Go(func() {
			s.read(ctx, Request{URL: url, Options: req.Options}, true, func(r *reading) {
				mu.Lock()
				defer mu.Unlock()
				if ctx.Err() != nil {
					return
				}
				if err := emit(BatchResult{Index: i, Result: *r.result}); err != nil {
					cancel(err)
				}
			})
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
	start, err := parseURL(req.URL)
	if err != nil {
		return nil, bad("url cannot be read")
	}
	home := crawl.Normalize(start)
	started := time.Now()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	sum := &CrawlSummary{}
	frontier := crawl.Frontier{Scope: crawl.NewScope(start, req.IncludeSubdomains, req.Include, req.Exclude), MaxDepth: req.MaxDepth}
	frontier.Start(start)

	var mu sync.Mutex
	turn := sync.NewCond(&mu)
	running := 0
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
		running++
		go func() {
			one := req.Request
			one.URL = next.URL.String()
			if !fetch.SameOrigin(next.URL, home) {
				one.Headers = nil // they may hold a login for the first page's site
			}
			s.read(ctx, one, true, func(r *reading) {
				mu.Lock()
				defer mu.Unlock()
				if ctx.Err() != nil {
					return
				}
				sum.add(r.result)
				if r.result.OK {
					frontier.Seen(r.doc.url)
					if r.doc.page != nil && frontier.Scope.Contains(r.doc.url) {
						frontier.Add(next, addresses(r.doc.page.Links()))
					}
				}
				if err := emit(CrawlResult{Depth: next.Depth, Result: *r.result}); err != nil {
					cancel(err)
				}
			})
			mu.Lock()
			running--
			turn.Signal()
			mu.Unlock()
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

func addresses(links []page.Link) []string {
	out := make([]string, len(links))
	for i, l := range links {
		out[i] = l.URL
	}
	return out
}
