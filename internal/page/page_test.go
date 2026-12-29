package page

import (
	"encoding/json"
	"flag"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the expected Markdown in testdata")

func load(t *testing.T, name string) *Page {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("testdata", name+".html"))
	if err != nil {
		t.Fatal(err)
	}
	return parse(t, string(source))
}

func parse(t *testing.T, source string) *Page {
	t.Helper()
	at, _ := url.Parse("https://site.example/dir/page")
	p, err := Parse(source, at)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMarkdown(t *testing.T) {
	for _, name := range []string{"article", "product", "business", "broken", "docs", "arabic", "japanese", "shell"} {
		for suffix, mainOnly := range map[string]bool{".md": true, ".full.md": false} {
			t.Run(name+suffix, func(t *testing.T) {
				got, err := load(t, name).Content(mainOnly).Markdown()
				if err != nil {
					t.Fatal(err)
				}
				got += "\n"
				golden := filepath.Join("testdata", name+suffix)
				if *update {
					if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatal(err)
				}
				if got != string(want) {
					t.Errorf("Markdown changed. Got:\n%s\nWant:\n%s", got, want)
				}
			})
		}
	}
}

func contains(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in:\n%s", part, text)
		}
	}
}

func lacks(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) {
			t.Errorf("unexpected %q in:\n%s", part, text)
		}
	}
}

func TestFullTextKeepsContactDetails(t *testing.T) {
	text := load(t, "business").Content(false).Text()
	contains(t, text, "14 Mill Street", "LS1 4AB", "Call us (+441134960123)", "0113 496 0199",
		"Email (ciao@bellaforno.example)", "Tuesday to Friday\t12:00–22:00", "Margherita £9.50")
	lacks(t, text, "(+441134960199)", "Christmas Eve")
}

func TestMainContentLeavesOutTheRest(t *testing.T) {
	text := load(t, "article").Content(true).Text()
	contains(t, text, "Harbour bridge reopens after two years", "sixty years", "north side", "nine times a week")
	lacks(t, text, "cookies", "Weather", "Most read", "Privacy", "analytics")

	text = load(t, "product").Content(true).Text()
	contains(t, text, "€89.00", "Ships in 2 working days", "Height\t42 cm")
	lacks(t, text, "Basket (0)", "Write to us")
}

const menu = `<div class="top"><nav><a href="/a">Drains</a> <a href="/b">Boilers</a> <a href="/c">Careers</a></nav></div>`

func warnings(c *Content) string {
	var codes []string
	for _, w := range c.Warnings {
		codes = append(codes, w.Code)
	}
	return strings.Join(codes, " ")
}

func TestMainElementWithOneCardOfTen(t *testing.T) {
	card := func(i int) string {
		return `<div class="card"><h2>Service ` + strconv.Itoa(i) + `</h2><p>We come to your home on the same day, look at the problem and name a price before we start. You pay when the work is done, by card or by bank transfer, and you get two years of warranty on all parts.</p></div>`
	}
	page := menu + `<h1>What we do</h1><main>` + card(1) + `</main>`
	for i := 2; i <= 10; i++ {
		page += card(i)
	}
	text := parse(t, page).Content(true).Text()
	contains(t, text, "What we do", "Service 1\n", "Service 2", "Service 10")
	lacks(t, text, "Careers")
}

func TestPageWithoutAMainPart(t *testing.T) {
	page := menu + `<h1>Our shops</h1>` + strings.Repeat(`<div><h2><a href="/leeds">Leeds</a></h2><p>14 Mill Street, open 9 to 5</p></div>`, 30)
	c := parse(t, page).Content(true)
	contains(t, c.Text(), "Our shops", "14 Mill Street")
	lacks(t, c.Text(), "Careers")
	if got := warnings(c); got != MainContentFallback {
		t.Errorf("warnings: %q", got)
	}
	if got := warnings(parse(t, page).Content(false)); got != "" {
		t.Errorf("warnings for the whole page: %q", got)
	}
}

func TestLayoutTablesDoNotRunTogether(t *testing.T) {
	text, err := parse(t, `<table><tr><td>Leeds</td><td><table><tr><th>Day</th><th>Open</th></tr><tr><td>Mon</td><td>9 to 5</td></tr></table></td></tr></table>`).Content(false).Markdown()
	if err != nil {
		t.Fatal(err)
	}
	contains(t, text, "Leeds\n", "| Mon | 9 to 5 |")
}

func TestPricingTableSurvives(t *testing.T) {
	words := `<p>` + strings.Repeat("Every plan can be cancelled at the end of a month, and we never ask for a card before the trial is over. ", 6) + `</p>`
	cells := func(tag string, texts ...string) string {
		return "<tr><" + tag + ">" + strings.Join(texts, "</"+tag+"><"+tag+">") + "</" + tag + "></tr>"
	}
	c := parse(t, menu+`<div class="body"><h1>Prices</h1>`+strings.Repeat(words, 3)+`</div>
		<div class="sidebar"><table>`+cells("th", "Plan", "Small", "Large")+cells("td", "Monthly", "€12", "€48")+
		cells("td", "Included", "<ul><li>One van</li><li>Email</li></ul>", "<ul><li>Ten vans</li><li>A person to call, also at night, on Sundays and on public holidays</li></ul>")+
		strings.Repeat(cells("td", "Something else that is part of the plan", "Up to ten each month", "As many as you need"), 6)+`</table></div>`).Content(true)
	text, err := c.Markdown()
	if err != nil {
		t.Fatal(err)
	}
	contains(t, text, "| Plan | Small | Large |", "| Monthly | €12 | €48 |", "| Included | One van<br />Email | Ten vans<br />A person")
	lacks(t, text, "Careers")
}

func TestQuestionsAndCardsInButtons(t *testing.T) {
	text := parse(t, menu+`<main><h1>Questions</h1><h2><button>Do you work on Sundays?</button></h2><p>Yes, from noon, and on public holidays too.</p><button><h3>Groups</h3><p>Ask for a table for ten.</p></button><button>Send</button></main>`).Content(true).Text()
	contains(t, text, "Do you work on Sundays?", "Groups", "a table for ten")
	lacks(t, text, "Send")
}

func TestLongCookieNoticeIsNotTheMainPart(t *testing.T) {
	list := strings.Repeat("<p>Sets a number for each visitor and keeps it for one year. Provider: Example Analytics.</p>", 60)
	c := parse(t, `<div id="CybotCookiebotDialog">`+list+`</div>`+menu+`<main><h1>Gym</h1><p>`+strings.Repeat("Open day and night, with no contract. ", 10)+`</p></main>`).Content(true)
	contains(t, c.Text(), "Open day and night")
	lacks(t, c.Text(), "Example Analytics")
	if len(c.Warnings) > 0 {
		t.Errorf("warnings: %q", warnings(c))
	}
}

func TestHTMLIsClean(t *testing.T) {
	out := load(t, "broken").Content(false).HTML()
	lacks(t, out, "onclick", "<script")
	out = parse(t, `<body><p style="x" class="y" onmouseover="evil()">Hi <!-- c --><a href="javascript:evil()">there</a> <a href=" VBScript:evil()">and</a> <a href="data:text/html,<b>evil</b>">everywhere</a> <a href="../up">up</a><script>evil()</script></p>`).Content(false).HTML()
	if want := `<p>Hi there and everywhere <a href="https://site.example/up">up</a></p>`; out != want {
		t.Errorf("got %s, want %s", out, want)
	}
}

func TestMetadata(t *testing.T) {
	m := load(t, "article").Metadata("")
	want := &Metadata{
		Title:       "Harbour bridge reopens after two years | The Port Courier",
		Description: "Cyclists crossed first when the old bridge reopened on Monday.",
		Canonical:   "https://site.example/news/bridge-reopens",
		Language:    "en-GB",
		Robots:      "index, follow",
		Author:      "Mara Lindqvist",
		PublishedAt: "2026-03-02T08:00:00Z",
		ModifiedAt:  "2026-03-02T11:30:00Z",
		SiteName:    "The Port Courier",
		Image:       "https://site.example/img/bridge.jpg",
		Favicon:     "https://site.example/favicon.png",
		OpenGraph:   map[string]string{"title": "Harbour bridge reopens after two years", "site_name": "The Port Courier", "image": "/img/bridge.jpg"},
		Twitter:     map[string]string{"card": "summary_large_image"},
		Alternates: []Alternate{
			{URL: "https://courier.example/fr/pont", Language: "fr"},
			{URL: "https://site.example/feed.xml", Type: "application/rss+xml"},
		},
		Headings: []Heading{{1, "Harbour bridge reopens after two years"}, {2, "What changes for drivers"}, {3, "Most read"}},
	}
	if !reflect.DeepEqual(m, want) {
		t.Errorf("got  %+v\nwant %+v", m, want)
	}
	if !parse(t, `<meta name="ROBOTS" content="NOINDEX, nofollow">`).Metadata("").NoIndex {
		t.Error("noindex was missed")
	}
	for source, want := range map[string]bool{
		`<meta name=robots content="index, follow"><meta name=robots content=noindex>`:   true,
		`<meta name=robots content="nofollow, none">`:                                    true,
		`<meta name=robots content=index><meta name=ScrapingEverything content=noindex>`: true,
		`<meta name=robots content=index><meta name=googlebot content=noindex>`:          false,
		`<meta name=robots content="max-image-preview:none">`:                            false,
	} {
		if m := parse(t, source).Metadata("ScrapingEverything"); m.NoIndex != want {
			t.Errorf("%s: got %v", source, m.NoIndex)
		}
	}
}

func TestStructuredData(t *testing.T) {
	items := load(t, "product").StructuredData()
	if len(items) != 2 {
		t.Fatalf("got %d items, want the two in @graph", len(items))
	}
	product := items[0].(map[string]any)
	if product["@type"] != "Product" || product["offers"].(map[string]any)["price"] != "89.00" {
		t.Errorf("got %v", product)
	}

	restaurant := load(t, "business").StructuredData()[0].(map[string]any)
	address := restaurant["address"].(map[string]any)
	if restaurant["@type"] != "Restaurant" || restaurant["telephone"] != "+441134960199" || address["postalCode"] != "LS1 4AB" {
		t.Errorf("got %v", restaurant)
	}
	raw, _ := json.Marshal(parse(t, `<script type="application/ld+json">{"sku":1234567890123456789,"price":89.00}</script>`).StructuredData())
	if string(raw) != `[{"price":89.00,"sku":1234567890123456789}]` {
		t.Errorf("numbers changed: %s", raw)
	}
	if got := parse(t, `<script type="application/ld+json">{broken</script>`).StructuredData(); len(got) != 0 {
		t.Errorf("broken JSON-LD gave %v", got)
	}
}

func TestFormsAndTables(t *testing.T) {
	forms := load(t, "product").Forms()
	want := []Form{{
		Action: "https://site.example/basket/add", Method: "post",
		Fields: []Field{
			{Name: "colour", Type: "select", Label: "Colour", Required: true, Options: []string{"Natural", "Black"}},
			{Name: "qty", Type: "number", Label: "Quantity"},
		},
	}}
	if !reflect.DeepEqual(forms, want) {
		t.Errorf("got  %+v\nwant %+v", forms, want)
	}

	tables := load(t, "docs").Tables()
	if !reflect.DeepEqual(tables, []Table{{Headers: []string{"Flag", "Meaning"}, Rows: [][]string{{"-v", "Verbose | loud"}, {"-q", "Quiet"}}}}) {
		t.Errorf("got %+v", tables)
	}
	hours := load(t, "business").Tables()[0]
	if hours.Caption != "Opening hours" || !reflect.DeepEqual(hours.Rows[1], []string{"Tuesday to Friday", "12:00–22:00"}) {
		t.Errorf("got %+v", hours)
	}
	if got := parse(t, `<table role="presentation"><tr><td>a<td>b</table>`).Tables(); len(got) != 0 {
		t.Errorf("a layout table was listed: %+v", got)
	}
}

func TestLinksAndImages(t *testing.T) {
	p := parse(t, `<base href="https://cdn.example/x/"><a href="a">A</a><a href="a">again</a><a href="#top">top</a>
		<a href="javascript:x()">no</a><a href="tel:+1">call</a><a href="/i"><img src="p.png" alt="Pic"></a>
		<img src="data:image/png;base64,xx" data-srcset="big.jpg 2x, small.jpg 1x">`)
	links := []Link{
		{URL: "https://cdn.example/x/a", Text: "A"}, {URL: "https://cdn.example/x/#top", Text: "top"},
		{URL: "tel:+1", Text: "call"}, {URL: "https://cdn.example/i", Text: "Pic"},
	}
	if got := p.Links(); !reflect.DeepEqual(got, links) {
		t.Errorf("got %+v", got)
	}
	images := []Image{{URL: "https://cdn.example/x/p.png", Alt: "Pic"}, {URL: "https://cdn.example/x/big.jpg"}}
	if got := p.Images(); !reflect.DeepEqual(got, images) {
		t.Errorf("got %+v", got)
	}
}

func TestSelect(t *testing.T) {
	p := load(t, "product")
	if got := p.Select(".price .now, h2"); !reflect.DeepEqual(got, []string{"€89.00", "Delivery", "Specifications"}) {
		t.Errorf("got %q", got)
	}
	if CheckSelector("div[") == nil {
		t.Error("a broken selector was accepted")
	}
}

func TestRefresh(t *testing.T) {
	for content, want := range map[string]string{
		"0; url=/new": "https://site.example/new", "0;URL='https://b.example/'": "https://b.example/", "300": "", "60;url=/x": "",
	} {
		if got := parse(t, `<meta http-equiv="Refresh" content="`+content+`">`).Refresh(); got != want {
			t.Errorf("%q: got %q, want %q", content, got, want)
		}
	}
}

func TestDeeplyNestedPageDoesNotCrash(t *testing.T) {
	at, _ := url.Parse("https://site.example/")
	if p, err := Parse(strings.Repeat("<div>", 100_000)+"end", at); err == nil {
		p.Content(true).HTML()
	}
}
