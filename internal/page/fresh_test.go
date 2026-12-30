package page

import (
	"strings"
	"testing"
)

func TestAdds(t *testing.T) {
	text := "We bake bread every morning from six and sell it until it is gone. Open 9 to 17. "
	known := strings.Repeat(text, 3)
	for name, tc := range map[string]struct {
		source string
		want   bool
	}{
		"nothing new":         {`<p>` + known, false},
		"another order":       {`<p>` + text + `<div>` + text, false},
		"a clock":             {`<p>` + known + ` 12:04:59`, false},
		"one word":            {`<p>` + known + `<b>Hello</b>`, false},
		"a notice":            {`<p>` + known + `<div id="onetrust-banner-sdk">We value your privacy and use cookies for many things that we list here.</div>`, false},
		"a hidden part":       {`<p>` + known + `<div aria-hidden="true">Rye bread with seeds and nuts for four euros</div>`, false},
		"a list":              {`<p>` + known + `<ul><li>Rye bread with seeds<li>White loaf for four euros</ul>`, true},
		"the whole of a page": {`<p>Rye bread with seeds and nuts for four euros`, true},
	} {
		if got := parse(t, tc.source).Adds(known); got != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
