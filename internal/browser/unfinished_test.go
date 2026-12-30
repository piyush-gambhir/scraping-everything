package browser

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// TestSaysWhatDidNotCome has pages whose scripts or data fail, which can be different the next time.
func TestSaysWhatDidNotCome(t *testing.T) {
	menu := `<p>` + strings.Repeat("Bread. ", 40) + `</p>`
	n := testnet.New(t)
	fail := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/busy":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/gone":
			http.NotFound(w, r)
		default:
			panic(http.ErrAbortHandler)
		}
	}
	n.Serve(t, "other.example", http.HandlerFunc(fail))
	pages := map[string]struct {
		source string
		had    int
		warn   bool
	}{
		"busy":    {`<script>fetch('/busy')</script>`, 0, true},
		"dropped": {`<script>fetch('/dropped').catch(() => {})</script>`, 0, true},
		"reports": {`<script>fetch('/busy', {method: 'POST'}); fetch('/api/track').catch(() => {})</script>`, 300, false},
		"graphql": {`<script>fetch('/graphql', {method: 'POST'}).catch(() => {})</script>`, 0, true},
		"gone":    {`<script>fetch('/gone')</script>`, 0, false},
		// What others do not deliver only counts if the page shows nothing new.
		"script": {`<script src="http://other.example/busy"></script>`, 300, true},
		"advert": {`<script src="http://other.example/busy"></script>`, 0, false},
	}
	for name, page := range pages {
		n.Serve(t, name+".example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				fail(w, r)
				return
			}
			testnet.Page("%s", menu+page.source)(w, r)
		}))
	}
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		for name, page := range pages {
			r := request(n, e, "http://"+name+".example/")
			r.Had = page.had
			resp, _, err := p.Read(timeout(t, 30*time.Second), r)
			if err != nil {
				t.Fatal(err)
			}
			if warned(resp) != page.warn || resp.Partial != page.warn {
				t.Errorf("%s: %+v, partial %v", name, resp.Warnings, resp.Partial)
			}
		}
	})
}

func warned(resp *Response) bool {
	return slices.ContainsFunc(resp.Warnings, func(w page.Warning) bool { return w.Code == page.PageUnfinished })
}

func TestSaysWhenAPageWasNotDone(t *testing.T) {
	menu := `<p>` + strings.Repeat("Bread. ", 40) + `</p>`
	n := testnet.New(t)
	slow := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/slow" {
			w.Write([]byte("x"))
			return
		}
		select {
		case <-time.After(6 * time.Second):
		case <-r.Context().Done():
		}
	}
	serve := func(host, source string) {
		n.Serve(t, host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				slow(w, r)
				return
			}
			testnet.Page("%s", menu+source)(w, r)
		}))
	}
	n.Serve(t, "www.google-analytics.com", http.HandlerFunc(slow))
	pages := map[string]bool{
		"article": true, "poll": false, "count": false, "beacon": false, "still": false,
	}
	serve("article.example", `<script>fetch('/slow').then(r => r.text()).then(x => document.body.append('The article'))</script>`)
	serve("poll.example", `<script>setInterval(() => fetch('/quick'), 300)</script>`)
	serve("count.example", `<img src="/slow"><script>fetch('http://www.google-analytics.com/slow', {mode: 'no-cors'}); </script>`)
	serve("beacon.example", `<script>navigator.sendBeacon('/slow', 'x')</script>`)
	serve("still.example", ``)
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		for name, want := range pages {
			if name == "beacon" && e.Name == "blood" {
				continue // it says that this is an ordinary request
			}
			resp, _, err := p.Read(timeout(t, 30*time.Second), request(n, e, "http://"+name+".example/"))
			if err != nil {
				t.Fatal(err)
			}
			if got := warned(resp); got != want || resp.Partial != want {
				t.Errorf("%s: warned %v, partial %v", name, got, resp.Partial)
			}
		}
	})
}
