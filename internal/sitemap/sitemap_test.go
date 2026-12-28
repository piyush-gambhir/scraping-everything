package sitemap

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/url"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func zipped(s string) string {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(s))
	z.Close()
	return b.String()
}

func TestWalk(t *testing.T) {
	files := map[string]string{
		"https://a.example/index.xml": `<?xml version="1.0"?><sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
			<sitemap><loc> https://a.example/one.xml </loc></sitemap><sitemap><loc>https://a.example/two.xml.gz</loc></sitemap>
			<sitemap><loc>https://a.example/index.xml</loc></sitemap><sitemap><loc>https://a.example/missing.xml</loc></sitemap></sitemapindex>`,
		"https://a.example/one.xml": `<urlset><url><loc>https://a.example/1?a=1&amp;b=2</loc><lastmod>2026-01-02</lastmod></url>
			<url><loc>https://a.example/2</loc><image:image xmlns:image="x"><image:loc>https://a.example/i.png</image:loc></image:image></url></urlset>`,
		"https://a.example/two.xml.gz": zipped(`<urlset><url><loc>https://a.example/3</loc></url><url><loc>https://a.example/4</loc>`),
		"https://a.example/list.txt":   "https://a.example/5\nnot an address\n",
	}
	fetch := func(_ context.Context, u *url.URL) []byte { return []byte(files[u.String()]) }
	var got []Entry
	Walk(t.Context(), []string{"https://a.example/index.xml", "https://a.example/list.txt"}, fetch, func(e Entry) bool {
		got = append(got, e)
		return true
	})
	want := []Entry{
		{"https://a.example/5", ""}, {"https://a.example/1?a=1&b=2", "2026-01-02"}, {"https://a.example/2", ""}, {"https://a.example/3", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}

	got = nil
	Walk(t.Context(), []string{"https://a.example/index.xml"}, fetch, func(e Entry) bool {
		got = append(got, e)
		return false
	})
	if len(got) != 1 {
		t.Errorf("went on after being told to stop: %v", got)
	}
}

func TestWalkIsBounded(t *testing.T) {
	calls := 0
	Walk(t.Context(), []string{"https://a.example/0"}, func(_ context.Context, u *url.URL) []byte {
		calls++
		body := "<sitemapindex>"
		for i := range 100 {
			body += fmt.Sprintf("<sitemap><loc>https://a.example/%d-%d</loc></sitemap>", calls, i)
		}
		return []byte(body + "</sitemapindex>")
	}, func(Entry) bool { return true })
	if calls > maxFiles {
		t.Errorf("read %d files", calls)
	}
}

// TestEndlessElements reads sitemaps that a reader would keep in memory whole, again and again.
func TestEndlessElements(t *testing.T) {
	long := strings.Repeat("a", 20<<20)
	for name, body := range map[string]string{
		"address": "<urlset><url><loc>http://a.example/" + long + "</loc></url>",
		"comment": "<urlset><!--" + long + "--><url><loc>http://a.example/</loc></url>",
		"packed":  zipped("<urlset>" + strings.Repeat("<url><x>a</x></url>", 500_000) + "<url><loc>http://a.example/</loc></url>"),
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		found := 0
		Walk(t.Context(), []string{"http://a.example/s.xml"}, func(context.Context, *url.URL) []byte { return []byte(body) },
			func(Entry) bool { found++; return true })
		runtime.ReadMemStats(&after)
		if want := map[string]int{"packed": 1}[name]; found != want {
			t.Errorf("%s: %d addresses", name, found)
		}
		if peak := int64(after.HeapSys-before.HeapSys) >> 20; peak > 40 {
			t.Errorf("%s: the heap grew by %d MB", name, peak)
		}
	}
}
