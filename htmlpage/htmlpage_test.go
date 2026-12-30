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
"images":[{"url":"https://shop.example/i.png","alt":" A  hat ","has_size":false,"decorative":false,"hidden":false,"pixel":false,"old_format":true},
{"url":"https://shop.example/w.webp","alt":null,"width":20,"height":10,"has_size":true,"decorative":false,"hidden":false,"pixel":false,"old_format":false},
{"url":"https://shop.example/big.jpg","alt":"","has_size":true,"decorative":false,"hidden":true,"pixel":false,"old_format":false},
{"url":"https://shop.example/p.gif","alt":null,"width":1,"height":1,"has_size":true,"decorative":true,"hidden":false,"pixel":true,"old_format":false}],
"forms":[{"name":"ask","action":"https://shop.example/send","method":"post","submit":"Send now","fields":[
{"name":"name","type":"text","label":"Name","required":true,"asks":"name"},{"name":"mail","type":"email","label":"Mail","placeholder":"you@example.com","required":true,"asks":"email"},
{"name":"website","type":"text","required":false,"hidden":true,"asks":"website"},
{"name":"size","type":"select","required":false,"options":[{"text":"Choose","value":""},{"text":"Small"}]}]}],
"prices":[{"amount":1299.5,"currency":"USD","kind":"from","sentence":"from $1,299.50 + tax"},{"amount":45,"currency":"EUR","kind":"exact","sentence":"Was €99, now €45"},
{"amount":12,"currency":"USD","kind":"exact","sentence":"A cap is 12 USD or 5–10 EUR"},{"amount":10,"currency":"EUR","kind":"range","sentence":"A cap is 12 USD or 5–10 EUR"}],
"files":[{"kind":"style","url":"https://shop.example/s.css"},{"kind":"font","url":"https://shop.example/f.woff2"},
{"kind":"style","url":"https://fonts.googleapis.com/css2?family=Open+Sans:wght@400&family=Inter"},{"kind":"image","url":"https://shop.example/i.png"},
{"kind":"image","url":"https://shop.example/p.gif"},{"kind":"script","url":"https://shop.example/s.js"}],
"shape":{"hash":"HASH","elements":39},
"scripts":{"elements":56,"scripts":4,"running":2,"links":8,"links_that_need_scripts":1,"characters":COUNT},"mistakes":[],
"access":{"unnamed_fields":2,"unnamed_buttons":0,"unnamed_links":0,"wrong_states":0,"clickable_boxes":0,"tools":[]}}`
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
	many, err := Parse("<form>"+strings.Repeat("<input name=email>", 1001), "https://e.example/")
	if err != nil {
		t.Fatal(err)
	}
	if d := many.Details(); d.Forms[0].Fields[999].Asks != AskEmail || d.Forms[0].Fields[1000].Asks != "" || !slices.Equal(d.Incomplete, []string{"asks"}) {
		t.Error("the fields were not cut off after 1,000")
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

func parse(t *testing.T, source string) *Page {
	t.Helper()
	p, err := Parse(source, "https://e.example/dir/")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMistakes(t *testing.T) {
	long := strings.Repeat("Hats for every head. ", 3)
	for source, want := range map[string]string{
		"<p>Hello {{user.name}}, ${price} and {{ spaced }} {{user.name}}": "template_token {{user.name}}, template_token ${price}",
		"<pre>${a}</pre><p><code>{{b}}</code>":                            "",
		"<script>`${a}`</script>":                                         "",
		"<p>Lorem Ipsum dolor  sit amet, to do: write this":               "placeholder_copy Lorem Ipsum dolor sit amet, placeholder_copy to do: write this",
		"<table><tr><td> , <td><b>,</b><td>a, b<td>,,":                    "broken_cell ,",
		"<meta name=description content='" + long + "...'>":               "truncated_description " + long + "...",
		"<meta name=description content='Read more...'>":                  "",
		"<meta name=description content='" + long + "'>":                  "",
	} {
		p := parse(t, source)
		description, _ := p.Meta("description")
		var got []string
		for _, m := range p.Mistakes(description, "to do: write this") {
			got = append(got, m.Kind+" "+m.Text)
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
}

func TestKnowledge(t *testing.T) {
	for source, want := range map[string]string{
		"<nav>Menu</nav><h1>Hats</h1><h2>Sizes</h2><p>Small  and\tlarge.</p><footer>Us</footer>": "Hats\n\n## Sizes\n\nSmall and large.",
		"<main><p>In</main><p>Out":     "In",
		"<article>One</article><p>Out": "One", "<article>One</article><article>Two</article>": "OneTwo",
		"<div class='x cookie-banner'>We bake</div><p hidden>a</p><p aria-hidden=TRUE>b</p><p style='display:none'>c</p><p style='display:none;display:block'>d": "d",
		"<table><caption>Prices</caption><tr><th>Hat<th>Price<tr><td>Cap<td>$5<tr><td>Bowler<td>$9</table>":                                                      "Prices\nHat: Cap | Price: $5\n\nHat: Bowler | Price: $9",
		"<table><tr><th colspan=2>Hat<tr><td>Cap<td>$5</table>":                                                                                                  "Hat |\nCap | $5 |",
		"<dl><dt>Open?<dd>Daily</dl>": "### Open?\nDaily", "<body hidden><p>a": "",
	} {
		if got := parse(t, source).Knowledge(); got != want {
			t.Errorf("%s:\ngot  %q\nwant %q", source, got, want)
		}
	}
}

// TestNestedHeadings reads a long text in many headings that are in each other once, and not once for each.
func TestNestedHeadings(t *testing.T) {
	for name, inner := range map[string]string{"text": strings.Repeat("a b ", 1_250_000), "space": strings.Repeat(" ", 5_000_000), "elements": strings.Repeat("<img>", 800_000)} {
		p := parse(t, strings.Repeat("<h2><div>", 240)+inner+"<h3>End é</h3>")
		start := time.Now()
		got := p.Knowledge()
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%s took %v", name, took)
		}
		want := "## End é"
		if name == "text" {
			want = strings.TrimSpace(inner) + "\n### End é"
		}
		if got != want {
			t.Errorf("%s: got %q", name, got[max(0, len(got)-40):])
		}
	}
}

func TestOldFormat(t *testing.T) {
	for source, want := range map[string]string{
		"<img src=a.JPG?w=1>": "a.JPG?w=1 old", "<img src=a.webp>": "a.webp", "<img src=a.jpg srcset='a.avif 2x'>": "a.jpg",
		"<img src='data:image/gif;base64,x' data-src=b.png>": "b.png old", "<img data-lazy-src=c.jpeg>": "c.jpeg old", "<img src=data:x>": "",
		"<picture><source type=image/webp srcset=x><img src=a.jpg></picture>": "a.jpg", "<picture><source srcset=b.png><img src=a.jpg></picture>": "a.jpg old",
	} {
		image := parse(t, source).Images()[0]
		got := image.Main
		if image.OldFormat {
			got += " old"
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
	images := parse(t, "<img src=a><img src=a alt=''><img src=a role=none>").Images()
	if !images[0].Undescribed() || images[1].Undescribed() || images[2].Undescribed() {
		t.Error("wrong about which one needs a description")
	}
}

func TestPurpose(t *testing.T) {
	for field, want := range map[string]Ask{
		"<input type=email name=x>": AskEmail, "<input name=yourEmail>": AskEmail, "<input name=mailing_address>": "", "<input name=postal_mail>": "",
		"<input name=contact_number>": AskPhone, "<label>Mobile <input></label>": AskPhone, "<input type=tel>": AskPhone, "<input name=site-url>": AskWebsite,
		"<textarea></textarea>": AskMessage, "<input name=first_name>": AskName, "<input placeholder='Company name'>": "", "<input name=color>": "",
		"<input type=checkbox name=t> ": "", "<label><input type=checkbox> I agree</label>": AskConsent, "<input name=otp>": AskCode,
		"<input placeholder=000000>": AskCode, "<input maxlength=6>": AskCode, "<input maxlength=6 name=zip>": "", "<input autocomplete=one-time-code>": AskCode,
		"<input name=card_number>": AskPrivate, "<input type=password>": AskPrivate, "<input type=date name=email>": "", "<select name=phone></select>": "",
	} {
		if got := parse(t, "<form>"+field+"</form>").Forms()[0].Fields[0].Purpose(); got != want {
			t.Errorf("%s: got %q, want %q", field, got, want)
		}
	}
	for _, name := range []string{
		"Card number", "Credit card number", "credit_card_number", "cardNumber", "cardnumber", "Card no.", "CVV2", "Card verification code", "Expiry date",
		"Social security number", "Bank account number", "Account number", "Sort code", "IBAN", "iban_number", "Date of birth", "birthday", "Tax ID",
		"National ID", "ID number", "Driver's license", "Driver’s licence number", "Driving licence", "Passport number", "passport_no", "PAN number", "Aadhaar number",
	} {
		for _, field := range []string{`<input name="` + name + `">`, `<label>` + name + ` <input></label>`, `<input type=tel placeholder="` + name + `">`} {
			if got := parse(t, "<form>"+field).Forms()[0].Fields[0].Purpose(); got != AskPrivate {
				t.Errorf("%s: got %q", field, got)
			}
		}
	}
	for field, want := range map[string]Ask{
		"<input autocomplete=cc-number>": AskPrivate, "<input type=tel autocomplete='section-a cc-csc'>": AskPrivate, "<input autocomplete=bday>": AskPrivate,
		"<input type=date name=dob>": AskPrivate, "<input name=socialSecurityNumber>": AskPrivate, "<input type=date name=arrival>": "", "<input autocomplete=cc-name>": AskName, "<input autocomplete=given-name>": AskName,
		"<input autocomplete=country-name>": "", "<input autocomplete=email name=x>": AskEmail,
		"<input maxlength=8 autocomplete=postal-code>": "", "<input placeholder=xxxx name=card>": "", "<input placeholder=____ name=year>": "",
		"<label>Year <input placeholder=0000></label>": "", "<input placeholder=000000 autocomplete=off>": AskCode, "<input placeholder='One-time password'>": AskCode,
		"<input name=business_card>": "", "<input name=postcard_text>": "", "<input name=pincode>": "", "<input name=identity>": "", "<input name=account>": "",
	} {
		if got := parse(t, "<form>"+field).Forms()[0].Fields[0].Purpose(); got != want {
			t.Errorf("%s: got %q, want %q", field, got, want)
		}
	}
	if Ask("size").In("size") {
		t.Error("nobody knows what that is")
	}
}

func TestAccess(t *testing.T) {
	got := parse(t, `<label for=a>A</label><input id=a><input id=b placeholder=B><label>C <select></select></label><textarea aria-label=" "></textarea><input type=Submit>
<button> </button><button title=x></button><button><img alt=Search></button><button aria-selected=true>Tab</button><button role=tab aria-selected=true>Tab</button>
<a href=/><svg></svg></a><a href=/ aria-label=Home></a><a name=x></a>
<div onclick=x()>Go</div><span onclick=x() role=button tabindex=0>Go</span>
<form toolname=find.hat tooldescription="Finds a hat"></form><form toolname=find.hat tooldescription=Again></form><form toolname="find hat" tooldescription=x></form>
<form tooldescription=x></form><form toolname=y></form><form></form>`).Access()
	for i := range got.Tools {
		got.Tools[i].Node = nil
	}
	want := Access{UnnamedFields: 2, UnnamedButtons: 1, UnnamedLinks: 1, WrongStates: 1, ClickableBoxes: 1, Tools: []Tool{
		{Name: "find.hat", Description: "Finds a hat", Usable: true}, {Name: "find.hat", Description: "Again", Repeated: true},
		{Name: "find hat", Description: "x"}, {Description: "x"}, {Name: "y"},
	}}
	if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// TestTimeIsBounded has pages that make a careless search start over again and again.
func TestTimeIsBounded(t *testing.T) {
	limit := 5 * time.Second
	if withRaceDetector {
		limit *= 4 // it slows everything down about ten times
	}
	for name, source := range map[string]string{
		"one case of a letter": strings.Repeat("F", 3_000_000), "fonts": strings.Repeat("font-family:", 250_000), "font faces": strings.Repeat("@font-face{", 200_000),
		"body tags": "<body" + attributes(20_000) + ">" + strings.Repeat("<body x>", 100_000), "attributes of a drawing": "<svg" + attributes(200_000) + ">",
		"selects": strings.Repeat("<select>", 200_000), "links": strings.Repeat("<a href=/x>y</a>", 100_000), "capitals": strings.Repeat("$1 USD US$ ", 200_000),
		"fields": "<form>" + strings.Repeat("<input name=x placeholder=y>", 100_000), "one label": "<form><label>" + strings.Repeat("a b ", 250_000) + strings.Repeat("<input>", 50_000),
		"one picture": "<picture>" + strings.Repeat("<source srcset=/a.png><img src=/a.png>", 30_000), "tables in tables": strings.Repeat("<table><tr><td>", 160) + strings.Repeat("a, ", 500_000),
		"tokens": strings.Repeat("${a}{{b}} ", 200_000), "headings in headings": strings.Repeat("<dt><b>", 60) + strings.Repeat("a ", 800_000),
	} {
		start := time.Now()
		Fonts(source)
		if p, err := ParseWith(source, "https://e.example/", Options{OnlyOptions: true}); err == nil {
			p.Details()
			p.Knowledge()
		}
		if took := time.Since(start); took > limit {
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
		p.Knowledge()
	})
}
