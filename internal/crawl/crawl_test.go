package crawl

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func parse(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return u
}

func TestScope(t *testing.T) {
	s := NewScope(parse("https://www.site.example/"), false, []string{"/blog/*", "https://site.example/about"}, []string{"*?print=*", "/blog/old*"})
	for raw, want := range map[string]bool{
		"https://site.example/blog/1": true, "http://www.site.example/blog/x/y": true, "https://site.example/about": true,
		"https://site.example/shop": false, "https://site.example/blog/1?print=1": false, "https://site.example/blog/old-news": false,
		"https://other.example/blog/1": false, "https://shop.site.example/blog/1": false, "https://evilsite.example/blog/1": false,
		"https://site.example/blog/plan.PDF": false, "mailto:a@site.example": false,
	} {
		if got := s.Follow(parse(raw)); got != want {
			t.Errorf("%s: got %v", raw, got)
		}
	}
	sub := NewScope(parse("https://site.example/"), true, nil, nil)
	if !sub.Follow(parse("https://shop.site.example/x")) || sub.Follow(parse("https://evilsite.example/")) {
		t.Error("subdomains are not told apart")
	}
}

func TestNormalize(t *testing.T) {
	for raw, want := range map[string]string{
		"HTTPS://Site.Example:443#top":                     "https://site.example/",
		"http://site.example:80/a?utm_source=x&b=1&gclid=": "http://site.example/a?b=1",
		"http://site.example:8080/a/?":                     "http://site.example:8080/a/",
	} {
		if got := Normalize(parse(raw)).String(); got != want {
			t.Errorf("%s: got %s", raw, got)
		}
	}
}

func TestFrontier(t *testing.T) {
	start := parse("https://site.example")
	f := Frontier{Scope: NewScope(start, false, nil, nil), MaxDepth: 1}
	f.Start(start)
	first, _ := f.Next()
	f.Add(first, []string{"https://site.example/a", "https://site.example/a#x", "https://site.example/", "https://site.example/b", "::bad"})
	f.Seen(parse("https://site.example/c"))
	var got []string
	for {
		p, ok := f.Next()
		if !ok {
			break
		}
		got = append(got, p.URL.Path)
		f.Add(p, []string{"https://site.example/too-deep"})
	}
	if !slices.Equal(got, []string{"/a", "/b"}) {
		t.Errorf("got %v", got)
	}
}

// TestFrontierIsBounded adds links from pages that make them as long and as many as they can.
func TestFrontierIsBounded(t *testing.T) {
	start := parse("https://site.example/")
	f := Frontier{Scope: NewScope(start, false, nil, nil), MaxDepth: 1}
	f.Start(start)
	first, _ := f.Next()
	f.Add(first, []string{"https://site.example/" + strings.Repeat("a", 5000)})
	if _, ok := f.Next(); ok {
		t.Error("a very long address was queued")
	}
	var links []string
	for i := range 100_000 {
		links = append(links, fmt.Sprintf("https://site.example/%d%s", i, strings.Repeat("a", 3900)))
	}
	f.Add(first, links)
	total := 0
	for {
		p, ok := f.Next()
		if !ok {
			break
		}
		total += len(p.URL.String())
	}
	if total < 10<<20 || total > MaxBytes {
		t.Errorf("%d MB are queued", total>>20)
	}
}
