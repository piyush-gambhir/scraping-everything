package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// These are the ways to read a page that are held against each other.
var (
	whole = []string{"ours auto", "ours always", "crawl4ai default", "crawl4ai patient", "firecrawl default", "firecrawl patient", "jina auto", "jina browser"}
	mains = []string{"ours main", "crawl4ai main", "firecrawl main", "jina main"}
)

func (r *report) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Beside other tools: %s, %s\n\n", r.Name, r.Date)
	in := slices.DeleteFunc(slices.Clone(r.Sites), func(s *site) bool { return s.Out != "" })
	fmt.Fprintf(&b, "%d of the %d pages on the list were tried, and %d are compared. It took %.0f minutes. [How it is done](../rivals/README.md), and what may favour whom.\n\n", len(r.Sites), r.Of, len(in), r.Minutes)
	b.WriteString("**We wrote this test, and tuned our program on the second part of the sites.** Only the first part, which was kept aside, is a fair comparison. Shares are of what a patient Chromium saw on both of its visits.\n")
	for _, aside := range []bool{true, false} {
		sites := slices.DeleteFunc(slices.Clone(in), func(s *site) bool { return s.Aside != aside })
		title := "Kept aside"
		if !aside {
			title = "Tuned on by us"
		}
		fmt.Fprintf(&b, "\n## %s: %d pages\n\n### The whole page\n\n", title, len(sites))
		b.WriteString("| Read with | Text | Against ours auto | Links | Prices | Below 90% | False success | False failure | Not in reference | Median s | 90% s | CPU s | Peak MB |\n|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
		for _, name := range whole {
			c := collect(sites, name)
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %d | %d | %s | %s |\n", name, percent(c.text), against(sites, name, "ours auto", shareOfText), percent(c.links), percent(c.prices),
				c.partial, c.wrong, c.missed, percent(c.extra), costs(sites, name, c))
		}
		marked := slices.DeleteFunc(slices.Clone(sites), func(s *site) bool { return s.Main == 0 || s.Kind == "gone" })
		fmt.Fprintf(&b, "\n### The main content: %d pages that mark theirs\n\n", len(marked))
		b.WriteString("| Read with | Main content | Against ours | Menus and footers | Not in reference | Failed | Median s | 90% s | CPU s | Peak MB | Median kB |\n|---|---|---|---|---|---|---|---|---|---|---|\n")
		for _, name := range mains {
			c := collect(marked, name)
			var main, around, size []float64
			failed := 0
			for _, s := range marked {
				v := s.Reads[name]
				main = append(main, shareOfMain(s, name))
				if v.Outcome != "ok" {
					failed++
					continue
				}
				size = append(size, float64(v.Bytes)/1e3)
				if v.Around != nil && *v.Around >= 0 {
					around = append(around, *v.Around)
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %s | %.1f |\n", name, percent(main), against(marked, name, "ours main", shareOfMain), percent(around), percent(c.extra), failed, costs(marked, name, c), at(size, 0.5))
		}
	}
	b.WriteString("\n## What it takes\n\n| Tool | Download MB | On disk MB | Idle MB | Peak MB | Idle cores | CPU s for a read, all in | Killed for memory |\n|---|---|---|---|---|---|---|---|\n")
	for _, name := range []string{"ours", "crawl4ai", "firecrawl"} {
		m := r.Machine[name]
		if m == nil {
			continue
		}
		var size, disk int64
		for _, i := range m.Images {
			size, disk = size+i.Size, disk+i.Disk
		}
		reads := 0
		for _, s := range r.Sites {
			for mode, v := range s.Reads {
				if strings.HasPrefix(mode, name+" ") && v.Outcome != notAsked {
					reads++
				}
			}
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %.2f | %.2f | %d |\n", name, size/1e6, disk/1e6, m.Before>>20, m.Memory>>20, m.Idle, m.CPU/float64(max(reads, 1)), m.Killed)
	}
	b.WriteString("\n## Pages that are not compared\n\n| Page | Why | Who read it all the same |\n|---|---|---|\n")
	for _, s := range r.Sites {
		if s.Out == "" {
			continue
		}
		var who []string
		for _, name := range slices.Concat(whole, mains) {
			if v := s.Reads[name]; v != nil && v.Outcome == "ok" {
				who = append(who, fmt.Sprintf("%s (%.1f kB)", name, float64(v.Bytes)/1e3))
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", strings.TrimPrefix(s.URL, "https://"), s.Out, strings.Join(who, ", "))
	}
	b.WriteString("\n## Every page\n\nShare of the text, or why the read failed.\n\n| Page | Blocks | " + strings.Join(whole, " | ") + " |\n|---|---|" + strings.Repeat("---|", len(whole)) + "\n")
	for _, s := range in {
		mark := ""
		if s.Aside {
			mark = " (aside)"
		}
		fmt.Fprintf(&b, "| %s: %s%s | %d |", s.Kind, strings.TrimPrefix(s.URL, "https://"), mark, s.Reference.Blocks)
		for _, name := range whole {
			if v := s.Reads[name]; v.Outcome != "ok" || v.Found == nil {
				fmt.Fprintf(&b, " %s |", v.Outcome)
			} else {
				fmt.Fprintf(&b, " %s |", one(v.Text))
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Settings\n\n")
	for _, name := range slices.Concat(whole, mains) {
		raw, _ := json.Marshal(r.Settings[name])
		fmt.Fprintf(&b, "- **%s**: `%s`\n", name, raw)
	}
	return b.String()
}

// costs are the time, processor time and memory of the reads that worked.
func costs(sites []*site, name string, c collected) string {
	var cpu, memory []float64
	for _, s := range sites {
		if v := s.Reads[name]; v.Outcome == "ok" && v.Memory > 0 {
			cpu, memory = append(cpu, v.CPU), append(memory, float64(v.Memory>>20))
		}
	}
	used := "- | -"
	if len(cpu) > 0 {
		sum := 0.0
		for _, v := range cpu {
			sum += v
		}
		used = fmt.Sprintf("%.2f | %.0f", sum/float64(len(cpu)), slices.Max(memory))
	}
	return fmt.Sprintf("%.1f | %.1f | %s", at(c.seconds, 0.5), at(c.seconds, 0.9), used)
}

// shareOfText is the number behind the column "Text", or -1 if the page has none.
func shareOfText(s *site, name string) float64 {
	if c := collect([]*site{s}, name); len(c.text) > 0 {
		return c.text[0]
	}
	return -1
}

func shareOfMain(s *site, name string) float64 {
	if v := s.Reads[name]; v.Outcome == "ok" && v.Main != nil {
		return *v.Main
	}
	return 0
}

// against is the mean difference to another way of reading on the pages that count for both, in points, with
// the range that 95 of 100 other choices of pages would give. If 0 is within the range, there is no winner.
func against(sites []*site, name, other string, value func(*site, string) float64) string {
	if name == other {
		return "-"
	}
	var differences []float64
	for _, s := range sites {
		if a, b := value(s, name), value(s, other); a >= 0 && b >= 0 {
			differences = append(differences, 100*(a-b))
		}
	}
	if len(differences) < 2 {
		return "-"
	}
	mean := func(pick func(i int) float64) float64 {
		sum := 0.0
		for i := range differences {
			sum += pick(i)
		}
		return sum / float64(len(differences))
	}
	random := rand.New(rand.NewPCG(1, 2))
	means := make([]float64, 2000)
	for i := range means {
		means[i] = mean(func(int) float64 { return differences[random.IntN(len(differences))] })
	}
	low, high := at(means, 0.025), at(means, 0.975)
	return fmt.Sprintf("%+.1f (%+.1f to %+.1f)", mean(func(i int) float64 { return differences[i] }), low, high)
}
