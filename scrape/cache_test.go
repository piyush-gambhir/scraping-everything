package scrape

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
	"github.com/piyush-gambhir/scraping-everything/internal/pace"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

func TestCacheWaitDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Scraper{ctx: t.Context(), cache: newCache(1 << 20), memory: places.New(memoryPerPlace), guard: &netguard.Guard{}, pacer: &pace.Pacer{PerHost: 2}}
		req := NewRequest("https://a.example/")
		req.RespectRobots = false
		req.TimeoutMS, req.MaxAgeMS = 1000, 10000
		s.cache.put(&reading{req: req, result: &Result{OK: true}})
		defer s.memory.Ask("other", memoryPerPlace).Leave()
		start := time.Now()
		r := s.read(t.Context(), req, how{})
		defer r.deliver()
		if elapsed := time.Since(start); elapsed != req.timeout() || r.result.Error == nil || r.result.Error.Code != "timeout" {
			t.Errorf("after %v: %v", elapsed, r.result.Error)
		}
	})
}

func TestCrawlNearestFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Scraper{ctx: t.Context(), cache: newCache(1 << 20), memory: places.New(memoryPerPlace), large: places.New(largeMemory)}
		const base = "https://a.example/"
		req := NewCrawlRequest(base)
		req.MaxAgeMS = 10000
		for path, links := range map[string][]string{"": {base + "a", base + "b"}, "a": {base + "x"}, "b": {base + "c"}, "c": {base + "x"}, "x": {base + "y"}, "y": nil} {
			one := req.Request
			one.URL = base + path
			r := &reading{req: one, how: how{links: true, noPDF: true}, result: &Result{OK: true, URL: one.URL, FinalURL: one.URL}, kept: kept{links: links}}
			s.cache.put(r)
			// Only A waits for the large result pool.
			if path == "a" {
				s.cache.get(r).weight = memoryPerPlace/copies + 1
			}
		}
		held := s.large.Ask("other", largeMemory)
		depths := map[string]int{}
		done := make(chan error, 1)
		go func() {
			_, err := s.Crawl(t.Context(), req, func(r CrawlResult) error { depths[r.URL] = r.Depth; return nil })
			done <- err
		}()
		synctest.Wait()
		if depths[base+"b"] != 1 || len(depths) != 2 {
			t.Errorf("while A waits: %v", depths)
		}
		held.Leave()
		if err := <-done; err != nil || depths[base+"x"] != 2 || depths[base+"y"] != 3 {
			t.Errorf("got %v, %v", depths, err)
		}
	})
}
