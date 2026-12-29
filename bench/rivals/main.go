// Command rivals reads the pages of bench/score with this program and with Firecrawl, Crawl4AI and Jina
// Reader, and scores all of them in the same way. It writes addresses and numbers, never the content of a page.
//
// It runs in a container beside the others: see README.md and run.sh.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
	"github.com/piyush-gambhir/scraping-everything/internal/robots"
	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// notAsked is a read that did not take place, for a reason that is not the tool's.
const notAsked = "not_asked"

type site struct {
	Kind    string `json:"kind"`
	Builder string `json:"builder"`
	URL     string `json:"url"`
	// Aside is true for the third of the sites that nobody may tune on.
	Aside bool `json:"aside"`
	// Out says why the page is not in the comparison. Empty if it is.
	Out       string           `json:"out,omitempty"`
	Reference *reference       `json:"reference,omitempty"`
	Main      int              `json:"main_blocks,omitempty"`
	Around    int              `json:"blocks_around,omitempty"`
	Reads     map[string]*read `json:"reads"`
}

type read struct {
	Outcome string  `json:"outcome"`
	Status  int     `json:"status,omitempty"`
	Engine  string  `json:"engine,omitempty"`
	MS      int64   `json:"ms"`
	CPU     float64 `json:"cpu_seconds,omitempty"`
	Memory  int64   `json:"peak_memory,omitempty"`
	Bytes   int64   `json:"bytes"` // of Markdown
	*Found  `json:"found,omitempty"`
	Extra   float64 `json:"extra,omitempty"`
	// Main and Around are the shares of the marked main content and of the menus around it.
	Main   *float64 `json:"main,omitempty"`
	Around *float64 `json:"around,omitempty"`

	written written
	title   string
}

type machine struct {
	Images []image `json:"images,omitempty"`
	// Idle is the share of a processor core that the tool takes without work.
	Idle   float64 `json:"idle_cores"`
	CPU    float64 `json:"cpu_seconds"`
	Memory int64   `json:"peak_memory"`
	Before int64   `json:"memory_before"`
	Killed int64   `json:"killed_for_memory"`
}

type image struct {
	Name string `json:"name"`
	// Size is what a computer downloads, and Disk what it takes there.
	Size int64 `json:"size"`
	Disk int64 `json:"disk"`
}

type report struct {
	Date     string              `json:"date"`
	Name     string              `json:"name"`
	Settings map[string]any      `json:"settings"`
	Machine  map[string]*machine `json:"machine"`
	Minutes  float64             `json:"minutes"`
	Of       int                 `json:"of"` // pages on the list
	Sites    []*site             `json:"sites"`
}

func main() {
	list := flag.String("sites", "bench/score/sites.txt", "file with a kind, a builder and an address per line")
	out := flag.String("out", "bench/results", "folder for the results")
	name := flag.String("name", "rivals", "name of the result files")
	pages := flag.Int("pages", 0, "read only this many pages, always the same random ones. 0 is all")
	workers := flag.Int("workers", 3, "hosts to read at once")
	pause := flag.Duration("pause", 3*time.Second, "pause between two reads of a host")
	keep := flag.String("keep", "", "also write the answers for the part to tune on to this folder. They do not belong in this repository")
	print := flag.String("print", "", "read nothing, and print the tables for this result file")
	flag.Parse()
	if *print != "" {
		raw, err := os.ReadFile(*print)
		var r report
		if err = cmp.Or(err, json.Unmarshal(raw, &r)); err != nil {
			log.Fatal(err)
		}
		os.Stdout.WriteString(r.markdown())
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	sites, err := load(*list, "")
	if err != nil {
		log.Fatal(err)
	}
	r := &report{Date: time.Now().UTC().Format(time.DateOnly), Name: *name, Of: len(sites), Sites: pick(sites, *pages)}
	begun := time.Now()
	if err := r.measure(ctx, *workers, *pause, *keep); err != nil {
		log.Fatal(err)
	}
	r.Minutes = time.Since(begun).Minutes()
	raw, _ := json.MarshalIndent(r, "", " ")
	file := filepath.Join(*out, *name)
	if err := errors.Join(os.MkdirAll(*out, 0o755), os.WriteFile(file+".json", append(raw, '\n'), 0o644), os.WriteFile(file+".md", []byte(r.markdown()), 0o644)); err != nil {
		log.Fatal(err)
	}
}

// pick takes a random part of the pages that is the same every time.
func pick(sites []*site, n int) []*site {
	if n <= 0 || n >= len(sites) {
		return sites
	}
	sites = slices.Clone(sites)
	slices.SortFunc(sites, func(a, b *site) int { return cmp.Compare(mix("rivals "+a.URL), mix("rivals "+b.URL)) })
	return sites[:n]
}

func (r *report) measure(ctx context.Context, workers int, pause time.Duration, keep string) error {
	var setup struct {
		Tokens     map[string]string
		Containers map[string][]string
		Images     map[string][]image
	}
	if err := json.Unmarshal([]byte(os.Getenv("RIVALS")), &setup); err != nil {
		return errors.New("RIVALS is not set: start this with run.sh")
	}
	chromium, err := newChromium(cmp.Or(os.Getenv("SCRAPE_CHROMIUM_PATH"), scrape.FindChromium()), os.Getenv("SCRAPE_CHROMIUM_NO_SANDBOX") == "true")
	if err != nil {
		return err
	}
	all := tools(setup.Tokens)
	r.Settings, r.Machine = map[string]any{}, map[string]*machine{}
	for _, t := range all {
		r.Machine[t.name] = &machine{Images: setup.Images[t.name]}
		if ids := setup.Containers[t.name]; len(ids) > 0 {
			if t.use = watch(ids); t.use == nil {
				return errors.New("cannot see the control groups of " + t.name)
			}
		}
		for _, m := range t.modes {
			r.Settings[t.named(m)] = m.settings()
		}
	}
	for _, t := range all {
		if err := t.warm(ctx); err != nil {
			return err
		}
	}
	// What a tool takes while nobody asks it for anything.
	const rest = 20 * time.Second
	idle := map[string]float64{}
	for _, t := range all {
		if t.use != nil {
			idle[t.name] = t.use.cpu()
			r.Machine[t.name].Before = t.use.memory()
		}
	}
	time.Sleep(rest)
	for _, t := range all {
		if t.use != nil {
			r.Machine[t.name].Idle = (t.use.cpu() - idle[t.name]) / rest.Seconds()
			t.use.begun = t.use.cpu()
		}
	}

	// One page at a time for each host, in the order of bench/score: shops that share a server are far apart.
	hosts := map[string][]*site{}
	var order []string
	for _, s := range r.Sites {
		u, _ := url.Parse(s.URL)
		if hosts[u.Host] == nil {
			order = append(order, u.Host)
		}
		hosts[u.Host] = append(hosts[u.Host], s)
	}
	slices.SortFunc(order, func(a, b string) int { return cmp.Compare(mix(hosts[a][0].URL), mix(hosts[b][0].URL)) })
	queue := make(chan int)
	var working sync.WaitGroup
	for range workers {
		working.Go(func() {
			for i := range queue {
				rules := &rules{}
				for _, s := range hosts[order[i]] {
					start := time.Now()
					s.read(ctx, all, chromium, rules, i, pause, keep)
					log.Printf("%s %.0fs %s", s.URL, time.Since(start).Seconds(), s.Out)
				}
			}
		})
	}
	for i := range order {
		queue <- i
	}
	close(queue)
	working.Wait()
	for _, t := range all {
		if t.use != nil {
			m := r.Machine[t.name]
			m.CPU, m.Memory, m.Killed = t.use.cpu()-t.use.begun, t.use.most, t.use.killed()
		}
	}
	return ctx.Err()
}

func (m mode) settings() any {
	if len(m.header) > 0 {
		return m.header
	}
	return m.body
}

// names are those that robots.txt files know the four tools by. A page that is closed to one of them is read
// by none.
var names = []string{scrape.DefaultUserAgent, "FirecrawlAgent", "Crawl4AI", "JinaReader"}

// rules are the robots.txt of one host.
type rules struct {
	fetched bool
	status  int
	body    []byte
	err     error
}

// closed says why the page may not be read, and how long the host wants us to wait between two reads.
func (r *rules) closed(ctx context.Context, page string) (why string, delay time.Duration) {
	u, _ := url.Parse(page)
	for _, name := range names {
		found, err := robots.New(name, 1).Rules(ctx, r, u, false, func(ctx context.Context, u *url.URL) (int, []byte, error) {
			if !r.fetched {
				ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
				defer cancel()
				resp, err := fetch.Get(ctx, fetch.Request{URL: u, UserAgent: scrape.DefaultUserAgent, MaxBytes: robots.MaxBytes, Route: egress.Route{Guard: &netguard.Guard{}}})
				r.fetched, r.err = true, err
				if err == nil {
					r.status, r.body = resp.Status, resp.Body
				}
			}
			return r.status, r.body, r.err
		})
		if err != nil {
			return "robots.txt could not be read", 0
		}
		if !found.Allowed(u) {
			return "closed by robots.txt", 0
		}
		delay = max(delay, found.CrawlDelay)
	}
	return "", delay
}

// read asks every tool for a page, between two visits of the reference.
func (s *site) read(ctx context.Context, all []*tool, chromium *chromium, rules *rules, turn int, pause time.Duration, keep string) {
	why, delay := rules.closed(ctx, s.URL)
	if pause = max(pause, delay); why == "" && pause > 30*time.Second {
		why = "robots.txt asks for long pauses"
	}
	if s.Out = why; why != "" {
		return
	}
	rest := func() {
		select {
		case <-time.After(pause):
		case <-ctx.Done():
		}
	}
	rest()
	a, err := chromium.read(ctx, s.URL)
	if err != nil {
		s.Out, s.Reference = "the reference failed", &reference{Error: err.Error()}
	} else {
		s.Reference = &reference{Status: a.Status}
	}
	switch s.Reference.Status {
	case 401, 429:
		s.Out = "refused the reference"
		return
	case 403, 503:
		s.Out = "refused the reference"
	}
	// Such a page cannot be scored, but it is worth knowing who gets in. Each tool asks once.
	refused := s.Out != ""
	// Each site starts with another tool and mode, so that none always finds the site's cache cold.
	type step struct {
		tool *tool
		mode mode
	}
	var steps []step
	for i := range all[0].modes {
		for j := range all {
			t := all[(turn+j)%len(all)]
			if k := (turn/len(all) + i) % len(t.modes); !refused || k == 0 {
				steps = append(steps, step{t, t.modes[k]})
			}
		}
	}
	var pages []string
	for _, step := range steps {
		rest()
		if ctx.Err() != nil {
			return
		}
		answer, took := step.tool.ask(ctx, step.mode, s.URL)
		w := plainMarkdown(answer.markdown, s.URL)
		if !step.mode.main {
			// Some tools list the links apart. For the main content only those in the Markdown count.
			w.links = append(w.links, answer.links...)
		}
		s.Reads[step.tool.named(step.mode)] = &read{Outcome: answer.outcome, Status: answer.status, Engine: answer.engine, MS: took.took.Milliseconds(),
			CPU: took.cpu, Memory: took.memory, Bytes: int64(len(answer.markdown)), written: w, title: answer.title}
		if answer.html != "" {
			pages = append(pages, answer.html)
		}
		if answer.outcome == notAsked && s.Out == "" {
			s.Out = "a service was at its limit"
		}
		if keep != "" && !s.Aside {
			s.keep(keep, step.tool.named(step.mode), answer.markdown, w)
		}
	}
	if refused {
		return
	}
	rest()
	b, err := chromium.read(ctx, s.URL)
	if err != nil {
		s.Out, s.Reference.Error = "the reference failed", err.Error()
		return
	}
	s.score(a, b, pages)
	if keep != "" && !s.Aside {
		s.keep(keep, "seen", strings.Join(a.Links, "\n"), written{text: strings.Join(a.Blocks, "\n")})
	}
}

// score compares what came back with what the reference saw on both visits. Pages are the HTML of the page as a
// browser had it, the best last.
func (s *site) score(a, b *seen, pages []string) {
	w := want(a, b)
	visits, _ := blocksOf(a.Blocks)
	*s.Reference = reference{
		Status: a.Status, Blocks: len(w.blocks), Links: len(w.links), Prices: len(w.prices), Same: share(len(w.blocks), len(visits)),
		Early: w.in(strings.Join(a.Early, "\n"), nil).Text, Framed: a.Framed, Shadowed: a.Shadowed, Closed: a.Closed, Notices: a.Notices,
	}
	var marks *landmarks
	for _, page := range pages {
		if l := markedIn(page, w); l != nil && (marks == nil || len(l.main) > len(marks.main)) {
			marks = l
		}
	}
	if marks != nil {
		s.Main, s.Around = len(marks.main), len(marks.around)
	}
	for _, r := range s.Reads {
		if r.Outcome != "ok" {
			continue
		}
		// A title that a tool gives apart helps it where the page shows it, and costs it nothing where not.
		text := r.title + "\n" + r.written.text
		f := w.in(text, r.written.links)
		r.Found, r.Extra = &f, extra(r.written.lines, a, b)
		if marks != nil {
			main, around := marks.shares(text, w)
			r.Main, r.Around = &main, &around
		}
	}
}

// keep writes an answer to look at by hand.
func (s *site) keep(folder, name, markdown string, w written) {
	folder = filepath.Join(folder, strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return '_'
	}, strings.ToLower(strings.TrimPrefix(s.URL, "https://"))), "_"))
	if err := errors.Join(os.MkdirAll(folder, 0o755), os.WriteFile(filepath.Join(folder, name+".md"), []byte(markdown), 0o644),
		os.WriteFile(filepath.Join(folder, name+".txt"), []byte(w.text), 0o644), os.WriteFile(filepath.Join(folder, name+".links"), []byte(strings.Join(w.links, "\n")), 0o644)); err != nil {
		log.Print(err)
	}
}
