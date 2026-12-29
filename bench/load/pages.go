package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// sample is a generated page. must are texts that every good read brings back.
type sample struct {
	name string
	// scripted pages need a browser, and "http" is not measured on them.
	scripted bool
	html     string
	must     []string
	// pdf is true when html is a PDF file.
	pdf bool
	// parts are other files of the page. They take a while to come, as on a real site.
	parts map[string]string
}

// suits reports whether a page is measured with an engine. A file is measured by itself, as "pdf".
func (p *sample) suits(engine string) bool {
	switch engine {
	case "pdf":
		return p.pdf
	case "http", "batch", "crawl":
		return !p.scripted && !p.pdf
	}
	return !p.pdf
}

var vocabulary = strings.Fields(`bread flour oven morning rye white loaf order phone keep week best day open close street corner
	family since shop window warm butter salt water yeast slow night table chair coffee milk cup paper bag price small large order
	pick deliver round city market fair fresh local grain mill stone baker hand craft simple honest good food people come again`)

// words writes n words that are the same on every run and differ from place to place.
func words(seed, n int) string {
	var b strings.Builder
	x := uint32(seed)*2654435761 + 1
	for i := range n {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		word := vocabulary[x%uint32(len(vocabulary))]
		if i%12 == 0 {
			word = strings.ToUpper(word[:1]) + word[1:]
		}
		b.WriteString(word)
		if i%12 == 11 {
			b.WriteByte('.')
		}
		b.WriteByte(' ')
	}
	return b.String()
}

func paragraphs(seed, n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `<p class="text-base leading-7">%s <a href="/more/%d">%s</a></p>`, words(seed+i, 60), i, words(seed+i+500, 3))
	}
	return b.String()
}

func cards(seed, n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `<li class="grid-item card"><a href="/products/%d?variant=%d" class="full-unstyled-link"><img src="/i/%d.jpg" alt="%s" width="400" height="400"></a><div class="card__content"><h3>Item %d-%d</h3><span class="price price--large">£%d.%02d</span><p>%s</p><button type="button" class="btn">Add</button></div></li>`,
			i, i*7, i, words(seed+i, 4), seed, i, i+3, i%100, words(seed+i, 14))
	}
	return b.String()
}

func frame(title, head, body string) string {
	var menu strings.Builder
	for i := range 40 {
		fmt.Fprintf(&menu, `<li class="menu-item"><a class="nav-link" href="/c/%d">%s</a></li>`, i, words(i, 2))
	}
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>` + title + `</title><link rel="stylesheet" href="/site.css">` + head +
		`</head><body><header><nav><ul>` + menu.String() + `</ul></nav></header>` + body + `<footer><p>12 High Street. Open 7 to 17. <a href="tel:+441230001">01230 001</a></p></footer></body></html>`
}

// css is long enough to cost what a real stylesheet costs.
var css = func() string {
	var b strings.Builder
	b.WriteString(`body{font:16px sans-serif;margin:0}.grid-item{display:inline-block;width:240px;vertical-align:top}.visually-hidden{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0,0,0,0)}`)
	for i := range 3000 {
		fmt.Fprintf(&b, ".u-%d{margin:%dpx;padding:%dpx;color:#%06x}.card:hover .u-%d>span{opacity:.%d}\n", i, i%40, i%24, i*977, i, i%10)
	}
	return b.String()
}()

func samples() []*sample {
	table := strings.Builder{}
	for i := range 2500 {
		fmt.Fprintf(&table, "<tr><td>Row %d</td><td>%s</td><td>%d</td><td><a href=\"/r/%d\">%s</a></td></tr>", i, words(i, 6), i*13, i, words(i+9, 2))
	}
	const spa = `<div id="root"></div><script src="/app.js"></script>`
	list := []*sample{
		{name: "small", html: frame("Bakery", "", "<main><h1>Bakery on the corner</h1>"+paragraphs(1, 6)+"</main>"), must: []string{"Bakery on the corner", "12 High Street"}},
		{name: "article", html: frame("Article", "", "<main><article><h1>How rye rises</h1>"+paragraphs(20, 40)+"</article></main>"), must: []string{"How rye rises", "12 High Street"}},
		{name: "shop", html: frame("Shop", "", "<main><h1>All bread</h1><ul>"+cards(3, 240)+"</ul></main>"), must: []string{"All bread", "Item 3-0", "Item 3-239", "£242.39"}},
		{name: "table", html: frame("Prices", "", "<main><h1>Price list</h1><table><tr><th>No<th>Name<th>Sum<th>Link</tr>"+table.String()+"</table></main>"), must: []string{"Price list", "Row 2499"}},
		{name: "app", scripted: true, html: frame("App", "", spa), must: []string{"From the data", "Item 5-59"}, parts: map[string]string{
			"/app.js":    `fetch("/data.json").then(r => r.text()).then(t => { document.getElementById("root").innerHTML = "<h1>From the data</h1><ul>" + t + "</ul>" })`,
			"/data.json": cards(5, 60),
		}},
		{name: "late", scripted: true, html: frame("Late", "", `<h1>Today</h1>`+spa), must: []string{"Came late", "Item 6-19"}, parts: map[string]string{
			// Work first, then two rounds of data.
			"/app.js":     `let x = 0; for (const end = performance.now() + 150; performance.now() < end;) x += Math.sqrt(x + 1); fetch("/first.json").then(() => setTimeout(() => fetch("/second.json").then(r => r.text()).then(t => { document.getElementById("root").innerHTML = "<h2>Came late</h2><ul>" + t + "</ul>" }), 400))`,
			"/first.json": "{}", "/second.json": cards(6, 20),
		}},
		{name: "parts", scripted: true, html: frame("Parts", "", `<div id="root"></div><shop-card>Rye</shop-card><shop-card>White</shop-card><script src="/app.js"></script>`), must: []string{"Rye", "White", "Baked today", "Call the shop"}, parts: map[string]string{
			"/app.js": `customElements.define("shop-card", class extends HTMLElement { connectedCallback() { this.attachShadow({mode: "open"}).innerHTML = "<style>h3{color:red}</style><h3><slot></slot></h3><p>Baked today</p><p>` + words(7, 40) + `</p><p>Call the shop</p>" } })`,
		}},
		{name: "framed", scripted: true, html: frame("Framed", "", `<div id="root"></div><script src="/app.js"></script>`), must: []string{"Book a table", "Friday 19:30"}, parts: map[string]string{
			"/app.js": `const f = document.createElement("iframe"); f.width = 800; f.height = 500; f.src = "/book"; document.getElementById("root").append(f)`,
			"/book":   "<!doctype html><title>Book</title><h2>Book a table</h2><p>Friday 19:30</p>" + paragraphs(70, 3),
		}},
		{name: "scrolled", scripted: true, html: frame("Scrolled", "", `<div id="root"></div><div style="height:1500px"></div><div id="more"></div><script src="/app.js"></script>`), must: []string{"At the top", "Item 8-19"}, parts: map[string]string{
			"/app.js": `document.getElementById("root").innerHTML = "<h1>At the top</h1>"; new IntersectionObserver((e, o) => { if (e.some(x => x.isIntersecting)) { o.disconnect(); fetch("/more").then(r => r.text()).then(t => { document.getElementById("more").innerHTML = t }) } }).observe(document.getElementById("more"))`,
			"/more":   cards(8, 20),
		}},
		{name: "bundle", scripted: true, html: frame("Bundle", "", spa), must: []string{"Store 1", "Store 400", "Ready"}, parts: map[string]string{"/app.js": bundle(), "/data.json": stores(400)}},
		{name: "moving", scripted: true, html: frame("Moving", "", moving), must: []string{"Slide 5", "Item 4-39"}, parts: map[string]string{
			// What many shops have: pictures, a carousel, a banner that never stops, and scripts that count visitors.
			"/app.js": `const slides = document.querySelectorAll(".slide"); let at = 0;
				setInterval(() => { at = (at + 1) % slides.length; slides.forEach((s, i) => { s.style.transform = "translateX(" + (i - at) * 100 + "%)" }) }, 400);
				addEventListener("scroll", () => document.querySelector("header").classList.toggle("visually-hidden", scrollY > 1e6));
				let n = 0; const count = () => { document.getElementById("n").textContent = ++n; requestAnimationFrame(count) }; count()`,
		}},
		{name: "prices.pdf", pdf: true, html: priceList(), must: []string{"Price list", "Loaf 3 of page 20"}},
		{name: "restless", scripted: true, html: frame("Restless", "", spa), must: []string{"Live prices", "Item 9-19"}, parts: map[string]string{
			// It asks again and again, and shows a clock.
			"/app.js":    `const root = document.getElementById("root"); fetch("/data.json").then(r => r.text()).then(t => { root.innerHTML = "<h1>Live prices</h1><b id=clock></b><ul>" + t + "</ul>"; setInterval(() => { clock.textContent = Date.now() }, 100); setInterval(() => fetch("/ping"), 300) })`,
			"/data.json": cards(9, 20), "/ping": "{}",
		}},
	}
	return list
}

// moving never stands still, and asks for more pictures and fonts than we want.
var moving = func() string {
	var b strings.Builder
	b.WriteString(`<style>@font-face{font-family:x;src:url(/x.woff2)}h1{font-family:x}@keyframes run{to{transform:translateX(-50%)}}.run{animation:run 8s linear infinite;white-space:nowrap}.slides{overflow:hidden;position:relative;height:300px}.slide{position:absolute;inset:0;transition:transform .3s;box-shadow:0 0 30px #888;background:linear-gradient(#eee,#abc)}</style>
		<script async src="https://www.googletagmanager.com/gtm.js"></script><div class="run"><b>` + words(11, 40) + `</b></div><main><h1>Moving</h1><p id="n">0</p><div class="slides">`)
	for i := range 6 {
		fmt.Fprintf(&b, `<div class="slide"><h2>Slide %d</h2><p>%s</p></div>`, i, words(i+40, 30))
	}
	b.WriteString(`</div><ul>` + cards(4, 40) + `</ul></main><script src="/app.js"></script>`)
	return b.String()
}()

// bundle is a script as build tools make them: much code of which a part runs, a small framework that draws the
// page from data, and draws it again when something changes.
func bundle() string {
	var b strings.Builder
	b.WriteString("(() => { const m = {};\n")
	for i := range 5000 {
		fmt.Fprintf(&b, `m[%d] = (e, t) => { const n = {id: %d, name: "%s", list: [e, t, %d]}; if (t > %d) { for (const r of n.list) n.id += (r | 0) %% 7 } else { n.name = n.name.split(" ").map(r => r.toUpperCase()).join("-") } return Object.assign({}, n, {key: n.name + n.id}) };`+"\n", i, i, words(i, 4), i*3, i%50)
	}
	b.WriteString(`let sum = 0; for (let r = 0; r < 20; r++) for (let i = 0; i < 5000; i += 3) sum += m[i](r, i % 60).id;
		const h = (tag, props, ...kids) => ({tag, props: props || {}, kids: kids.flat()});
		const make = v => { if (typeof v !== "object") return document.createTextNode(v); const e = document.createElement(v.tag); for (const k in v.props) e.setAttribute(k, v.props[k]); for (const c of v.kids) e.appendChild(make(c)); return e };
		const patch = (p, a, b, i) => { const e = p.childNodes[i]; if (typeof a !== "object" || typeof b !== "object" || a.tag !== b.tag) { if (a !== b) p.replaceChild(make(b), e); return }
			for (const k in b.props) if (a.props[k] !== b.props[k]) e.setAttribute(k, b.props[k]); b.kids.forEach((c, j) => a.kids[j] === undefined ? e.appendChild(make(c)) : patch(e, a.kids[j], c, j)) };
		const view = (s, state) => h("main", null, h("h1", null, state), h("ul", {class: "grid"}, s.map(x => h("li", {class: "grid-item u-" + x.id % 3000}, h("h3", null, x.name), h("p", null, x.text), h("a", {href: "/store/" + x.id}, "See " + x.city), h("ul", null, x.hours.map(d => h("li", null, d)))))));
		const root = document.getElementById("root"); let old;
		const draw = v => { if (old) patch(root, old, v, 0); else root.appendChild(make(v)); old = v };
		fetch("/data.json").then(r => r.json()).then(s => { draw(view(s, "Loading")); let n = 0; const again = () => { draw(view(s.map(x => ({...x, city: x.city + " " + n})), n < 5 ? "Loading " + n : "Ready")); if (n++ < 5) setTimeout(again, 50) }; again() }) })()`)
	return b.String()
}

func stores(n int) string {
	list := make([]map[string]any, n)
	for i := range list {
		list[i] = map[string]any{"id": i + 1, "name": fmt.Sprintf("Store %d", i+1), "text": words(i, 40), "city": words(i+3, 1), "hours": []string{"Monday 9 to 18", "Tuesday 9 to 18", "Friday 9 to 20"}}
	}
	raw, _ := json.Marshal(list)
	return string(raw)
}

func priceList() string {
	var pages []string
	for i := range 20 {
		page := testnet.PDFText(60, 780, 20, "Price list")
		for row := range 45 {
			page += testnet.PDFText(60, float64(740-row*15), 10, fmt.Sprintf("Loaf %d of page %d", row, i+1)) + testnet.PDFText(400, float64(740-row*15), 10, fmt.Sprintf("€%d.50", row+i))
		}
		pages = append(pages, page)
	}
	return string(testnet.PDF("Price list", pages...))
}

// site serves the samples by path, whatever the host is.
func site(pages []*sample) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A page's files are asked for with the page as the referrer.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch {
		case r.URL.Path == "/site.css":
			w.Header().Set("Content-Type", "text/css")
			fmt.Fprint(w, css)
			return
		case r.URL.Path == "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nDisallow: /private\n")
			return
		}
		if r.URL.Path == "/start" {
			// The first page of a crawl leads to each plain page many times, at another address.
			fmt.Fprint(w, "<!doctype html><title>Start</title><h1>All pages</h1>")
			for i := range 250 {
				for _, p := range pages {
					if p.suits("crawl") {
						fmt.Fprintf(w, `<a href="/%s?%d">%s</a> `, p.name, i, p.name)
					}
				}
			}
			return
		}
		for _, p := range pages {
			if r.URL.Path == "/"+p.name {
				time.Sleep(20 * time.Millisecond)
				if p.pdf {
					w.Header().Set("Content-Type", "application/pdf")
				}
				http.SetCookie(w, &http.Cookie{Name: "page", Value: p.name, Path: "/"})
				fmt.Fprint(w, p.html)
				return
			}
		}
		cookie, _ := r.Cookie("page")
		for _, p := range pages {
			if part, ok := p.parts[r.URL.Path]; ok && cookie != nil && cookie.Value == p.name {
				time.Sleep(60 * time.Millisecond)
				if strings.HasSuffix(r.URL.Path, ".js") {
					w.Header().Set("Content-Type", "text/javascript")
				}
				fmt.Fprint(w, part)
				return
			}
		}
		http.NotFound(w, r)
	})
}
