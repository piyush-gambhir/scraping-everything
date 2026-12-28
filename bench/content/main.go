// Command content compares the main content that we find on a page with the one that a person marked,
// by type of page. The pages are WCXB, the Web Content eXtraction Benchmark by Murrough Foley, under
// CC-BY-4.0: https://github.com/Murrough-Foley/web-content-extraction-benchmark
//
// They are downloaded to a cache folder and never belong in this repository.
package main

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fetch"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

const (
	commit = "c039d5ee9f5a3a984a0e167e63aacd04e76e78a9"
	// checksum is for the archive without its compression, which GitHub may change.
	checksum = "1e57c9fb8182d25163441c610eb2bb2378674c96be6e6f5afe229c05780183f2"
	source   = "https://codeload.github.com/Murrough-Foley/web-content-extraction-benchmark/tar.gz/" + commit
	maxSize  = 200 << 20
)

// business are the types of page that companies are read for.
var business = []string{"service", "product", "collection", "listing"}

var types = append(slices.Clone(business), "article", "documentation", "forum")

// sample is one page of the dataset.
type sample struct {
	ID    string `json:"-"`
	URL   string `json:"url"`
	Truth struct {
		Main    string   `json:"main_content"`
		With    []string `json:"with"`
		Without []string `json:"without"`
	} `json:"ground_truth"`
	Internal struct {
		PageType struct {
			Primary string `json:"primary"`
		} `json:"page_type"`
	} `json:"_internal"`

	html      string
	keptAside bool
	text      string
	score
}

type score struct {
	f1             float64
	with, wanted   int // snippets that must be there
	wrong, without int // snippets that must not
}

func main() {
	cache, _ := os.UserCacheDir()
	archive := flag.String("archive", filepath.Join(cache, "scraping-everything", "wcxb-"+commit+".tar.gz"), "where the dataset is kept")
	worst := flag.Int("worst", 0, "also list this many of the worst pages of each type, from the part to tune on")
	kept := flag.String("pages", "", "instead look for the snippets of snippets.txt in the pages that bench -keep wrote to this folder")
	workers := flag.Int("workers", min(6, runtime.NumCPU()), "pages to work on at once")
	flag.Parse()

	if *kept != "" {
		if err := checkKept(*kept); err != nil {
			log.Fatal(err)
		}
		return
	}
	if _, err := os.Stat(*archive); errors.Is(err, os.ErrNotExist) {
		if err := download(*archive); err != nil {
			log.Fatal(err)
		}
	}
	samples, err := load(*archive)
	if err != nil {
		log.Fatal(err)
	}
	var all sync.WaitGroup
	slots := make(chan struct{}, *workers)
	for _, s := range samples {
		slots <- struct{}{}
		all.Go(func() {
			defer func() { <-slots }()
			s.measure()
		})
	}
	all.Wait()
	fmt.Print(table("To tune on", samples, false), "\n", table("Kept aside", samples, true))
	if *worst > 0 {
		list(samples, *worst)
	}
}

func download(to string) error {
	u, err := url.Parse(source)
	if err != nil {
		return err
	}
	resp, err := fetch.Get(context.Background(), fetch.Request{
		URL: u, UserAgent: "scraping-everything-bench", MaxBytes: maxSize, Route: egress.Route{Guard: &netguard.Guard{Ports: []uint16{443}}},
	})
	if err != nil {
		return err
	}
	if resp.Status != http.StatusOK || resp.Truncated {
		return fmt.Errorf("the dataset came with status %d and %d bytes", resp.Status, resp.Bytes)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, resp.Body, 0o644)
}

// load reads the pages from the archive. It writes none of them to the disk.
func load(name string) ([]*sample, error) {
	packed, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer packed.Close()
	unpacked, err := gzip.NewReader(packed)
	if err != nil {
		return nil, err
	}
	sum := sha256.New()
	whole := io.TeeReader(unpacked, sum)
	files := tar.NewReader(whole)
	pages, truths := map[string]string{}, map[string][]byte{}
	for {
		h, err := files.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		_, id, _ := strings.Cut(h.Name, "/") // without the name of the repository
		switch {
		case strings.HasSuffix(id, ".html.gz"):
			z, err := gzip.NewReader(files)
			if err != nil {
				return nil, err
			}
			raw, err := io.ReadAll(z)
			if err != nil {
				return nil, err
			}
			pages[strings.TrimSuffix(strings.Replace(id, "/html/", "/", 1), ".html.gz")] = string(raw)
		case strings.Contains(id, "/ground-truth/") && path.Ext(id) == ".json":
			if truths[strings.TrimSuffix(strings.Replace(id, "/ground-truth/", "/", 1), ".json")], err = io.ReadAll(files); err != nil {
				return nil, err
			}
		}
	}
	if _, err := io.Copy(io.Discard, whole); err != nil {
		return nil, err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != checksum {
		return nil, fmt.Errorf("%s has checksum %s, not %s", name, got, checksum)
	}
	return choose(pages, truths)
}

// choose drops pages that come twice, and keeps a third of the sites aside. The dataset has a test part
// of its own, but once the pages that repeat are gone, it holds two products and nine collections.
func choose(pages map[string]string, truths map[string][]byte) ([]*sample, error) {
	var samples []*sample
	seen := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(truths)) {
		s := &sample{ID: id, html: pages[id]}
		if err := json.NewDecoder(bytes.NewReader(truths[id])).Decode(s); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		at, err := url.Parse(s.URL)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		host := strings.TrimPrefix(strings.ToLower(at.Hostname()), "www.")
		address := host + strings.TrimSuffix(at.Path, "/") + "?" + at.RawQuery
		// Some entries have no address, no type or no text to compare with.
		if s.html == "" || s.Truth.Main == "" || !slices.Contains(types, s.kind()) || seen[address] || seen[s.html] {
			continue
		}
		seen[address], seen[s.html] = host != "", true
		h := fnv.New32a()
		h.Write([]byte(cmp.Or(host, id)))
		s.keptAside = h.Sum32()%3 == 0
		samples = append(samples, s)
	}
	return samples, nil
}

func (s *sample) kind() string {
	if s.Internal.PageType.Primary == "category" {
		return "collection"
	}
	return s.Internal.PageType.Primary
}

func (s *sample) measure() {
	at, _ := url.Parse(cmp.Or(s.URL, "https://unknown.example/"))
	p, err := page.Parse(s.html, at)
	if err != nil {
		log.Printf("%s: %v", s.ID, err)
		return
	}
	s.text = p.Content(true).Text()
	s.f1 = wordF1(s.text, s.Truth.Main)
	s.with, s.wanted = found(s.text, s.Truth.With), len(s.Truth.With)
	s.wrong, s.without = found(s.text, s.Truth.Without), len(s.Truth.Without)
}

func found(text string, snippets []string) int {
	n := 0
	text = plain(text)
	for _, snippet := range snippets {
		if strings.Contains(text, plain(snippet)) {
			n++
		}
	}
	return n
}

// plain makes white space the same, because a snippet can go over the end of a line.
func plain(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

var word = regexp.MustCompile(`[\p{L}\p{N}_]+`)

// wordF1 is the measure of the dataset's own evaluate.py: the words that two texts share, in any order.
func wordF1(got, want string) float64 {
	left := map[string]int{}
	wanted := word.FindAllString(strings.ToLower(want), -1)
	for _, w := range wanted {
		left[w]++
	}
	words := word.FindAllString(strings.ToLower(got), -1)
	shared := 0
	for _, w := range words {
		if left[w] > 0 {
			left[w]--
			shared++
		}
	}
	if shared == 0 {
		return 0
	}
	return 2 * float64(shared) / float64(len(words)+len(wanted))
}

func table(title string, samples []*sample, keptAside bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n\n| Type of page | Pages | Word F1 | Must be there | Must not be there |\n|---|---|---|---|---|\n", title)
	row := func(name string, kinds []string) {
		n := 0
		var sum score
		for _, s := range samples {
			if s.keptAside != keptAside || !slices.Contains(kinds, s.kind()) {
				continue
			}
			n++
			sum.f1 += s.f1
			sum.with, sum.wanted = sum.with+s.with, sum.wanted+s.wanted
			sum.wrong, sum.without = sum.wrong+s.wrong, sum.without+s.without
		}
		fmt.Fprintf(&b, "| %s | %d | %.3f | %.1f%% | %.1f%% |\n", name, n, sum.f1/float64(n),
			100*float64(sum.with)/float64(sum.wanted), 100*float64(sum.wrong)/float64(sum.without))
	}
	for _, kind := range types {
		row(kind, []string{kind})
	}
	row("business: the first four", business)
	row("all", types)
	return b.String()
}

func list(samples []*sample, most int) {
	slices.SortStableFunc(samples, func(a, b *sample) int { return cmp.Compare(a.f1, b.f1) })
	for _, kind := range types {
		n := 0
		for _, s := range samples {
			if s.kind() == kind && !s.keptAside && n < most {
				n++
				fmt.Printf("%s %s %.3f, %d characters and not %d: %s\n", kind, s.ID, s.f1, len(s.text), len(s.Truth.Main), s.URL)
			}
		}
	}
}

//go:embed snippets.txt
var snippets string

// checkKept counts the snippets in the main content of real pages, for every engine that read them.
func checkKept(folder string) error {
	engines, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	fmt.Print("| Read with | Must be there | Must not be there |\n|---|---|---|\n")
	for _, engine := range engines {
		var sum score
		texts := map[string]string{}
		var misses []string
		for line := range strings.Lines(snippets) {
			sign, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
			site, snippet, _ := strings.Cut(rest, " ")
			if sign != "+" && sign != "-" {
				continue
			}
			text, ok := texts[site]
			if !ok {
				raw, err := os.ReadFile(filepath.Join(folder, engine.Name(), strings.ReplaceAll(site, "/", "_")+".html"))
				if err != nil {
					misses = append(misses, site+" was not read\n")
				}
				p, err := page.Parse(string(raw), &url.URL{Scheme: "https", Host: site})
				if err != nil {
					return err
				}
				text = p.Content(true).Text()
				texts[site] = text
			}
			n := found(text, []string{snippet})
			if sign == "+" {
				sum.with, sum.wanted = sum.with+n, sum.wanted+1
			} else {
				sum.wrong, sum.without = sum.wrong+n, sum.without+1
			}
			if (n == 1) != (sign == "+") {
				misses = append(misses, line)
			}
		}
		fmt.Printf("| %s | %d of %d | %d of %d |\n", engine.Name(), sum.with, sum.wanted, sum.wrong, sum.without)
		log.Printf("%s:\n%s", engine.Name(), strings.Join(misses, ""))
	}
	return nil
}
