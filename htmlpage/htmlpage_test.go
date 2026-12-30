package htmlpage

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

const shop = `<!DOCTYPE HTML>
<html><head>
<title>Hats</title>
<script type="application/ld+json">{"@type":"Product"}</script>
<link rel="Canonical" href="/hats">
<link rel="alternate" hreflang="de" href="/de/hats" class="a" class="b">
<link rel="stylesheet" href="/s.css"><link rel="preload" as="font" href="/f.woff2">
<link href="https://fonts.googleapis.com/css2?family=Open+Sans:wght@400&amp;family=Inter" rel="stylesheet">
<meta name="Theme-Color" content=" #aabbcc ">
<style>@font-face { font-family: "Own"; src: url(x) } p { font-family: Georgia, serif }</style>
</head><body style="font-family: &quot;Quoted&quot;">
<nav><a href="/">Home</a> from $1</nav>
<p><table><tr><td>Hat<td>from <b>$1,299.50</b> + tax</table>
<p>Was €99, now €45. Save up to £30! A cap is 12 USD or 5&ndash;10 EUR.</p>
<a href="/a?b= c" rel="NoFollow ugc nofollow">One<span hidden>x</span> <i>two</i></a>
<a href="/a?b= c"><img src="/i.png" alt=" A  hat "></a><a href="https://a b/" aria-label="Bad">&nbsp;</a><a href=/h hidden>Hidden</a>
<a href="javascript:x()">Menu</a>
<picture><source srcset="/w.webp 1x, /x.webp 2x"><img data-src="/l.png" width="20px" height=10></picture>
<img src="data:image/gif;base64,x" srcset="/big.jpg 1000w" alt="" style="aspect-ratio: 1; display: NONE !important">
<img src="/p.gif" width=1 height=1 role="presentation">
<h2>Ask</h2><form id="ask" action="/send" method="POST"><label for="n">Name *:</label><input id="n" name="name">
<label>Mail <input type="Email" name="mail" required placeholder="you@example.com"></label><input type="hidden" name="t">
<input name="website" style="color: red; display:none"><select name="size"><option value="">Choose</option><option>Small</option></select>
<button type="button">x</button><button>Send now</button></form>
<svg><a xlink:href="/svg" href="/first">s</a></svg><template><a href="/t">t</a><script>1</script></template>
<script>run()</script><script src="/s.js" type="module"></script><noscript><img src="/n.png"></noscript>
</body></html>`

func TestDetails(t *testing.T) {
	p, err := Parse(shop, "https://shop.example/x/hats?y#z")
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(p.Details(), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"base":"https://shop.example/x/hats?y#z","canonical":"https://shop.example/hats",
"languages":[{"hreflang":"de","href":"/de/hats","url":"https://shop.example/de/hats","tag":"<link rel=\"alternate\" hreflang=\"de\" href=\"/de/hats\" class=\"a\" class=\"b\">","repeated_attributes":true}],
"theme_color":"#aabbcc","fonts":["Open Sans","Inter","Own","Georgia","Quoted"],
"links":[{"href":"/","url":"https://shop.example/","text":"Home"},
{"href":"/a?b= c","url":"https://shop.example/a?b=%20c","text":"One two","rel":["nofollow","ugc"]},
{"href":"/a?b= c","url":"https://shop.example/a?b=%20c","text":"A hat"},{"href":"https://a b/","text":"Bad"},
{"href":"/h","url":"https://shop.example/h","text":""},{"href":"javascript:x()","url":"javascript:x()","text":"Menu"},
{"href":"/first","url":"https://shop.example/first","text":"s"}],
"images":[{"url":"https://shop.example/i.png","alt":" A  hat ","has_size":false,"decorative":false,"hidden":false,"pixel":false},
{"url":"https://shop.example/w.webp","alt":null,"width":20,"height":10,"has_size":true,"decorative":false,"hidden":false,"pixel":false},
{"url":"https://shop.example/big.jpg","alt":"","has_size":true,"decorative":false,"hidden":true,"pixel":false},
{"url":"https://shop.example/p.gif","alt":null,"width":1,"height":1,"has_size":true,"decorative":true,"hidden":false,"pixel":true}],
"forms":[{"name":"ask","action":"https://shop.example/send","method":"post","submit":"Send now","fields":[
{"name":"name","type":"text","label":"Name","required":true},{"name":"mail","type":"email","label":"Mail","placeholder":"you@example.com","required":true},
{"name":"website","type":"text","required":false,"hidden":true},
{"name":"size","type":"select","required":false,"options":[{"text":"Choose","value":""},{"text":"Small"}]}]}],
"prices":[{"amount":1299.5,"currency":"USD","kind":"from","sentence":"from $1,299.50 + tax"},{"amount":45,"currency":"EUR","kind":"exact","sentence":"Was €99, now €45"},
{"amount":12,"currency":"USD","kind":"exact","sentence":"A cap is 12 USD or 5–10 EUR"},{"amount":10,"currency":"EUR","kind":"range","sentence":"A cap is 12 USD or 5–10 EUR"}],
"files":[{"kind":"style","url":"https://shop.example/s.css"},{"kind":"font","url":"https://shop.example/f.woff2"},
{"kind":"style","url":"https://fonts.googleapis.com/css2?family=Open+Sans:wght@400&family=Inter"},{"kind":"image","url":"https://shop.example/i.png"},
{"kind":"image","url":"https://shop.example/p.gif"},{"kind":"script","url":"https://shop.example/s.js"}],
"shape":{"hash":"HASH","elements":39},
"scripts":{"elements":56,"scripts":4,"running":2,"links":8,"links_that_need_scripts":1,"characters":COUNT}}`
	var a, b map[string]any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatal(err)
	}
	shape, scripts := a["shape"].(map[string]any), a["scripts"].(map[string]any)
	if hash := shape["hash"].(string); len(hash) != 64 {
		t.Error(hash)
	}
	shape["hash"] = "HASH"
	if n := scripts["characters"].(float64); int(n) != len([]rune(p.BodyText(nil))) || n < 100 {
		t.Error(n)
	}
	scripts["characters"] = 0.0
	if err := json.Unmarshal([]byte(strings.Replace(want, "COUNT", "0", 1)), &b); err != nil {
		t.Fatal(err)
	}
	for key := range b {
		x, _ := json.Marshal(a[key])
		y, _ := json.Marshal(b[key])
		if string(x) != string(y) {
			t.Errorf("%s:\ngot  %s\nwant %s", key, x, y)
		}
	}
	if len(a) != len(b) {
		t.Errorf("got %d fields, want %d", len(a), len(b))
	}
	if d := p.DataScripts(); len(d) != 1 || d[0] != `{"@type":"Product"}` {
		t.Error(d)
	}
}

func TestHead(t *testing.T) {
	for source, want := range map[string]string{
		`<head><link rel=canonical href=/a></head>`:                                                     "https://e.example/a",
		`<!-- x --><html lang=en><head><meta x>&#32;<link rel="x canonical" href=" /a "></head>`:        "https://e.example/a",
		`<head><title></head></title><noscript><p></noscript><link rel=canonical href=/a></head>`:       "https://e.example/a",
		`<head><template><p><link rel=canonical href=/t></template><link rel=canonical href=/a></head>`: "https://e.example/a",
		`<head><link rel=canonical href=/a><link rel=canonical href=/b></head>`:                         "",
		`<head><link rel=canonical href=/a href=/b></head>`:                                             "",
		`<head><div><link rel=canonical href=/a></head>`:                                                "",
		`<head>text<link rel=canonical href=/a></head>`:                                                 "",
		`<head><link rel=canonical href=/a><body></head>`:                                               "",
		`<link rel=canonical href=/a></head>`:                                                           "",
		`<head></head><link rel=canonical href=/a>`:                                                     "",
		"\ufeff<head><link rel=canonical href=/a></head>":                                               "",
	} {
		p, err := Parse(source, "https://e.example/x")
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if u := p.Canonical(p.Head()); u != nil {
			got = u.String()
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
}

func TestPrices(t *testing.T) {
	for text, want := range map[string]string{
		"$5": "5 USD exact", "US$5": "5 USD exact", "x$5": "", "5$": "", "$1,234.56": "1234.56 USD exact", "$1,23": "", "$1.234": "",
		"1,234,567 JPY": "1234567 JPY exact", "12 USDT": "", "v1.5 USD": "", "as low as £9.50": "9.5 GBP from", "£9 or more": "9 GBP from",
		"£9 + VAT": "9 GBP from", "£9 + tax": "9 GBP exact", "£5 - £9": "5 GBP range, 9 GBP range", "save £5": "", "£5 off": "", "$5k": "", "£5 deposit": "",
		"was £9 but £5": "5 GBP exact", "0 EUR": "", "₹1,00,000": "",
	} {
		p, err := Parse("<p>"+text, "https://e.example/")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		prices, _ := p.Prices()
		for _, price := range prices {
			amount, _ := json.Marshal(price.Amount)
			got = append(got, string(amount)+" "+price.Currency+" "+price.Kind)
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
}

func TestOnlyOptions(t *testing.T) {
	for source, want := range map[string]string{
		`<select><option>a</select>`: "select option",
		`<select><button><selectedcontent></button><option><b>a</b><p>b</select>`: "select option",
		`<select><noscript><link></noscript><option>a</select>`:                   "select option",
		`<select><option>a<input>`:                                                "select option input",
		`<select><option>a<textarea></textarea>`:                                  "select option textarea",
		`<table><tr><td><select><option>a<td>b</table>`:                           "table tbody tr td select option td",
		`<select><template><b></b></template></select><b></b>`:                    "select b",
		`<!-- <select><b> --><b></b>`:                                             "b",
	} {
		p, err := ParseWith(source, "https://e.example/", Options{OnlyOptions: true})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, n := range p.Elements() {
			if n.Data != "html" && n.Data != "head" && n.Data != "body" {
				got = append(got, n.Data)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
	if p, _ := Parse(`<select><p>`, "https://e.example/"); len(find(p.Root(), func(n *html.Node) bool { return n.Data == "p" })) != 1 {
		t.Error("the paragraph is gone without the option")
	}
}

func TestCandidates(t *testing.T) {
	got := Candidates(" /a 1x, /b.jpg?x,y 200w,/c , /d 1.5e1x, /e 0w, /f(1,2) 2h, /g (a,b) 1x, /h, ")
	var urls []string
	for _, c := range got {
		urls = append(urls, c.URL)
	}
	if want := []string{"/a", "/b.jpg?x,y", "/c", "/d", "/h"}; !slices.Equal(urls, want) || got[1].Width != 200 || got[3].Pixels != 15 {
		t.Errorf("%+v", got)
	}
}

func TestLimits(t *testing.T) {
	for name, source := range map[string]string{
		"deep": strings.Repeat("<div>", 600), "many": strings.Repeat("<p>", maxTags+1),
		"copies": strings.Repeat("<b a><i b><u c><s d>", 60) + strings.Repeat("<p>x", 200_000),
	} {
		if _, err := Parse(source, "https://e.example/"); err != ErrTooMuch {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Parse("x", "no address"); err == nil {
		t.Error("the address was taken")
	}
	p, err := Parse(strings.Repeat("<p>Hat $5", 300)+strings.Repeat("<i class=a>x</i>", 60_000), "https://e.example/")
	if err != nil {
		t.Fatal(err)
	}
	if d := p.Details(); len(d.Prices) != maxAmounts || d.Shape.Reason != "input_byte_limit" || !slices.Contains(d.Incomplete, "prices") {
		t.Errorf("%d prices, %+v, %v", len(d.Prices), d.Shape, d.Incomplete)
	}
}

func attributes(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, " a%d", i)
	}
	return b.String()
}

// TestTimeIsBounded has pages that make a careless search start over again and again.
func TestTimeIsBounded(t *testing.T) {
	for name, source := range map[string]string{
		"one case of a letter": strings.Repeat("F", 3_000_000), "fonts": strings.Repeat("font-family:", 250_000), "font faces": strings.Repeat("@font-face{", 200_000),
		"body tags": "<body" + attributes(20_000) + ">" + strings.Repeat("<body x>", 100_000), "attributes of a drawing": "<svg" + attributes(200_000) + ">",
		"selects": strings.Repeat("<select>", 200_000), "links": strings.Repeat("<a href=/x>y</a>", 100_000), "capitals": strings.Repeat("$1 USD US$ ", 200_000),
	} {
		start := time.Now()
		Fonts(source)
		if p, err := ParseWith(source, "https://e.example/", Options{OnlyOptions: true}); err == nil {
			p.Details()
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
}

func FuzzDetails(f *testing.F) {
	f.Add(shop)
	f.Add("<select><table><td>")
	f.Fuzz(func(t *testing.T, source string) {
		p, err := ParseWith(source, "https://e.example/", Options{OnlyOptions: true})
		if err != nil {
			return
		}
		if _, err := json.Marshal(p.Details()); err != nil {
			t.Fatal(err)
		}
	})
}
