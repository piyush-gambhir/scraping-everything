package main

import (
	"fmt"
	"hash/fnv"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// This file is copied from bench/score, which is a program and cannot be imported. A test fails if the two
// differ. compare.go and chromium.go are links to the files there, and visible.js is a copy, because Go does
// not embed links.

// reference is what the patient Chromium saw, as numbers.
type reference struct {
	Error  string `json:"error,omitempty"`
	Status int    `json:"status"`
	// Blocks, Links and Prices are those of both visits. Same is the share of the first visit's blocks that
	// the second one had too.
	Blocks int     `json:"blocks"`
	Links  int     `json:"links"`
	Prices int     `json:"prices"`
	Same   float64 `json:"same"`
	// Early is the share of the blocks that were there before the page was scrolled.
	Early    float64 `json:"early"`
	Framed   int     `json:"framed"`
	Shadowed int     `json:"shadowed"`
	Closed   int     `json:"closed"`
	Notices  int     `json:"notices"`
}

// Found is found with a name that JSON can use.
type Found = found

func load(name, only string) ([]*site, error) {
	raw, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var sites []*site
	for line := range strings.Lines(string(raw)) {
		f := strings.Fields(line)
		if len(f) != 3 || f[0][0] == '#' || !slices.ContainsFunc(strings.Split(only, ","), func(part string) bool { return strings.Contains(f[2], part) }) {
			continue
		}
		u, err := url.Parse(f[2])
		if err != nil {
			return nil, err
		}
		sites = append(sites, &site{Kind: f[0], Builder: f[1], URL: f[2], Aside: aside(u.Hostname()), Reads: map[string]*read{}})
	}
	return sites, nil
}

// aside puts a third of the sites apart, always the same ones, with all their pages.
func aside(host string) bool {
	owner, err := publicsuffix.EffectiveTLDPlusOne(host)
	return err == nil && mix(owner)%3 == 0
}

func mix(s string) uint32 {
	h := fnv.New32a()
	io.WriteString(h, s)
	return h.Sum32()
}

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
