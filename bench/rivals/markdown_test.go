package main

import (
	"slices"
	"testing"
)

// The same small page as each tool writes it, made up. All of them must score the same.
var samples = map[string]string{
	"ours": "# Rye & Co\n\nFresh bread, *every* day. [Order\\_now](https://a.example/order) or call.\n\n" +
		"[![Loaf](https://a.example/1.jpg)\n\n**Rye loaf**\n\n€4.20](https://a.example/rye)\n\n| Day | Hours |\n| --- | --- |\n| Monday | 8 \\| 12 |\n\n1. Mix the flour\n2. Bake it\n\n```\na_b = \"<b>\"\n```\n",
	"crawl4ai": "# Rye & Co\nFresh bread, _every_ day. [Order_now](https://a.example/order) or call.\n" +
		"[ ![Loaf](https://a.example/1.jpg) **Rye loaf** €4.20 ](https://a.example/rye \"See the rye\")\nDay | Hours  \n---|---  \nMonday | 8 | 12  \n  1. Mix the flour\n  2. Bake it\n\n\n```\na_b = \"<b>\"\n```\n",
	"firecrawl": "Rye & Co\n========\n\nFresh bread, _every_ day. [Order\\_now](https://a.example/order) or call.\n\n" +
		"[![Loaf](https://a.example/1.jpg)\\\n\\\n**Rye loaf**\\\n\\\n€4.20](https://a.example/rye)\n\n| Day | Hours |\n| --- | --- |\n| Monday | 8 \\| 12 |\n\n1.  Mix the flour\n2.  Bake it\n\n```js\na_b = \"<b>\"\n```\n",
	"jina": "Rye &amp; Co\n--------\n\nFresh bread, _every_ day. [Order\\_now](/order) or call.\n\n" +
		"[![Image 1: Loaf](https://a.example/1.jpg) **Rye loaf** €4.20](https://a.example/rye)\n\nDay<br>Hours\n\nMonday 8 12\n\n1.   Mix the flour\n2.   Bake it\n\n`a_b = \"<b>\"`\n",
	"references": "# Rye & Co\n\nFresh bread, every day. [Order_now][1] or call.\n\n[Rye loaf €4.20][rye]\n\n> Day\n> Hours\n\n- Monday\n  8 12\n\n1) Mix the flour\n2) Bake it\n\n~~~\na_b = \"<b>\"\n~~~\n\n[1]: https://a.example/order\n[rye]: <https://a.example/rye> \"Rye\"\n",
}

func TestSamplesScoreTheSame(t *testing.T) {
	page := &seen{
		Blocks: []string{"Rye & Co", "Fresh bread, every day. Order_now or call.", "Rye loaf", "€4.20", "Day", "Hours", "Monday", "8 | 12", "Mix the flour", "Bake it", `a_b = "<b>"`},
		Links:  []string{"https://a.example/order", "https://a.example/rye"},
	}
	w := want(page, page)
	for tool, markdown := range samples {
		got := plainMarkdown(markdown, "https://a.example/")
		if f := w.in(got.text, got.links); f != (found{Text: 1, Links: 1, Prices: 1}) {
			t.Errorf("%s: found %+v in %q %q", tool, f, got.text, got.links)
		}
		if e := extra(got.lines, page, page); e != 0 {
			t.Errorf("%s: %v extra in %q", tool, e, got.lines)
		}
	}
}

func TestMarkdown(t *testing.T) {
	for in, want := range map[string]struct {
		text  string
		links []string
	}{
		"[a](https://b.example/x_(y)) c":              {"a c", []string{"https://b.example/x_(y)"}},
		"[a](<https://b.example/x y>)":                {"a", []string{"https://b.example/x%20y"}},
		"[a [b] c](../d 'e (f)')":                     {"a [b] c", []string{"https://a.example/d"}},
		"[not a link] and [x](":                       {"[not a link] and [x](", nil},
		`\[a\](b) 2\. c \# 5 &lt; 6 &amp;amp;`:        {"[a](b) 2. c # 5 < 6 &amp;", nil},
		"<https://b.example/?a=1&b=2> <span>x</span>": {"https://b.example/?a=1&b=2 x", []string{"https://b.example/?a=1&b=2"}},
		`<a class="x" href="/y">z</a> 1 < 2 > 1`:      {"z 1 < 2 > 1", []string{"https://a.example/y"}},
		"![only a picture](x.png) ![](y.png)text":     {" text", nil},
		"- [ ] milk\n  * - eggs":                      {"milk\neggs", nil},
		"``a ` b`` ~~old~~ **£5**":                    {"a ` b old £5", nil},
		"```\n[no](x) &amp; **\n```\n[yes](/z)":       {"\n[no](x) &amp; **\n\nyes", []string{"https://a.example/z"}},
		"a fence that never ends\n```\n[x](/y)":       {"a fence that never ends\n\nx", []string{"https://a.example/y"}},
		"[#5](https://a.example/5)\n#hashtag\n# ":     {"#5\n#hashtag\n", []string{"https://a.example/5"}},
	} {
		if got := plainMarkdown(in, "https://a.example/shop/"); got.text != want.text || !slices.Equal(got.links, want.links) {
			t.Errorf("%q: got %q %q", in, got.text, got.links)
		}
	}
	got := plainMarkdown("1. First\n12) Second\n\n3 apples", "")
	if got.lines != " First\n Second\n\n3 apples" || got.text != "1. First\n12) Second\n\n3 apples" {
		t.Errorf("got %q and %q", got.lines, got.text)
	}
}

func FuzzMarkdown(f *testing.F) {
	for _, s := range samples {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { plainMarkdown(s, "https://a.example/") })
}
