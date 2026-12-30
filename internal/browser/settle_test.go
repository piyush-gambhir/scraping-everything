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
		// What only goes on when the browser draws the page.
		"frames":     plenty + `<div id=x></div><script>let i = 0; const next = () => ++i < 8 ? requestAnimationFrame(next) : x.textContent = 'the late part'; next()</script>`,
		"transition": plenty + `<div id=x style="opacity:.5;transition:opacity .4s">&nbsp;</div><script>x.ontransitionend = () => x.textContent = 'the late part'; x.getBoundingClientRect(); x.style.opacity = 1</script>`,
		"animation":  plenty + `<div id=x>&nbsp;</div><script>x.animate([{opacity: .2}, {opacity: 1}], 400).finished.then(() => x.textContent = 'the late part')</script>`,
		"new": plenty + `<div id=x></div><script>setTimeout(() => { const e = document.createElement('p'); e.textContent = 'one more'; x.before(e);
			new IntersectionObserver(s => { if (s.some(i => i.isIntersecting)) x.textContent = 'the late part' }).observe(e) }, 300)</script>`,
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
		for _, name := range []string{"lazy", "scroll", "fade", "chain", "frames", "transition", "animation", "new", "slow"} {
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

// TestIsPatientWithAPageThatShowsNothingNew has a page that stands still for longer than others before its script does something.
// The plain read says how much was there before.
func TestIsPatientWithAPageThatShowsNothingNew(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "late.example", testnet.Page(`%s<div id=x></div><script>addEventListener('load', () => setTimeout(() => x.textContent = 'the late part', 1500))</script>`, plenty))
	n.Serve(t, "polls.example", testnet.Page(`%s<script>setInterval(() => fetch('/x?' + Math.random()).catch(() => {}), 100)</script>`, plenty))
	eachEngine(t, func(t *testing.T, e *Engine) {
		// But no more than that with one that never stops asking for something.
		busy := request(n, e, "http://polls.example/")
		busy.Had = 300
		start := time.Now()
		if _, _, err := newPool(t, 1).Read(timeout(t, 30*time.Second), busy); err != nil || time.Since(start) > 5*time.Second {
			t.Errorf("polls: %v after %v", err, time.Since(start))
		}
		r := request(n, e, "http://late.example/")
		r.Had = 300
		resp, _, err := newPool(t, 1).Read(timeout(t, 30*time.Second), r)
		if err != nil {
			t.Fatal(err)
		}
		if text, _ := textOf(t, resp); !strings.HasSuffix(text, "the late part") {
			t.Errorf("got %q", text[max(0, len(text)-60):])
		}
	})
}

// TestThePageCannotTell reads a page with and without a screenshot. Only for one of them is it drawn in full size, and the
// page must see the same in both.
func TestThePageCannotTell(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "size.example", testnet.Page(`<style>#b { width: 50vw; height: 10vh; font: 16px sans-serif } @media (max-width: 1000px), (min-resolution: 1.1dppx), (max-resolution: .9dppx) { #b { display: none } }</style>
		<div id=b>box</div><div style="height:3000px"></div><p id=x></p><script>addEventListener('load', () => setTimeout(() => {
			const r = b.getBoundingClientRect(), start = performance.now();
			const at = document.elementFromPoint(r.left + 20, r.top + 20);
			b.animate([{opacity: 0}, {opacity: 1}], 300).finished.then(a => {
				const took = performance.now() - start;
				x.textContent = [innerWidth, devicePixelRatio, screen.width, visualViewport.width, visualViewport.scale, r.width, b.offsetHeight > 0, at && at.id, took > 280 && took < 1500, document.visibilityState].join(' ')
			})
		}, 700))</script>`))
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		var seen []string
		for _, screenshot := range []bool{false, true} {
			r := request(n, e, "http://size.example/")
			r.Screenshot, r.WaitFor = screenshot, "#x:not(:empty)"
			resp, _, err := p.Read(timeout(t, 30*time.Second), r)
			if err != nil {
				t.Fatal(err)
			}
			text, _ := textOf(t, resp)
			seen = append(seen, text[strings.LastIndexByte(text, 'x')+1:])
		}
		if seen[0] != seen[1] || !strings.HasPrefix(strings.TrimSpace(seen[0]), "1280 1 ") {
			t.Errorf("got %q and with a screenshot %q", seen[0], seen[1])
		}
	})
}
