package scrape

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// slowSites serves many sites that answer with a page after some time, and one that answers at once.
func slowSites(t *testing.T, sites int, after time.Duration) *testnet.Net {
	n := testnet.New(t)
	for i := range sites {
		n.Serve(t, fmt.Sprintf("s%d.example", i), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(after):
				testnet.Page(words)(w, r)
			case <-r.Context().Done():
			}
		}))
	}
	n.Serve(t, "other.example", testnet.Page(words))
	return n
}

// soon reads an ordinary page, which has to work in little time.
func soon(t *testing.T, s *Scraper, limit time.Duration) {
	t.Helper()
	ask := NewRequest("http://other.example/")
	ask.TimeoutMS = 10_000
	start := time.Now()
	if r := get(t, s, ask); !r.OK || time.Since(start) > limit {
		t.Errorf("an ordinary read got %v after %v", r.Error, time.Since(start))
	}
}

// TestLargeReadsLeaveRoom has more reads with the largest max_bytes than there are places.
func TestLargeReadsLeaveRoom(t *testing.T) {
	n := slowSites(t, 10, time.Hour)
	s := newScraper(t, n, Config{Concurrency: 8})
	ctx, cancel := context.WithCancel(t.Context())
	var all sync.WaitGroup
	for i := range 10 {
		req := NewRequest(fmt.Sprintf("http://s%d.example/", i))
		req.MaxBytes, req.RespectRobots = 20_000_000, false
		all.Go(func() { s.Scrape(ctx, req) })
	}
	time.Sleep(300 * time.Millisecond)
	soon(t, s, 2*time.Second)
	cancel()
	all.Wait()
}

// TestALargeReadGetsItsTurn asks for much memory while others go on taking a little.
func TestALargeReadGetsItsTurn(t *testing.T) {
	n := slowSites(t, 12, 300*time.Millisecond)
	s := newScraper(t, n, Config{Concurrency: 8})
	ctx, cancel := context.WithCancel(t.Context())
	var all sync.WaitGroup
	for i := range 12 {
		time.Sleep(25 * time.Millisecond) // so that they do not end together
		all.Go(func() {
			for ctx.Err() == nil {
				req := NewRequest(fmt.Sprintf("http://s%d.example/", i))
				req.RespectRobots = false
				s.Scrape(ctx, req)
			}
		})
	}
	time.Sleep(200 * time.Millisecond)
	req := NewRequest("http://other.example/")
	req.MaxBytes, req.TimeoutMS = 20_000_000, 5000
	if r := get(t, s, req); !r.OK {
		t.Errorf("got %v", r.Error)
	}
	cancel()
	all.Wait()
}

// TestManyBatchesLeaveRoom has more batches than places, and all that they read hangs.
func TestManyBatchesLeaveRoom(t *testing.T) {
	for name, robots := range map[string]bool{"pages": false, "robots.txt": true} {
		t.Run(name, func(t *testing.T) {
			n := slowSites(t, 40, time.Hour)
			s := newScraper(t, n, Config{Concurrency: 8})
			ctx, cancel := context.WithCancel(t.Context())
			var all sync.WaitGroup
			for i := range 5 {
				req := BatchRequest{Options: DefaultOptions()}
				req.RespectRobots, req.TimeoutMS = robots, 120_000
				for j := range 8 {
					req.URLs = append(req.URLs, fmt.Sprintf("http://s%d.example/", 8*i+j))
				}
				all.Go(func() { s.Batch(ctx, req, func(BatchResult) error { return nil }) })
			}
			time.Sleep(300 * time.Millisecond)
			soon(t, s, 2*time.Second)
			cancel()
			all.Wait()
		})
	}
}
