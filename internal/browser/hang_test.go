package browser

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

const hangs = `<script>addEventListener('load', () => setTimeout(() => { for (;;) {} }, 100))</script>`

// TestAFrameThatHangs has a normal page with frames of other sites that never let go of the processor.
func TestAFrameThatHangs(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "widget.test", testnet.Page(`<p>widget</p>`+hangs))
	n.Serve(t, "good.test", testnet.Page(`<p>friend</p>`))
	n.Serve(t, "a.example", testnet.Page("<p>%s</p>%s<iframe src='http://good.test/' width=300 height=200></iframe><p>end</p>", strings.Repeat("Bread. ", 40),
		strings.Repeat("<iframe src='http://widget.test/' width=300 height=200></iframe>", 3)))
	eachEngine(t, func(t *testing.T, e *Engine) {
		start := time.Now()
		resp, _, err := newPool(t, 1).Read(timeout(t, 25*time.Second), request(n, e, "http://a.example/"))
		took := time.Since(start)
		if err != nil {
			t.Fatalf("%v after %v", err, took)
		}
		text, _ := textOf(t, resp)
		limit := 12 * time.Second
		if e.Name == "blood" {
			limit = 20 * time.Second // it stops each script by itself after some seconds, and does not let us do it
		}
		if !strings.Contains(text, "friend") || !strings.HasSuffix(text, "end") || took > limit {
			t.Errorf("%v: %q", took, text)
		}
		if !strings.Contains(text, "widget") && !resp.Truncated {
			t.Error("nothing says that a frame is missing")
		}
	})
}

// TestAPageThatHangs gives a page much time, and it must not use it.
func TestAPageThatHangs(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", testnet.Page("<p>We bake bread.</p>"+hangs))
	eachEngine(t, func(t *testing.T, e *Engine) {
		start := time.Now()
		resp, _, err := newPool(t, 1).Read(timeout(t, 60*time.Second), request(n, e, "http://a.example/"))
		if err != nil {
			t.Fatal(err)
		}
		if text, _ := textOf(t, resp); text != "We bake bread." || time.Since(start) > 15*time.Second {
			t.Errorf("%v: %q", time.Since(start), text)
		}
	})
}

// TestNobodyKeepsABrowser gives pages more time than others would like to wait for them.
func TestNobodyKeepsABrowser(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "silent.example", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		p.pageTime = 2 * time.Second
		start := time.Now()
		_, _, err := p.Read(timeout(t, 60*time.Second), request(n, e, "http://silent.example/"))
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 10*time.Second {
			t.Errorf("got %v after %v", err, time.Since(start))
		}
	})
}
