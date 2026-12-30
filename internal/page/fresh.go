package page

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Adds reports whether the page says something that a text does not, but for a few words and notices about cookies. It
// compares what a browser shows with the text of the plain page.
func (p *Page) Adds(known string) bool {
	seen := map[[3]string]bool{}
	before := plainWords(known)
	for i := range before {
		seen[three(before, i)] = true
	}
	w := textWriter{visible: true, quiet: true}
	for _, n := range p.doc.Find("body").Nodes {
		w.node(n)
	}
	after := plainWords(w.String())
	old := make([]bool, len(after))
	for i := range after {
		if t := three(after, i); seen[t] {
			for j := i; j < min(i+3, len(after)); j++ {
				old[j] = true
			}
		}
	}
	fresh := 0
	for _, is := range old {
		if !is {
			fresh++
		}
	}
	return fresh >= 5 && fresh*50 >= len(after)
}

func three(words []string, i int) (t [3]string) {
	copy(t[:], words[i:min(i+3, len(words))])
	return t
}

// plainWords are the words of a text, with every number as 0, because clocks and counters change.
func plainWords(s string) []string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
	for i, word := range words {
		if unicode.IsDigit(rune(word[0])) {
			words[i] = "0"
		}
	}
	return words
}

func isConsent(n *html.Node) bool {
	for _, name := range []string{attr(n, "id"), attr(n, "class")} {
		if mayBeNotice(name) && (consentTool.MatchString(name) || notice.MatchString(name)) {
			return n.Data != "body" && n.Data != "main"
		}
	}
	return false
}
