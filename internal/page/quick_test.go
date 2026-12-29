package page

import (
	"strings"
	"testing"
	"unicode/utf8"
)

var widthless = []string{"\u180e", "\u200b", "\u200d", "\u2060", "\u2064", "\ufeff", "\ufe00", "\ufe0f"}

// TestQuickLooksMissNothing compares the shortcuts with the patterns that they stand for.
func TestQuickLooksMissNothing(t *testing.T) {
	for r := rune(0x80); r < 0x110000; r++ {
		if s := strings.Repeat(string(r), 2); smuggled.MatchString(s) && !mayBeSmuggled(s) || smuggled.MatchString(string(r)) && !mayBeSmuggled(string(r)) {
			t.Fatalf("%U was missed", r)
		}
	}
	for _, a := range widthless {
		for _, b := range widthless {
			// Three, because the pattern takes two only of one kind.
			if s := "a" + a + b + b; smuggled.MatchString(s) && !mayBeSmuggled(s) {
				t.Fatalf("%q was missed", s)
			}
			if s := a + "a" + b; mayBeSmuggled(s) {
				t.Fatalf("there is nothing in %q", s)
			}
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
	for _, name := range strings.FieldsFunc(notice.String()+consentTool.String()+"|cky-", func(r rune) bool { return !strings.ContainsRune("-abcdefghijklmnopqrstuvwxyz", r) }) {
		if name = "x " + strings.ToUpper(name); (notice.MatchString(name) || consentTool.MatchString(name)) && !mayBeNotice(name) {
			t.Errorf("%q was missed", name)
		}
	}
	if mayBeNotice("flex items-center gap-4 text-base") {
		t.Error("an ordinary name looks like a notice")
	}
}

// TestTidy compares it with what it stands for, on every character and on texts of several.
func TestTidy(t *testing.T) {
	texts := []string{"", " ", "a", " a", "a ", "a b", "\xff \xc2", "日本\u3000語", "a\u00a0\u200bb"}
	for r := range rune(0x3100) {
		texts = append(texts, "a"+string(r)+"b"+string(r))
	}
	texts = append(texts, "\ufeffa\uffef \U0001F600")
	for _, s := range texts {
		want := strings.Join(strings.FieldsFunc(s, IsSpace), " ")
		if got := tidy(s); got != want || tidyLength(s) != utf8.RuneCountInString(want) {
			t.Fatalf("%q: got %q and %d", s, got, tidyLength(s))
		}
	}
}
