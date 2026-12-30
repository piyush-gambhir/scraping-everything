package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// readable is how many blocks of text make a page worth a comparison.
const readable = 5

// verdict says what a read is worth.
func verdict(s *site, r *read) string {
	there := s.Reference != nil && s.Reference.Error == "" && s.Reference.Blocks >= readable
	switch {
	case s.Kind == "gone" && r.Outcome == "ok":
		return "false success"
	case s.Kind == "gone":
		return "good"
	case r.Outcome == "ok" && there && r.Found != nil && r.Text < 0.5:
		return "false success"
	case r.Outcome == "ok":
		return "good"
	case there && s.Reference.Status < 400:
		return "false failure"
	}
	return "failure"
}

func (r report) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Scoreboard %s, %s\n\n%d public pages. Shares are of what a patient Chromium saw on both of its visits.\n", r.Name, r.Date, len(r.Sites))
	for _, aside := range []bool{false, true} {
		title := "To tune on"
		if aside {
			title = "Kept aside"
		}
		sites := slices.DeleteFunc(slices.Clone(r.Sites), func(s *site) bool { return s.Aside != aside })
		fmt.Fprintf(&b, "\n## %s: %d pages\n\n", title, len(sites))
		b.WriteString("| Engine | Text | Links | Prices | Below 90% | Without a warning | Warned | False success | False failure | Not in reference | Browser used | Median s | 90% s | Median MB |\n|---|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
		for _, engine := range engines {
			fmt.Fprintf(&b, "| %s | %s |\n", engine, summary(sites, engine))
		}
		b.WriteString("\n`auto` by kind:\n\n| Kind | Pages | Text | Links | Prices | Below 90% | False success | False failure | Browser used |\n|---|---|---|---|---|---|---|---|---|\n")
		kinds := map[string][]*site{}
		for _, s := range sites {
			kinds[s.Kind] = append(kinds[s.Kind], s)
		}
		for _, kind := range slices.Sorted(maps.Keys(kinds)) {
			group := kinds[kind]
			c := collect(group, "auto")
			fmt.Fprintf(&b, "| %s | %d | %s | %s | %s | %d | %d | %d | %d |\n", kind, len(group), percent(c.text), percent(c.links), percent(c.prices), c.partial, c.wrong, c.missed, c.browser)
		}
		codes := map[string]int{}
		for _, s := range sites {
			if out := s.Reads["auto"].Outcome; out != "ok" {
				codes[out]++
			}
		}
		b.WriteString("\nFailures of `auto`:")
		for _, code := range slices.Sorted(maps.Keys(codes)) {
			fmt.Fprintf(&b, " %s %d.", code, codes[code])
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Processor time\n\n| Engine | Seconds for a page |\n|---|---|\n")
	for _, engine := range engines {
		fmt.Fprintf(&b, "| %s | %.2f |\n", engine, r.CPU[engine])
	}
	b.WriteString("\n## Every page\n\nShare of the text, or why the read failed. `same` is how much of the first visit's text the second visit had, `early` how much was there before scrolling.\n\n")
	b.WriteString("| Page | Blocks | Same | Early | http | blood | chromium | auto | auto did |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range r.Sites {
		mark, ref := "", cmp.Or(s.Reference, &reference{Same: -1, Early: -1})
		if s.Aside {
			mark = " (aside)"
		}
		fmt.Fprintf(&b, "| %s: %s%s | %d | %s | %s |", s.Kind, strings.TrimPrefix(s.URL, "https://"), mark, ref.Blocks, one(ref.Same), one(ref.Early))
		for _, engine := range engines {
			out := s.Reads[engine]
			if out.Outcome != "ok" || out.Found == nil {
				fmt.Fprintf(&b, " %s |", out.Outcome)
			} else {
				fmt.Fprintf(&b, " %s |", one(out.Text))
			}
		}
		fmt.Fprintf(&b, " %s |\n", s.Reads["auto"].Attempts)
	}
	return b.String()
}

type collected struct {
	text, links, prices, extra, seconds, size []float64
	partial, wrong, missed, browser           int
}

// collect gathers the numbers of an engine. A page that should have been read and was not counts as nothing.
func collect(sites []*site, engine string) (c collected) {
	add := func(list *[]float64, v float64) {
		if v >= 0 {
			*list = append(*list, v)
		}
	}
	for _, s := range sites {
		r := s.Reads[engine]
		switch verdict(s, r) {
		case "false success":
			c.wrong++
		case "false failure":
			c.missed++
			c.text = append(c.text, 0)
			continue
		}
		if r.Engine == "blood" || r.Engine == "chromium" {
			c.browser++
		}
		if r.Outcome != "ok" {
			continue
		}
		c.seconds, c.size = append(c.seconds, float64(r.MS)/1000), append(c.size, float64(r.Bytes)/1e6)
		if s.Kind == "gone" || r.Found == nil || s.Reference.Blocks < readable {
			continue
		}
		add(&c.text, r.Text)
		add(&c.links, r.Links)
		add(&c.prices, r.Prices)
		add(&c.extra, r.Extra)
		if r.Text < 0.9 {
			c.partial++
		}
	}
	return c
}

// warnings counts the reads that say that something may be missing, and those with less than 90% of the text that do not.
func warnings(sites []*site, engine string) (warned, silent int) {
	for _, s := range sites {
		r := s.Reads[engine]
		if len(r.Warned) > 0 && r.Outcome == "ok" && verdict(s, r) != "false failure" {
			warned++
		}
		if len(r.Warned) == 0 && collect([]*site{s}, engine).partial > 0 {
			silent++
		}
	}
	return warned, silent
}

func summary(sites []*site, engine string) string {
	c := collect(sites, engine)
	warned, silent := warnings(sites, engine)
	return fmt.Sprintf("%s | %s | %s | %d | %d | %d | %d | %d | %s | %d | %.1f | %.1f | %.2f", percent(c.text), percent(c.links), percent(c.prices),
		c.partial, silent, warned, c.wrong, c.missed, percent(c.extra), c.browser, at(c.seconds, 0.5), at(c.seconds, 0.9), at(c.size, 0.5))
}

func percent(v []float64) string {
	if len(v) == 0 {
		return "-"
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return fmt.Sprintf("%.1f%%", 100*sum/float64(len(v)))
}

func one(v float64) string {
	if v < 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", 100*v)
}

// at is the value below which a share of the values lies.
func at(v []float64, share float64) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[min(len(v)-1, int(share*float64(len(v))))]
}
