package page

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestShadowRootsAndFrames(t *testing.T) {
	for name, tc := range map[string]struct{ source, want string }{
		"slots in order": {`<x-card><b slot="price">4.20</b><h2 slot="title">Rye</h2>keeps for a week<template shadowrootmode="open"><slot name="title"></slot><p><slot></slot></p><slot name="price"></slot></template></x-card>`,
			"Rye keeps for a week 4.20"},
		"what no slot takes is not shown": {`<x-a><template shadowrootmode="open"><p>shown</p></template><p>not shown</p></x-a>`, "shown"},
		"a slot's own text":               {`<x-a><template shadowrootmode="open"><slot name="t">own <b>text</b></slot> <slot>nothing given</slot></template><i slot="t">given</i></x-a>`, "given nothing given"},
		"the first slot of a name wins":   {`<x-a><template shadowrootmode="open"><p>1 <slot></slot></p><p>2 <slot>none left</slot></p></template>x</x-a>`, "1 x 2 none left"},
		"a slot given to another": {`<x-outer><template shadowrootmode="open"><x-inner><template shadowrootmode="open">[<slot name="y"></slot>|<slot></slot>]</template><slot slot="y" name="x"></slot><slot></slot></x-inner></template><i slot="x">one</i>two</x-outer>`,
			"[one|two]"},
		"a hidden slot":            {`<x-a><template shadowrootmode="open">shown<slot style="display:none"></slot></template>hidden</x-a>`, "shown"},
		"a template is not shown":  {`<template><p>no</p></template><p>yes</p>`, "yes"},
		"a frame in its place":     {`<p>before</p><iframe srcdoc="<title>t</title><p>in &amp;amp; between</p>"></iframe><p>after</p>`, "before in & between after"},
		"a hidden frame":           {`<p>yes</p><iframe style="display:none" srcdoc="<p>no</p>"></iframe>`, "yes"},
		"a hidden part of a frame": {`<iframe srcdoc="<p>yes</p><p hidden>no</p>"></iframe>`, "yes"},
		"a frame in a component":   {`<x-a><template shadowrootmode="open"><iframe srcdoc="<x-b><template shadowrootmode=open>deep</template></x-b>"></iframe></template></x-a>`, "deep"},
		"a frame we do not have":   {`<p>yes</p><iframe src="/x">old browsers</iframe>`, "yes"},
	} {
		p, err := Parse(tc.source, &url.URL{Scheme: "https", Host: "a.example"})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(strings.Fields(p.Content(false).Text()), " "); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestFramesFromABrowser(t *testing.T) {
	const source = `<body><iframe srcdoc="<p>old</p>" m1-frame="<body><p>new</p></body>"></iframe><iframe srcdoc="<p>not seen</p>"></iframe></body>`
	p, err := ParseRendered(source, &url.URL{Scheme: "https", Host: "a.example"}, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Content(false).Text(); got != "new" {
		t.Errorf("got %q", got)
	}
}

func TestLinksInAFrame(t *testing.T) {
	p, err := Parse(`<a href="/a">a</a><iframe srcdoc="<base href='https://b.example/book/'><a href='now'>b</a><form action='/go'></form>"></iframe><iframe srcdoc="<a href='c'>c</a>"></iframe>`,
		&url.URL{Scheme: "https", Host: "a.example", Path: "/x/"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range p.Links() {
		got = append(got, l.URL)
	}
	if s := strings.Join(got, " "); s != "https://a.example/a https://b.example/book/now https://a.example/x/c" {
		t.Errorf("got %s", s)
	}
	if f := p.Forms(); len(f) != 1 || f[0].Action != "https://b.example/go" {
		t.Errorf("got %+v", f)
	}
}

// TestHostileParts has pages that would grow or take long when they are put together.
func TestHostileParts(t *testing.T) {
	nested := func(n int, open, inner, end string) string {
		return strings.Repeat(open, n) + inner + strings.Repeat(end, n)
	}
	limit := 5 * time.Second
	if withRaceDetector {
		limit *= 10
	}
	for name, source := range map[string]string{
		"hosts in hosts":  nested(120, `<x-a><template shadowrootmode=open>`+nested(100, "<p><b>", "<slot></slot>", "</b></p>")+`</template>`, "x", "</x-a>"),
		"many slots":      `<x-a><template shadowrootmode=open>` + strings.Repeat("<slot>y</slot>", 100_000) + `</template>` + strings.Repeat("<i>x</i>", 100_000) + `</x-a>`,
		"many hosts":      strings.Repeat(`<x-a><template shadowrootmode=open><slot></slot></template>x</x-a>`, 50_000),
		"many frames":     strings.Repeat(`<iframe srcdoc="<p>x"></iframe>`, 50_000),
		"a long base":     `<iframe srcdoc="<base href='https://b.example/` + strings.Repeat("x", 6000) + `/'>` + strings.Repeat("<a href=1>a</a>", 100_000) + `"></iframe>`,
		"frame in frames": `<iframe srcdoc="<iframe srcdoc='<iframe srcdoc=&quot;<iframe srcdoc=x></iframe>&quot;></iframe>'></iframe>"></iframe>`,
	} {
		start := time.Now()
		p, err := Parse(source, &url.URL{Scheme: "https", Host: "a.example"})
		if err == nil {
			p.Content(true).Text()
		}
		if took := time.Since(start); took > limit {
			t.Errorf("%s took %v", name, took)
		}
	}
}

func TestFrameBodyVisibility(t *testing.T) {
	for mark, source := range map[Mark]string{
		"":  `<p>now</p><iframe srcdoc="<body hidden><p>old</p></body>"></iframe>`,
		"m": `<body><p>now</p><iframe m-frame="<body m-hidden=all><p>old</p></body>"></iframe></body>`,
	} {
		p, err := ParseRendered(source, &url.URL{}, mark)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Content(false).Text(); got != "now" {
			t.Errorf("%q: %q", mark, got)
		}
	}
	// A name on the body of a frame is not one of the page.
	p, err := Parse(`<main><p>now</p><iframe srcdoc="<body class=footer id=x><p>and then</p></body>"></iframe></main>`, &url.URL{})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Content(true).HTML(); strings.Contains(got, "footer") || !strings.Contains(got, "and then") {
		t.Errorf("got %s", got)
	}
}

func TestVisibleExpectations(t *testing.T) {
	p, err := Parse(`<div id="price"><span hidden>$9</span></div><div id="photo"><span hidden><img></span></div><div style="font-size:0">hidden<span style="font-size:16px">shown</span></div>`, &url.URL{})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Lacks(nil, []string{"#price", "#photo", "div > span[style]"}); strings.Join(got, ",") != "#price,#photo" {
		t.Errorf("missing %v", got)
	}
	if got := p.Select("#price"); len(got) != 1 || got[0] != "$9" {
		t.Errorf("selectors: %v", got)
	}
}

func TestComposedDepth(t *testing.T) {
	deep := strings.Repeat("<div>", 300)
	if _, err := Parse(deep+`<iframe srcdoc="`+deep+`x"></iframe>`, &url.URL{}); err != errTooMuch {
		t.Errorf("got %v", err)
	}
}
