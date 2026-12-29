package scrape

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// repeats is a short page whose links all repeat a long address.
func repeats(address, links int) string {
	return `<base href="/` + strings.Repeat("a", address) + `/">` + strings.Repeat("<a href=1>a</a> ", links)
}

// TestShortPageLongAnswer reads pages that once became 100 MB.
func TestShortPageLongAnswer(t *testing.T) {
	n := testnet.New(t)
	for host, page := range map[string]string{
		"links.example": repeats(6000, 18_000),
		"cells.example": `<table>` + strings.Repeat("<tr>"+strings.Repeat("<td colspan=100>", 10), 5000),
		"parts.example": `<script type="application/ld+json">[` + strings.Repeat(`{"a":0},`, 500_000) + `0]</script><p>x`,
	} {
		n.Serve(t, host, testnet.Page("%s", page))
	}
	n.Serve(t, "text.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, strings.Repeat("ordinary text at the start\n", 100)+strings.Repeat("\x01", 4_900_000))
	}))
	s := newScraper(t, n, Config{})
	for _, host := range []string{"links", "cells", "parts", "text"} {
		req := NewRequest("http://" + host + ".example/")
		req.RespectRobots = false
		req.Formats = []Format{Markdown, Text, RawHTML, Tables, StructuredData}
		r := get(t, s, req)
		raw, _ := json.Marshal(r)
		if len(raw) > 6*5_000_000 || !r.OK && code(r) != fault.TooLarge || !r.OK && r.Markdown != nil {
			t.Errorf("%s: %d MB, %v", host, len(raw)>>20, r.Error)
		}
	}
}

// TestLargePagesStillWork reads ordinary pages of nearly five megabytes in every format, and longer ones
// that are cut.
func TestLargePagesStillWork(t *testing.T) {
	if withRaceDetector {
		t.Skip("it makes this twenty times slower, and there is nothing concurrent here. The container runs it without")
	}
	n := testnet.New(t)
	fill := func(part string, size int) string { return "<h1>Start</h1>" + strings.Repeat(part, size/len(part)) }
	const prose = `<p class="text">We bake bread every morning from six, and sell it until it is gone. <a href="/rye/1">Our rye</a> keeps for a week.</p>`
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prose":
			testnet.Page("%s", fill(prose, 4_900_000))(w, r)
		case "/table":
			testnet.Page("%s", "<table>"+fill(`<tr><td class="a">first cell</td><td class="b">12.50</td><td>third one</td></tr>`, 4_900_000)+"</table>")(w, r)
		case "/huge":
			testnet.Page("%s", "<h1>Start</h1><table>"+fill(`<tr><td>one</td><td>2</td><td>3</td></tr>`, 19_000_000)+"</table>")(w, r)
		case "/cyrillic":
			w.Header().Set("Content-Type", "text/html; charset=windows-1251")
			io.WriteString(w, "<h1>Start</h1>"+strings.Repeat("<p>\xcf\xf0\xe8\xe2\xe5\xf2, \xec\xe8\xf0</p>", 200_000))
		default:
			http.NotFound(w, r)
		}
	}))
	s := newScraper(t, n, Config{})
	for path, cut := range map[string]bool{"/prose": false, "/table": false, "/huge": true, "/cyrillic": false} {
		req := NewRequest("http://a.example" + path)
		req.Formats, req.MainContent, req.TimeoutMS = Formats[:len(Formats)-1], false, 120_000
		if path == "/huge" {
			req.Formats, req.MaxBytes = []Format{Markdown}, 20_000_000
		}
		r := get(t, s, req)
		if !r.OK || r.Truncated != cut || !strings.HasPrefix(*r.Markdown, "# Start") {
			t.Errorf("%s: %v, cut %v", path, r.Error, r.Truncated)
		}
		t.Logf("%s: %d ms, weighs %.1f times max_bytes", path, r.Usage.DurationMS, float64((&reading{result: r}).weight())/float64(req.MaxBytes))
	}
}

// TestResultsThatNobodyTakes stops two batches with large results, one of them from the cache.
func TestResultsThatNobodyTakes(t *testing.T) {
	n := testnet.New(t)
	req := BatchRequest{Options: DefaultOptions()}
	req.RespectRobots = false
	for i := range 30 {
		host := fmt.Sprintf("s%d.example", i)
		n.Serve(t, host, testnet.Page("%s", repeats(1000, 15_000)))
		req.URLs = append(req.URLs, "http://"+host+"/")
	}
	n.Serve(t, "other.example", testnet.Page(words))
	s := newScraper(t, n, Config{Concurrency: 4, CacheBytes: 32 << 20})
	copies := req
	copies.MaxAgeMS = 1_000_000
	copies.URLs = nil
	first := NewRequest(req.URLs[0])
	first.Options = copies.Options
	if r := get(t, s, first); !r.OK || len(*r.Markdown) < 15_000_000 {
		t.Fatalf("got %v", r.Error)
	}
	for range 100 {
		copies.URLs = append(copies.URLs, first.URL)
	}
	before := inUse()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	for _, batch := range []BatchRequest{req, copies} {
		go func() {
			done <- s.Batch(ctx, batch, func(BatchResult) error { <-ctx.Done(); return ctx.Err() })
		}()
	}
	time.Sleep(4 * time.Second)
	debug.FreeOSMemory()
	if held := (inUse() - before) >> 20; held > 200 || s.memory.Used() > s.memory.Size() || s.large.Used() > s.large.Size() {
		t.Errorf("%d MB are held", held)
	}
	ask := NewRequest("http://other.example/")
	ask.TimeoutMS = 3000
	if r := get(t, s, ask); !r.OK {
		t.Errorf("another caller got %v", r.Error)
	}
	cancel()
	<-done
	<-done
	if s.memory.Used() != 0 || s.large.Used() != 0 || s.slots.Used() != 0 {
		t.Errorf("%d bytes and %d places were not given back", s.memory.Used(), s.slots.Used())
	}
}
