package page

import (
	"strings"
	"testing"
)

// TestQuickLooksMissNothing compares the shortcuts with the patterns that they stand for.
func TestQuickLooksMissNothing(t *testing.T) {
	for r := rune(0x80); r < 0x110000; r++ {
		if s := strings.Repeat(string(r), 2); smuggled.MatchString(s) && !mayBeSmuggled(s) || smuggled.MatchString(string(r)) && !mayBeSmuggled(string(r)) {
			t.Fatalf("%U was missed", r)
		}
	}
	flag := "\U0001F3F4\U000E0067\U000E0062\U000E0065\U000E007F"
	if !mayBeSmuggled("a "+flag) || mayBeSmuggled("Grüße, 日本 – “quoted” 😀") {
		t.Error("the quick look is wrong about a flag or an ordinary text")
	}
	for source, want := range map[string]int{
		"<b>x</b><B class=x>y<b>z<b><b><b>":    4,
		"<br><body><i\n><strong/><a><strikes>": 2,
		"<b":                                   0, "< b>": 0, "<u>": 1, "<Font size=1><font size=1>": 2,
	} {
		if got := openFormatting(source); got != want {
			t.Errorf("%q: got %d, want %d", source, got, want)
		}
	}
}
