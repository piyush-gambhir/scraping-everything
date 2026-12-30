package page

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime/metrics"
	"strings"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
)

// everything asks a page for all it can give.
func everything(source string) error {
	at, _ := url.Parse("https://site.example/")
	p, err := Parse(source, at)
	if err != nil {
		return err
	}
	out := []any{p.Shape(), p.Metadata(""), p.Links(), p.Images(), p.Forms(), p.Tables(), p.StructuredData()}
	for _, mainOnly := range []bool{true, false} {
		c := p.Content(mainOnly)
		text, err := c.Markdown()
		if err != nil {
			return err
		}
		out = append(out, text, c.HTML(), c.Text())
	}
	return json.NewEncoder(io.Discard).Encode(out)
}

func heap() uint64 {
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}

// watch ends the test run, because a page that is out of hand cannot be stopped in another way.
func watch(t *testing.T, limit uint64, within time.Duration) (stop func()) {
	done := make(chan struct{})
	started, before := time.Now(), heap()
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(10 * time.Millisecond):
			}
			if used := heap(); used > before+limit {
				panic(fmt.Sprintf("%s took %d MB", t.Name(), used>>20))
			}
			if time.Since(started) > within {
				panic(fmt.Sprintf("%s took longer than %v", t.Name(), within))
			}
		}
	}()
	return func() { close(done) }
}

// TestHostilePages reads small pages that once took gigabytes, minutes or both.
func TestHostilePages(t *testing.T) {
	if withRaceDetector {
		t.Skip("it makes this ten times slower, and there is nothing concurrent here. The container runs it without")
	}
	long := strings.Repeat
	for name, tc := range map[string]struct {
		source string
		want   fault.Code // or "" when the page can be read
	}{
		// https://github.com/1broseidon/ketch/releases/tag/v0.20.5 met this one on docs.stripe.com.
		"column span":            {source: `<table><tr><th colspan="9007199254740991">a</th></tr><tr><td>b</table>`},
		"row span":               {source: `<table><tr><th rowspan="9007199254740991">a</th></tr><tr><td>b</table>`},
		"span too long to count": {source: `<table><tr><th colspan="99999999999999999999">a</th></tr><tr><td>b</table>`},
		"span in math":           {source: `<table><tr><td>a<td><math><td colspan="9007199254740991">b</table>`},
		"many spans":             {source: `<table>` + long(`<tr><td colspan=100 rowspan=100>a`, 10_000), want: fault.TooLarge},
		"many spans in one row":  {source: `<table><tr>` + long(`<td colspan=100>a`, 40_000), want: fault.TooLarge},
		"wide and long":          {source: `<table><tr>` + long("<td>a", 20_000) + long("<tr><td>a", 20_000), want: fault.TooLarge},
		"many wide tables":       {source: long(`<table><tr>`+long("<td>a", 1000)+long("<tr><td>a", 1000)+`</table>`, 20), want: fault.TooLarge},

		// Two more that Markdown converters were reported for. The second was never slow here.
		"100,000 deep":     {source: long("<div>", 100_000) + "end", want: fault.TooLarge}, // CVE-2025-47911 in x/net/html
		"empty paragraphs": {source: long("<p></p>", 1_000_000), want: fault.TooLarge},

		"deep and long":         {source: long(`<div class="cookie">`, 400) + long("<p>x", 400_000), want: fault.TooLarge},
		"deep lists":            {source: long(long("<ul><li>x", 200)+long("</ul>", 200), 1000), want: fault.TooLarge},
		"long text, many times": {source: long(`<div itemscope itemprop=a>`, 400) + long("x ", 1_000_000), want: fault.TooLarge},
		"too many parts":        {source: long("<li>x", 1_500_000), want: fault.TooLarge},
		"long base":             {source: `<base href="https://a.example/` + long("a", 500_000) + `/">` + long("<a href=x>y</a>", 50_000), want: fault.TooLarge},

		// The parser opens unclosed formatting again in every paragraph.
		"formatting left open":           {source: "<p>" + many(400, "<b id=%d>") + long("<p>x", 100_000)},
		"formatting, all the plain ones": {source: "<p>" + long("<b><big><code><em><font><i><s><small><strike><strong><tt><u>", 3) + long("<p>x", 200_000)},

		"brackets":              {source: "<p>" + long("[", 1_000_000)},
		"images":                {source: "<p>" + long("![", 500_000)},
		"one label for all":     {source: `<form><label>` + long("word ", 10_000) + long("<input name=a>", 50_000)},
		"one long label, by id": {source: `<form><label for=x>` + long("word ", 100_000) + `</label>` + long("<input id=x name=a>", 50_000)},
		"one value, many names": {source: `<div itemscope><p itemprop="` + many(50_000, "n%d ") + `">` + long("word ", 100_000) + `</div>`},
		"items in items":        {source: `<div itemscope>` + long(`<div itemscope itemprop="a b c d e f g h">`, 9) + "<p itemprop=x>text"},
		"scopes and names":      {source: `<div itemscope>` + long("<div itemprop=b>", 150) + long(`<div itemprop=a itemscope>`, 150) + long("<p itemprop=c>", 60_000)},

		"hidden in hidden":    {source: long(`<div hidden class="slide skeleton">`, 400) + "<h1>x</h1>" + long(`<p hidden class="slide skeleton">x`, 40_000)},
		"one spoken by many":  {source: "<p>" + long(`<b style="text-indent:-9999px">x</b><!---->`, 200_000)},
		"parts sent late":     {source: long("<!--$?-->", 20_000) + many(20_000, `<!--$?--><template id="B:%d"></template>`) + many(20_000, `<div hidden id="S:%d">x</div>`)},
		"parts in each other": {source: many(20_000, `<div hidden id="S:%[1]d"><template id="B:%[1]d"></template></div>`) + "<script>" + many(20_000, `$RC("B:%[1]d","S:%[1]d")`)},
		"tables in tables":    {source: long("<table><tr><td>", 100) + long("<table><tr><td><ul><li>x</table>", 2_000)},
		"buttons in headings": {source: long("<h2><button><p>x", 60_000)},
	} {
		t.Run(name, func(t *testing.T) {
			defer watch(t, 2<<30, 90*time.Second)()
			err := everything(tc.source)
			var got fault.Code
			if err != nil {
				got = fault.From(err, fault.Internal).Code
			}
			if got != tc.want {
				t.Errorf("got %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}

func many(n int, format string) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, format, i)
	}
	return b.String()
}

func TestSpansAreCapped(t *testing.T) {
	p := parse(t, `<table><tr><th colspan="1000">Codes</th></tr><tr><td colspan="2" rowspan="0">a</td><td>b</td></tr></table>`)
	out := p.Content(false).HTML()
	contains(t, out, `colspan="100"`, `colspan="2"`)
	if table := p.Tables()[0]; len(table.Headers) != 100 {
		t.Errorf("got %d columns", len(table.Headers))
	}
}

// TestFormattingGetsItsNameBack reads a page on which formatting could get out of hand.
func TestFormattingGetsItsNameBack(t *testing.T) {
	icons := many(200, `<i class="icon-%d"></i>`) + strings.Repeat("<p>x</p>", 20_000)
	p := parse(t, `<p title="<b >">One <B>bold</B>, <strong class="x">strong</strong> <code class="language-go">a <i>b</i></code></p>
		<script type="application/ld+json">{"@type":"Thing","name":"<b >x</b>"}</script>`+icons)
	text, err := p.Content(false).Markdown()
	if err != nil || !strings.HasPrefix(text, "One **bold**, **strong** `a b`") {
		t.Errorf("got %.200s, %v", text, err)
	}
	if got := p.Select(`strong.x, [title="<b >"] b, i.icon-7`); len(got) != 3 {
		t.Errorf("got %q", got)
	}
	if got := p.StructuredData(); !reflect.DeepEqual(got, []any{map[string]any{"@type": "Thing", "name": "<b >x</b>"}}) {
		t.Errorf("got %v", got)
	}
}

func FuzzPageToMarkdown(f *testing.F) {
	files, _ := filepath.Glob("testdata/*.html")
	for _, name := range files {
		source, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(source))
	}
	f.Add(`<table><tr><th colspan="9007199254740991">a<td rowspan=100><tr><td><math><td colspan=9>b</table>`)
	f.Add(`<p><b id=1><i><b id=2><p>x<ul><li><blockquote><pre>` + "`\n")
	f.Fuzz(func(t *testing.T, source string) {
		start := time.Now()
		if err := everything(source); err != nil {
			if e, ok := errors.AsType[*fault.Error](err); !ok || e.Code != fault.TooLarge {
				t.Error(err)
			}
		}
		if took := time.Since(start); took > 20*time.Second {
			t.Errorf("took %v", took)
		}
	})
}

// TestLongAddresses reads pages with a long address of their own, which their links repeat, or do not.
func TestLongAddresses(t *testing.T) {
	long := strings.Repeat("a", 6000)
	product := `<div class="card" data-id="1"><h2 class="t"><a class="l" href="/p/1">Rye</a></h2><p class="p">4.20</p><img class="i" src="/i/1.jpg"></div>`
	for name, tc := range map[string]struct {
		at, source string
		want       fault.Code
	}{
		"a long query":            {at: "https://a.example/list?" + long, source: strings.Repeat(product, 20_000)},
		"a long path":             {at: "https://a.example/" + long + "/", source: strings.Repeat(product, 20_000)},
		"links in a long path":    {at: "https://a.example/" + long + "/", source: strings.Repeat("<a href=1>a</a>", 18_000), want: fault.TooLarge},
		"links in a long base":    {at: "https://a.example/", source: `<base href="/` + long + `/">` + strings.Repeat("<a href=1>a</a>", 18_000), want: fault.TooLarge},
		"places on the page":      {at: "https://a.example/?" + long, source: many(18_000, "<a href=#%d>a</a>"), want: fault.TooLarge},
		"queries on a long path":  {at: "https://a.example/" + long, source: many(18_000, "<a href=?%d>a</a>"), want: fault.TooLarge},
		"lazy images":             {at: "https://a.example/" + long + "/", source: many(18_000, "<img data-src=%d>"), want: fault.TooLarge},
		"image sets":              {at: "https://a.example/" + long + "/", source: many(18_000, `<img srcset="%d 2x">`), want: fault.TooLarge},
		"forms without an action": {at: "https://a.example/?" + long, source: strings.Repeat("<form></form>", 18_000), want: fault.TooLarge},
		"values without a source": {at: "https://a.example/" + long + "/", source: "<p itemscope>" + strings.Repeat("<img itemprop=a src=1>", 18_000), want: fault.TooLarge},
	} {
		at, _ := url.Parse(tc.at)
		_, err := Parse(tc.source, at)
		var got fault.Code
		if err != nil {
			got = fault.From(err, fault.Internal).Code
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

// TestManyBodyTags has a page that makes the parser add the attributes of one body tag after the other to the first.
func TestManyBodyTags(t *testing.T) {
	var b strings.Builder
	b.WriteString("<body")
	for i := range 20_000 {
		fmt.Fprintf(&b, " a%d", i)
	}
	source := b.String() + ">" + strings.Repeat("<body x>", 60_000)
	at, _ := url.Parse("https://site.example/")
	start := time.Now()
	if _, err := Parse(source, at); err != errTooMuch || time.Since(start) > 3*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}
