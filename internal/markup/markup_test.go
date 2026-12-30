package markup

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func attributes(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, " a%d", i)
	}
	return b.String()
}

func TestManyMerges(t *testing.T) {
	many := attributes(20_000)
	for name, c := range map[string]struct {
		source string
		want   bool
	}{
		"ordinary":         {`<!doctype html><html lang="en" class='a b'><head></head><body class="x">text</body></html>`, false},
		"one huge body":    {"<body" + attributes(500_000) + ">", false},
		"documents in one": {strings.Repeat(`<html lang="en"><body class="a" id=b data-x='<body c d e>'>text</body></html>`, 500), false},
		"other tags":       {"<bodyguard" + many + ">" + strings.Repeat("<div x>", 100_000), false},
		"body":             {"<body" + many + ">" + strings.Repeat("<body x>", 1000), true},
		"html, first last": {strings.Repeat("<HTML x>", 1000) + "<Html" + many + ">", true},
		"spread out": {func() string {
			var b strings.Builder
			for i := range 3000 {
				fmt.Fprintf(&b, "<body a%d b%d=c d%d='e'>", i, i, i)
			}
			return b.String()
		}(), true},
		"the same ones":      {strings.Repeat("<body a b=c d='e'>", 50_000), false},
		"behind a quoted >":  {`<body x="><"` + many + ">" + strings.Repeat("<body x>", 1000), true},
		"behind a loose one": {`<script>"<body x="</script><body` + many + ">" + strings.Repeat("<body x>", 1000), true},
	} {
		if got := ManyMerges(c.source); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	for name, source := range map[string]string{
		"tags without an end": strings.Repeat("<body ", 800_000), "open quotes": strings.Repeat(`<body a="`, 500_000), "spaces": strings.Repeat("<body"+strings.Repeat(" ", 5000), 1000),
		"no attributes": strings.Repeat("<body>", 800_000), "slashes": strings.Repeat("<html/", 800_000),
	} {
		start := time.Now()
		ManyMerges(source)
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
}
