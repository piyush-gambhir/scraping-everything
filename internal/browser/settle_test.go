package browser

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

const plenty = `<p>A page with more than enough words on it to look finished from the first moment, although there is a lot still to come for
	readers who go on. We bake bread every morning from six, and sell it until it is gone. Our rye keeps for a week, and the white loaf is best on the day.</p>`

// TestWaitsForWhatComesLate has pages that look finished before they are.
func TestWaitsForWhatComesLate(t *testing.T) {
	n := testnet.New(t)
	for name, page := range map[string]string{
		// A part that loads when a reader comes near it.
		"lazy": plenty + `<div style="height:3000px"></div><div id=x></div><script>
			new IntersectionObserver(e => { if (e.some(i => i.isIntersecting)) fetch('/data').then(r => r.text()).then(t => x.textContent = t) }).observe(x)</script>`,
		// The same with the old event.
		"scroll": plenty + `<div style="height:3000px"></div><div id=x></div><script>
			addEventListener('scroll', () => { if (x.getBoundingClientRect().top < innerHeight + 200) fetch('/data').then(r => r.text()).then(t => x.textContent = t) }, {once: true})</script>`,
		// Text that stays invisible until a reader gets there.
		"fade": plenty + `<div style="height:3000px"></div><p id=x style="opacity:0">the late part</p><script>
			new IntersectionObserver(e => { if (e.some(i => i.isIntersecting)) x.style.opacity = 1 }).observe(x)</script>`,
		// One answer leads to the next question, with a pause between them.
		"chain": plenty + `<div id=x></div><script>fetch('/data').then(() => setTimeout(() => fetch('/data').then(r => r.text()).then(t => x.textContent = t), 400))</script>`,
		// All of it takes longer on a slow site, the pauses too.
		"slow": plenty + `<div id=x></div><script src="/slow.js"></script>`,
	} {
		n.Serve(t, name+".example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/data" {
				time.Sleep(100 * time.Millisecond)
				fmt.Fprint(w, "the late part")
				return
			}
			if r.URL.Path == "/slow.js" {
				time.Sleep(4 * time.Second)
				fmt.Fprint(w, "setTimeout(() => x.textContent = 'the late part', 850)")
				return
			}
			testnet.Page("%s", page)(w, r)
		}))
	}
	n.Serve(t, "clock.example", testnet.Page(`%s<b id=x></b><script>setInterval(() => x.textContent = '.'.repeat(Date.now() / 100 %% 4), 90)</script>`, plenty))
	n.Serve(t, "busy.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			// It is never loaded, and never without a request.
			testnet.Page(`%s<script async src="/never"></script><script>setInterval(() => fetch('/ping'), 100)</script>`, plenty)(w, r)
		case "/never":
			<-r.Context().Done()
		default:
			time.Sleep(300 * time.Millisecond)
		}
	}))
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		for _, name := range []string{"lazy", "scroll", "fade", "chain", "slow"} {
			resp, _, err := p.Read(timeout(t, 30*time.Second), request(n, e, "http://"+name+".example/"))
			if err != nil {
				t.Fatal(err)
			}
			if text, _ := textOf(t, resp); !strings.HasSuffix(text, "the late part") {
				t.Errorf("%s: got %q", name, text[max(0, len(text)-60):])
			}
		}
		// Pages that never stand still do not cost all the time there is.
		for _, name := range []string{"clock", "busy"} {
			start := time.Now()
			if _, _, err := p.Read(timeout(t, 30*time.Second), request(n, e, "http://"+name+".example/")); err != nil || time.Since(start) > 9*time.Second {
				t.Errorf("%s: %v after %v", name, err, time.Since(start))
			}
		}
	})
}
