package browser

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// TestPagesCannotTouchTheMarks has pages that fight for their hidden text. Each has "yes" where a visitor
// sees it, and "no" where nobody does.
func TestPagesCannotTouchTheMarks(t *testing.T) {
	const script = `<p id=no class=h>no</p><script>const no = document.getElementById('no'), put = (e, ...parts) => { e.append(...parts); return e },
		make = (name, ...parts) => put(document.createElement(name), ...parts), hidden = e => { e.className = 'h'; return e };`
	pages := map[string]string{
		"a hidden frame body":     `<iframe srcdoc="<body hidden><p>no</p></body>"></iframe>`,
		"a slot that is none":     `<math><slot></slot></math><p class=h>no</p>`,
		"an element that watches": `<x-w class=h>no</x-w><script>customElements.define('x-w', class extends HTMLElement { static observedAttributes = ['data-scrape-hidden']; attributeChangedCallback(n, o, v) { if (v) this.removeAttribute(n) } })</script>`,
		"an observer":             script + `new MutationObserver(l => l.forEach(m => { no.className = 'h'; no.removeAttribute(m.attributeName) })).observe(no, {attributes: true})</script>`,
		"a mark of its own":       script + `no.setAttributeNS(null, 'DATA-SCRAPE-HIDDEN', 'text')</script>`,
		"a mark on what is seen":  `<p data-scrape-hidden=all>yes</p>`,
		"a frame of its own":      `<iframe id=f src="/x" style="display:none"></iframe><script>f.setAttributeNS(null, 'DATA-SCRAPE-FRAME', '<p>no</p>')</script>`,
		"a dead shadow root":      `<div id=d></div><script>d.innerHTML = '<template shadowrootmode=open>no</template>yes'</script>`,
		"a named slot in reverse": `<div id=d><b id=yes>es</b><b>y</b>no</div><script>const r=d.attachShadow({mode:"open",slotAssignment:"manual"});
			r.innerHTML="<slot name=word>no</slot>";r.firstChild.assign(d.children[1],d.children[0])</script>`,
		"slots by hand in another": `<div id=d><b id=yes>yes</b>no</div><script>const r=d.attachShadow({mode:"open",slotAssignment:"manual"});
			r.innerHTML="<p id=i><slot></slot></p><slot id=last></slot>";const i=r.getElementById("i").attachShadow({mode:"open",slotAssignment:"manual"});
			i.innerHTML="<slot></slot>";i.firstChild.assign(r.querySelector("slot"));r.querySelector("slot").assign(yes);
			const p=document.createElement("p");p.className="h";p.textContent="no";document.body.append(p)</script>`,
		"a frame that cuts off": `<iframe srcdoc="<body style='overflow:hidden;height:0;margin:0'><p style='position:absolute'>yes</p></body>" width=300 height=200></iframe>`,
		"a slot given by hand": `<div id=d>no</div><script>const r = d.attachShadow({mode: 'open', slotAssignment: 'manual'}); r.innerHTML = '<slot></slot>'
			const b = document.createElement('b'); b.textContent = 'yes'; d.append(b); r.firstChild.assign(b)</script>`,
		"a paragraph in one":   script + `document.body.append(hidden(make('p', make('div', 'no'))))</script>`,
		"text in a table":      script + `document.body.append(hidden(make('table', 'no', make('tr', 'no'))))</script>`,
		"a comment that ends":  script + `document.body.append(document.createComment('--><p>no</p>'), document.createComment('><p>no</p>'))</script>`,
		"a script that ends":   script + `document.body.append(make('style', '</style><p>no</p>'), make('noscript', '</noscript><p>no</p>'), make('xmp', '</xmp>'), hidden(make('xmp', '</xmp>no')))</script>`,
		"a title in a title":   script + `document.body.append(hidden(make('title', make('title', 'x'), 'no')))</script>`,
		"a plain text":         script + `document.body.append(make('plaintext', 'yes'), hidden(make('p', 'no')))</script>`,
		"a name that is none":  script + `document.body.append(hidden(make('_x', 'no')))</script>`,
		"a script in a script": script + `document.body.append(make('script', '<!--<scr' + 'ipt>'), hidden(make('p', 'no', make('script', '1'), 'no')))</script><b>yes</b>`,
		"what others read":     script + `document.body.append(make('noscript', '<img alt="</noscript><p>no</p>">'))</script>`,
		"a part of React's":    `<!--$?--><template id="B:0"></template><!--/$--><div class=h id="S:0">no</div>`,
		"a box of no height":   `<div style="height:0;overflow:hidden"><p>no</p><iframe srcdoc="<p>no" width=300 height=200></iframe></div><div style="width:0;overflow:clip">no</div>`,
		"a scale of nothing":   `<div style="transform:scale(0)">no</div><div style="scale:0">no</div><div style="transform:scaleY(0)">no</div>`,
		"closed details":       `<details><summary>Q</summary><ol><li>yes</ol><p class=h>no</p></details>`,
		"what a bar says":      `<progress>no</progress><meter>no</meter>`,
		"content that is off":  `<div style="content-visibility:hidden">no</div>`,
		"a drawing of its own": script + `document.body.append(document.createElementNS('http://www.w3.org/2000/svg', 'p'));document.body.lastChild.append('no')</script>`,
	}
	n := testnet.New(t)
	paths := map[string]string{}
	filler := strings.Repeat("Bread. ", 30) // a page with less is waited for
	for name, source := range pages {
		host := fmt.Sprintf("p%d.example", len(paths))
		paths[name] = "http://" + host + "/"
		n.Serve(t, host, testnet.Page("<title>x</title><style>.h{display:none}</style><p>%s</p>%s", filler, source))
		n.Serve(t, "in-"+host, testnet.Page(`<p>%s</p><iframe src="http://%s/" width=600 height=400></iframe>`, filler, host))
	}
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 4)
		var all sync.WaitGroup
		for name, address := range paths {
			for where, address := range map[string]string{"": address, " in a frame": strings.Replace(address, "//", "//in-", 1)} {
				all.Go(func() {
					r := request(n, e, address)
					r.Caller = address
					resp, _, err := p.Read(timeout(t, 60*time.Second), r)
					if err != nil {
						t.Errorf("%s%s: %v", name, where, err)
						return
					}
					text, _ := textOf(t, resp)
					text = strings.ReplaceAll(text, "Bread. ", "")
					if strings.Contains(text, "no") || strings.Contains(text, "yes") != strings.Contains(pages[name], "yes") {
						t.Errorf("%s%s: got %q", name, where, text)
					}
				})
			}
		}
		all.Wait()
	})
}

// TestWhenHiddenTextCannotBeFound breaks our own script, because no page is known that can.
func TestWhenHiddenTextCannotBeFound(t *testing.T) {
	before := findHidden
	t.Cleanup(func() { findHidden = before })
	findHidden += "if (location.pathname === '/broken') throw 1;"
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			testnet.Page(`<style>.h{display:none}</style><p>text</p><p class=h>no</p>`)(w, r)
			return
		}
		testnet.Page(`<p>start</p><iframe src="/broken" width=300 height=200></iframe>`)(w, r)
	}))
	eachEngine(t, func(t *testing.T, e *Engine) {
		p := newPool(t, 1)
		resp, _, err := p.Read(timeout(t, 30*time.Second), request(n, e, "http://a.example/broken"))
		if err != nil || resp.Mark != "" || !strings.Contains(resp.HTML, "text") || len(resp.Warnings) != 1 || resp.Warnings[0].Code != page.HiddenTextUnchecked || !resp.Partial {
			t.Errorf("got %+v, %v", resp, err)
		}
		if resp, _, err = p.Read(timeout(t, 30*time.Second), request(n, e, "http://a.example/")); err != nil {
			t.Fatal(err)
		}
		if text, _ := textOf(t, resp); text != "start" || !resp.Truncated || !resp.Partial {
			t.Errorf("with such a frame: %q, truncated %v", text, resp.Truncated)
		}
	})
}
