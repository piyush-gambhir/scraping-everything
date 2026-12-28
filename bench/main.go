// Command bench reads a list of public sites with every engine and compares what came back. It
// writes sizes and times, never the content of a page.
//
// Blood Browser is unaudited, so run it in the container: see bench/README.md.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// engines are tried on each site in this order. "auto" is the ladder that users get.
var engines = []scrape.Engine{scrape.HTTP, scrape.Blood, scrape.Chromium, scrape.AutoEngine}

type site struct {
	Kind  string           `json:"kind"`
	URL   string           `json:"url"`
	Reads map[string]*read `json:"reads"`
}

type read struct {
	Outcome    string `json:"outcome"`
	Status     int    `json:"status,omitempty"`
	Engine     string `json:"engine,omitempty"`
	Attempts   string `json:"attempts"`
	Characters int    `json:"characters"`
	Links      int    `json:"links"`
	DurationMS int64  `json:"duration_ms"`
	Bytes      int64  `json:"bytes"`
}

type report struct {
	Date         string           `json:"date"`
	PeakMemoryMB map[string]int64 `json:"peak_memory_mb"`
	Sites        []*site          `json:"sites"`
}

func main() {
	list := flag.String("sites", "bench/sites.txt", "file with a kind and an address per line")
	out := flag.String("out", "bench/results", "folder for the results")
	workers := flag.Int("workers", 3, "sites to read at once")
	keep := flag.String("keep", "", "also write the pages to this folder, to study them. They do not belong in this repository")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	sites, err := load(*list)
	if err != nil {
		log.Fatal(err)
	}
	scrapers := map[scrape.Engine]*scrape.Scraper{}
	for _, engine := range engines {
		s, err := scrape.New(scrape.Config{
			ChromiumPath:      cmp.Or(os.Getenv("SCRAPE_CHROMIUM_PATH"), scrape.FindChromium()),
			ChromiumNoSandbox: os.Getenv("SCRAPE_CHROMIUM_NO_SANDBOX") == "true",
			BloodPath:         os.Getenv("SCRAPE_BLOOD_PATH"),
			Browsers:          *workers, // nobody waits for a browser, so times are comparable
		})
		if err != nil {
			log.Fatal(err)
		}
		defer s.Close()
		scrapers[engine] = s
	}

	memory := watchMemory(ctx)
	queue := make(chan int)
	var all sync.WaitGroup
	for range *workers {
		all.Go(func() {
			for i := range queue {
				s := sites[i]
				// Each site starts with another engine, so that none always finds the site's cache cold.
				for j := range engines {
					engine := engines[(i+j)%len(engines)]
					s.Reads[string(engine)] = measure(ctx, scrapers[engine], s.URL, engine, *keep)
				}
				log.Print(s.URL)
			}
		})
	}
	for i := range sites {
		queue <- i
	}
	close(queue)
	all.Wait()
	if ctx.Err() != nil {
		log.Fatal("stopped")
	}

	r := report{Date: time.Now().UTC().Format(time.DateOnly), PeakMemoryMB: memory(), Sites: sites}
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	name := filepath.Join(*out, r.Date)
	if err := os.WriteFile(name+".json", append(raw, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(name+".md", []byte(r.markdown()), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Print(r.markdown())
}

func load(name string) ([]*site, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var sites []*site
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		if fields := strings.Fields(lines.Text()); len(fields) == 2 && fields[0] != "#" {
			sites = append(sites, &site{Kind: fields[0], URL: fields[1], Reads: map[string]*read{}})
		}
	}
	return sites, lines.Err()
}

func measure(ctx context.Context, s *scrape.Scraper, url string, engine scrape.Engine, keep string) *read {
	req := scrape.NewRequest(url)
	req.Engine, req.MainContent = engine, false
	req.Formats = []scrape.Format{scrape.Text, scrape.Links}
	if keep != "" {
		req.Formats = append(req.Formats, scrape.RawHTML)
	}
	result, err := s.Scrape(ctx, req)
	if err != nil {
		log.Fatal(err)
	}
	r := &read{Outcome: "ok", Status: result.Status, Engine: string(result.Engine), DurationMS: result.Usage.DurationMS, Bytes: result.Usage.Bytes}
	var tries []string
	for _, a := range result.Attempts {
		tries = append(tries, string(a.Engine)+":"+a.Outcome)
	}
	r.Attempts = strings.Join(tries, " ")
	if result.Error != nil {
		r.Outcome = string(result.Error.Code)
		return r
	}
	r.Characters, r.Links = utf8.RuneCountInString(*result.Text), len(result.Links)
	if keep != "" {
		folder := filepath.Join(keep, string(engine))
		file := filepath.Join(folder, fileName(url))
		if err := errors.Join(os.MkdirAll(folder, 0o755), os.WriteFile(file, []byte(*result.RawHTML), 0o644), os.WriteFile(file+".txt", []byte(*result.Text), 0o644)); err != nil {
			log.Fatal(err)
		}
	}
	return r
}

// watchMemory follows the memory of the browsers and returns a function that gives the most that one
// browser of each kind used, with all its processes. Shared memory counts once per process.
func watchMemory(ctx context.Context) func() map[string]int64 {
	engines := map[string]string{"blood-browser": "blood", "chromium-headless-shell": "chromium"}
	peak := map[string]int64{}
	var mu sync.Mutex
	go func() {
		for ctx.Err() == nil {
			now := map[string]int64{} // by process group, which is one browser
			files, _ := filepath.Glob("/proc/[0-9]*/stat")
			for _, file := range files {
				raw, _ := os.ReadFile(file)
				// The name is in brackets and may hold spaces. The group is the third field after it,
				// the resident pages are the 22nd.
				if fields := strings.Fields(string(raw[bytes.LastIndexByte(raw, ')')+1:])); len(fields) > 21 {
					pages, _ := strconv.ParseInt(fields[21], 10, 64)
					now[fields[2]] += pages * int64(os.Getpagesize())
				}
			}
			mu.Lock()
			for group, size := range now {
				command, _ := os.ReadFile("/proc/" + group + "/cmdline")
				path, _, _ := strings.Cut(string(command), "\x00")
				if engine := engines[filepath.Base(path)]; engine != "" {
					peak[engine] = max(peak[engine], size>>20)
				}
			}
			mu.Unlock()
			time.Sleep(250 * time.Millisecond)
		}
	}()
	return func() map[string]int64 {
		mu.Lock()
		defer mu.Unlock()
		return peak
	}
}

func (r report) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Engines compared, %s\n\n%d public sites, each read once with every engine. robots.txt was respected.\n", r.Date, len(r.Sites))
	b.WriteString("A cell shows characters of text, links and seconds, or why the read failed.\n\n")
	b.WriteString("| Site | http | blood | chromium | auto | auto used |\n|---|---|---|---|---|---|\n")
	picked := map[string]int{}
	better, worse := 0, 0
	var missed []string
	for _, s := range r.Sites {
		fmt.Fprintf(&b, "| %s: %s |", s.Kind, name(s.URL))
		for _, engine := range engines {
			fmt.Fprintf(&b, " %s |", s.Reads[string(engine)])
		}
		auto, plain := s.Reads["auto"], s.Reads["http"]
		used := "nothing"
		if auto.Outcome == "ok" {
			used = auto.Engine
		}
		picked[used]++
		fmt.Fprintf(&b, " %s |\n", used)
		if auto.Characters*10 > plain.Characters*11 {
			better++
		}
		if plain.Characters*10 > auto.Characters*11 {
			worse++
		}
		if browser := s.Reads["chromium"]; browser.Characters*4 > auto.Characters*5 {
			missed = append(missed, fmt.Sprintf("%s (%d, not %d)", name(s.URL), browser.Characters, auto.Characters))
		}
	}

	b.WriteString("\n| Engine | Read | Failed | Median seconds | Median MB downloaded | Peak memory, MB |\n|---|---|---|---|---|---|\n")
	for _, engine := range engines {
		var seconds, size []float64
		read := 0
		for _, s := range r.Sites {
			one := s.Reads[string(engine)]
			if one.Outcome != "ok" {
				continue
			}
			read++
			seconds = append(seconds, float64(one.DurationMS)/1000)
			size = append(size, float64(one.Bytes)/1e6)
		}
		memory := "-"
		if mb := r.PeakMemoryMB[string(engine)]; mb > 0 {
			memory = strconv.FormatInt(mb, 10)
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %.1f | %.2f | %s |\n", engine, read, len(r.Sites)-read, median(seconds), median(size), memory)
	}

	fmt.Fprintf(&b, "\n`auto` kept the result of")
	separator := " "
	for _, engine := range []string{"http", "blood", "chromium", "nothing"} {
		fmt.Fprintf(&b, "%s%s %d times", separator, engine, picked[engine])
		separator = ", "
	}
	fmt.Fprintf(&b, ".\nIt found at least 10%% more text than plain HTTP on %d sites, and at least 10%% less on %d.\n", better, worse)
	fmt.Fprintf(&b, "Chromium had at least 25%% more text than `auto` on %d sites: %s.\n", len(missed), cmp.Or(strings.Join(missed, ", "), "none"))
	b.WriteString("\nMore text is not always better: browsers also show cookie notices and other late additions.\n")
	b.WriteString("Peak memory is for one browser with all its processes, and counts shared memory once per process.\n")
	return b.String()
}

func name(url string) string { return strings.TrimSuffix(strings.TrimPrefix(url, "https://"), "/") }

// fileName is where -keep writes a page.
func fileName(url string) string { return strings.ReplaceAll(name(url), "/", "_") + ".html" }

func (r *read) String() string {
	if r.Outcome != "ok" {
		return r.Outcome
	}
	return fmt.Sprintf("%d / %d / %.1f", r.Characters, r.Links, float64(r.DurationMS)/1000)
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[len(v)/2]
}
