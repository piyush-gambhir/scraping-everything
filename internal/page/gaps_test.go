package page

import (
	"strings"
	"testing"
)

func TestGaps(t *testing.T) {
	boxes := func(n int) string { return "<div>" + strings.Repeat("<div><p></p></div>", n/2) + "</div>" }
	for name, tc := range map[string]struct {
		source      string
		sure, maybe int
	}{
		"nothing missing":           {`<header>Bakery</header><div id="content"><p>Bread</p></div><footer>Closed on Sundays</footer>`, 0, 0},
		"a header and a footer":     {`<header><div></div><div class="x"></div></header><main>Bread</main><footer></footer>`, 2, 0},
		"a part of an article":      {`<header>Bakery</header><article>Bread<header></header></article>`, 0, 0},
		"a list of results":         {`<h1>Courses</h1><div id="search-results"></div>`, 1, 0},
		"one gap in another":        {`<div id="reviews"><div id="review-list"></div></div>`, 1, 0},
		"where a program goes":      {`<section id="newscast-mount"></section>`, 1, 0},
		"words in one name":         {`<div id="homeFooterAjax"></div>`, 1, 0},
		"a part of a word":          {`<div id="newscaster"></div><div id="approach"></div><div id="contentment"></div>`, 0, 0},
		"adverts and newsletters":   {`<div id="taboola-below-article-thumbnails"></div><div id="newsletter-list"></div><div id="klaviyo-content" class="signup"></div>`, 0, 0},
		"room that is kept":         {`<div style="min-height: 600px"></div><div style="min-height:20px"></div>`, 1, 0},
		"the frame of a list":       {boxes(24), 1, 0},
		"a small frame":             {boxes(12), 0, 1},
		"three lists":               {`<ul></ul><ul></ul><ol></ol>`, 3, 0},
		"a list":                    {`<ul></ul>`, 0, 0},
		"one that says it is busy":  {`<div aria-busy="true"><p>Loading</p></div>`, 1, 0},
		"things that show up later": {`<div id="cart-content"></div><div id="menu-overlay"></div><div id="nav" class="d-none"></div><div id="ads-list"></div>`, 0, 0},
		"what nobody sees":          {`<div hidden><div id="results"></div></div><div id="results" style="display:none"></div><dialog><div id="results"></div></dialog><template><div id="results"></div></template>`, 0, 0},
		"pictures and fields":       {`<div id="content"><img src="/a.jpg"></div><div id="product" style="background: url(/b.jpg)"></div><nav><input></nav>`, 0, 0},
	} {
		if got := parse(t, tc.source).Gaps(); got.Sure != tc.sure || got.Maybe != tc.maybe {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}
