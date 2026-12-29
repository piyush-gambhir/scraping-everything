package main

import (
	"math"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// wanted is what a page must bring: what the reference saw on both of its visits.
type wanted struct {
	blocks []string // without spaces and punctuation, each once
	words  map[string][]string
	links  map[string]bool
	prices map[string]bool
}

// found is the share of what was wanted that came back, from 0 to 1. A share of nothing is -1.
type found struct {
	Text   float64 `json:"text"`
	Links  float64 `json:"links"`
	Prices float64 `json:"prices"`
}

// plain keeps the letters and digits of a text, because spaces and signs depend on how it is written down.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func wordsOf(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
}

// blocksOf returns the texts long enough to say something, each once.
func blocksOf(texts []string) (blocks []string, words map[string][]string) {
	words = map[string][]string{}
	for _, text := range texts {
		p := plain(text)
		if len(p) < 3 || words[p] != nil {
			continue
		}
		words[p] = wordsOf(text)
		blocks = append(blocks, p)
	}
	return blocks, words
}

// linkKey is an address without what changes from visit to visit.
func linkKey(address string) string {
	u, err := url.Parse(address)
	if err != nil || !strings.HasPrefix(u.Scheme, "http") {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Host), "www.") + strings.TrimRight(u.Path, "/")
}

func linksOf(addresses []string) map[string]bool {
	set := map[string]bool{}
	for _, a := range addresses {
		if key := linkKey(a); key != "" {
			set[key] = true
		}
	}
	return set
}

var price = regexp.MustCompile(`(?i)(?:[$£€₹¥]|\b(?:Rs\.?|USD|EUR|GBP|INR|AED|CHF|kr\.?|R\$))\s?\d[\d.,']*|\b\d[\d.,']*\s?(?:€|£|₹|円|元|zł|kr\b|USD\b|EUR\b|CHF\b|AED\b)`)

func pricesOf(texts []string) map[string]bool {
	set := map[string]bool{}
	for _, text := range texts {
		for _, p := range price.FindAllString(text, -1) {
			amount := strings.Trim(strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' || r == '.' || r == ',' {
					return r
				}
				return -1
			}, p), ".,")
			if amount != "" {
				set[amount] = true
			}
		}
	}
	return set
}

// want keeps what both visits saw.
func want(a, b *seen) *wanted {
	w := &wanted{links: linksOf(a.Links), prices: pricesOf(a.Blocks)}
	blocks, words := blocksOf(a.Blocks)
	other := textOf(strings.Join(b.Blocks, "\n"))
	w.words = words
	for _, block := range blocks {
		if other.has(block, words[block]) {
			w.blocks = append(w.blocks, block)
		}
	}
	keep(w.links, linksOf(b.Links))
	keep(w.prices, pricesOf(b.Blocks))
	return w
}

func keep(set, other map[string]bool) {
	for key := range set {
		if !other[key] {
			delete(set, key)
		}
	}
}

// text is a page's text, ready to be searched.
type text struct {
	plain    string
	triplets map[string]bool // every three words in a row
}

func textOf(s string) *text {
	t := &text{plain: plain(s), triplets: map[string]bool{}}
	words := wordsOf(s)
	for i := range len(words) - 2 {
		t.triplets[strings.Join(words[i:i+3], " ")] = true
	}
	return t
}

// has reports whether a block is in the text: as it is, or for a longer one at least four fifths of it,
// because an engine may put a phone number or a hidden word in between.
func (t *text) has(block string, words []string) bool {
	if strings.Contains(t.plain, block) {
		return true
	}
	if len(words) < 8 {
		return false
	}
	there := 0
	for i := range len(words) - 2 {
		if t.triplets[strings.Join(words[i:i+3], " ")] {
			there++
		}
	}
	return there*5 >= (len(words)-2)*4
}

func share(there, all int) float64 {
	if all == 0 {
		return -1
	}
	return math.Round(1000*float64(there)/float64(all)) / 1000
}

func (w *wanted) in(s string, links []string) found {
	t := textOf(s)
	there := 0
	for _, block := range w.blocks {
		if t.has(block, w.words[block]) {
			there++
		}
	}
	return found{Text: share(there, len(w.blocks)), Links: overlap(w.links, linksOf(links)), Prices: overlap(w.prices, pricesOf(strings.Split(s, "\n")))}
}

func overlap(wanted, there map[string]bool) float64 {
	n := 0
	for key := range wanted {
		if there[key] {
			n++
		}
	}
	return share(n, len(wanted))
}

// extra is the share of the text's lines that the reference saw on neither visit: notices, closed menus,
// or text that should have stayed hidden.
func extra(s string, a, b *seen) float64 {
	reference := textOf(strings.Join(append(append([]string{}, a.Blocks...), b.Blocks...), "\n"))
	blocks, words := blocksOf(strings.Split(s, "\n"))
	n := 0
	for _, block := range blocks {
		if !reference.has(block, words[block]) {
			n++
		}
	}
	return share(n, len(blocks))
}
