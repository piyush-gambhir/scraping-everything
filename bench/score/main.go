// Command score reads a list of public sites and measures how much of what a visitor sees comes back.
// Every engine is the real program, started with "scrape serve". What a visitor sees is what a patient
// Chromium shows on two visits. It writes addresses and numbers, never the content of a page.
//
// Run it in the container: see bench/README.md.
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
	"hash/fnv"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// engines are what is measured, the plain read first. A name that ends in older stands for the older program.
var engines = []string{"http", "blood", "chromium", "auto"}

const older = " before"

// fillGaps is an option that the older program may not know.
var fillGaps bool

type site struct {
	Kind    string `json:"kind"`
	Builder string `json:"builder"`
	URL     string `json:"url"`
	// Aside is true for the third of the sites that nobody may tune on.
	Aside     bool             `json:"aside"`
	Reference *reference       `json:"reference,omitempty"`
	Reads     map[string]*read `json:"reads"`
}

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

type read struct {
	Outcome  string `json:"outcome"`
	Status   int    `json:"status,omitempty"`
	Engine   string `json:"engine,omitempty"`
	Attempts string `json:"attempts"`
	MS       int64  `json:"ms"`
	Bytes    int64  `json:"bytes"`
	*Found   `json:"found,omitempty"`
	Extra    float64 `json:"extra,omitempty"`
	// Warned are the warnings that say that something may be missing.
	Warned []string `json:"warned,omitempty"`

	text  string
	links []string
	raw   string
}

// Found is found with a name that JSON can use.
type Found = found

type report struct {
	Date string `json:"date"`
	Name string `json:"name"`
	// CPU is seconds of processor time for a page, with every process that the program started.
	CPU   map[string]float64 `json:"cpu_seconds_per_page"`
	Sites []*site            `json:"sites"`
}

func main() {
	list := flag.String("sites", "bench/score/sites.txt", "file with a kind, a builder and an address per line")
	out := flag.String("out", "bench/results", "folder for the results")
	name := flag.String("name", "score", "name of the result files")
	program := flag.String("scrape", "", "the scrape program to measure")
	before := flag.String("before", "", "an older scrape program, to compare on the same visit")
	workers := flag.Int("workers", 4, "hosts to read at once")
	only := flag.String("only", "", "read only addresses that contain one of these, to try things out")
	fill := flag.Bool("fill-gaps", false, "send fill_gaps to the newer program")
	keep := flag.String("keep", "", "also write the pages of the part to tune on to this folder. They do not belong in this repository")
	print := flag.String("print", "", "read nothing, and print the tables for this result file")
	flag.Parse()
	fillGaps = *fill
	if *print != "" {
		raw, err := os.ReadFile(*print)
		var r report
		if err = cmp.Or(err, json.Unmarshal(raw, &r)); err != nil {
			log.Fatal(err)
		}
		for name := range r.CPU {
			if strings.HasSuffix(name, older) {
				engines = append(engines, name)
			}
		}
		slices.Sort(engines[4:])
		fmt.Print(r.markdown())
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	sites, err := load(*list, *only)
	if err != nil {
		log.Fatal(err)
	}
	programs := map[string]string{"": *program}
	if *before != "" {
		programs[older] = *before
		engines = append(engines, "chromium"+older, "auto"+older)
	}
	r, err := measure(ctx, sites, programs, *workers, *keep)
	if err != nil {
		log.Fatal(err)
	}
	r.Name = *name
	raw, _ := json.MarshalIndent(r, "", " ")
	file := filepath.Join(*out, *name)
	if err := errors.Join(os.MkdirAll(*out, 0o755), os.WriteFile(file+".json", append(raw, '\n'), 0o644), os.WriteFile(file+".md", []byte(r.markdown()), 0o644)); err != nil {
		log.Fatal(err)
	}
}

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

func measure(ctx context.Context, sites []*site, programs map[string]string, workers int, keep string) (*report, error) {
	noSandbox := os.Getenv("SCRAPE_CHROMIUM_NO_SANDBOX") == "true"
	chromium, err := newChromium(cmp.Or(os.Getenv("SCRAPE_CHROMIUM_PATH"), scrape.FindChromium()), noSandbox)
	if err != nil {
		return nil, err
	}
	servers := map[string]*server{}
	for i, engine := range engines {
		_, old, _ := strings.Cut(engine, " ")
		if old != "" {
			old = older
		}
		if servers[engine], err = serve(programs[old], 18080+i, workers); err != nil {
			return nil, err
		}
		defer servers[engine].stop()
	}
	cpu := watchCPU(ctx, servers)

	// One page at a time for each host.
	var hosts [][]*site
	places := map[string]int{}
	for _, s := range sites {
		u, _ := url.Parse(s.URL)
		i, ok := places[u.Host]
		if !ok {
			i = len(hosts)
			places[u.Host], hosts = i, append(hosts, nil)
		}
		hosts[i] = append(hosts[i], s)
	}
	// Many shops share one server, which counts what it is asked for all of them. In this order they are
	// far apart.
	slices.SortFunc(hosts, func(a, b []*site) int { return cmp.Compare(mix(a[0].URL), mix(b[0].URL)) })
	queue := make(chan int)
	var all sync.WaitGroup
	for range workers {
		all.Go(func() {
			for i := range queue {
				for _, s := range hosts[i] {
					start := time.Now()
					s.read(ctx, servers, chromium, i, keep)
					log.Printf("%s %.0fs %s", s.URL, time.Since(start).Seconds(), s.Reads["auto"].Attempts)
				}
			}
		})
	}
	for i := range hosts {
		queue <- i
	}
	close(queue)
	all.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r := &report{Date: time.Now().UTC().Format(time.DateOnly), Sites: sites, CPU: cpu()}
	for engine := range r.CPU {
		r.CPU[engine] /= float64(len(sites))
	}
	return r, nil
}

// read reads a page with every engine and twice with the reference. The reference stays away from sites
// that said no.
func (s *site) read(ctx context.Context, servers map[string]*server, chromium *chromium, turn int, keep string) {
	first := servers["http"].read(ctx, s.URL, "http", false)
	s.Reads["http"] = first
	refused := slices.Contains([]string{"robots_disallowed", "dns_failed", "robots_unavailable"}, first.Outcome) ||
		slices.Contains([]int{401, 403, 429, 503}, first.Status)
	var a, b *seen
	var err error
	if !refused {
		a, err = chromium.read(ctx, s.URL)
	}
	// Each site starts with another engine, so that none always finds the site's cache cold.
	rest := engines[1:]
	for i := range rest {
		engine := rest[(turn+i)%len(rest)]
		if refused && !strings.HasPrefix(engine, "auto") {
			s.Reads[engine] = &read{Outcome: "not_asked"}
			continue
		}
		s.Reads[engine] = servers[engine].read(ctx, s.URL, strings.TrimSuffix(engine, older), fillGaps && engine == "auto")
	}
	if refused {
		return
	}
	s.Reference = &reference{}
	if err == nil {
		b, err = chromium.read(ctx, s.URL)
	}
	if err != nil {
		s.Reference.Error = err.Error()
		return
	}
	w := want(a, b)
	visits, _ := blocksOf(a.Blocks)
	*s.Reference = reference{
		Status: a.Status, Blocks: len(w.blocks), Links: len(w.links), Prices: len(w.prices), Same: share(len(w.blocks), len(visits)),
		Early: w.in(strings.Join(a.Early, "\n"), nil).Text, Framed: a.Framed, Shadowed: a.Shadowed, Closed: a.Closed, Notices: a.Notices,
	}
	for _, r := range s.Reads {
		if r.Outcome == "ok" || r.text != "" {
			f := w.in(r.text, r.links)
			r.Found, r.Extra = &f, extra(r.text, a, b)
		}
	}
	if keep != "" && !s.Aside {
		s.keep(keep, w, a)
	}
}

// keep writes what is needed to study a page.
func (s *site) keep(folder string, w *wanted, a *seen) {
	folder = filepath.Join(folder, strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return '_'
	}, strings.ToLower(strings.TrimPrefix(s.URL, "https://"))), "_"))
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644); err != nil {
			log.Print(err)
		}
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		log.Print(err)
		return
	}
	var wanted []string
	blocks := map[string]bool{}
	for _, b := range w.blocks {
		blocks[b] = true
	}
	for _, b := range a.Blocks {
		if blocks[plain(b)] {
			wanted = append(wanted, b)
		}
	}
	write("url", s.URL)
	write("seen.txt", strings.Join(wanted, "\n"))
	write("links.txt", strings.Join(a.Links, "\n"))
	for engine, r := range s.Reads {
		write(engine+".txt", r.text)
		write(engine+".html", r.raw)
		if r.Found != nil {
			t := textOf(r.text)
			var missing []string
			for _, b := range wanted {
				if !t.has(plain(b), wordsOf(b)) {
					missing = append(missing, b)
				}
			}
			write(engine+".missing.txt", strings.Join(missing, "\n"))
		}
	}
}

// server is a running "scrape serve".
type server struct {
	address string
	cmd     *exec.Cmd
	way     *http.Transport
}

// loopback leads to the servers on this machine and nowhere else.
func loopback(port int) *http.Transport {
	return egress.Route{Guard: &netguard.Guard{AllowPrivate: true, Ports: []uint16{uint16(port)}}}.Transport()
}

func serve(program string, port, browsers int) (*server, error) {
	s := &server{address: fmt.Sprintf("127.0.0.1:%d", port), way: loopback(port)}
	s.cmd = exec.Command(program, "serve", "--listen", s.address, "--browsers", strconv.Itoa(browsers))
	s.cmd.Stderr = os.Stderr
	if err := s.cmd.Start(); err != nil {
		return nil, err
	}
	for range 100 {
		ready, _ := http.NewRequest(http.MethodGet, "http://"+s.address+"/readyz", nil)
		if resp, err := s.way.RoundTrip(ready); err == nil {
			resp.Body.Close()
			return s, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.stop()
	return nil, errors.New("the server did not start")
}

func (s *server) stop() {
	s.cmd.Process.Signal(os.Interrupt)
	s.cmd.Wait()
}

func (s *server) read(ctx context.Context, address, engine string, fill bool) *read {
	req := scrape.NewRequest(address)
	req.Engine, req.MainContent = scrape.Engine(engine), false
	req.FillGaps = fill
	req.Formats = []scrape.Format{scrape.Text, scrape.Links, scrape.RawHTML}
	raw, _ := json.Marshal(req)
	// The zero value of an option means its default, and false is a zero value.
	raw = bytes.Replace(raw, []byte("{"), []byte(`{"main_content":false,`), 1)
	post, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+s.address+"/v1/scrape", bytes.NewReader(raw))
	post.Header.Set("Content-Type", "application/json")
	resp, err := s.way.RoundTrip(post)
	if err != nil {
		return &read{Outcome: "server_failed"}
	}
	defer resp.Body.Close()
	var result scrape.Result
	if err := json.NewDecoder(bufio.NewReader(resp.Body)).Decode(&result); err != nil || resp.StatusCode != http.StatusOK {
		return &read{Outcome: fmt.Sprintf("server_%d", resp.StatusCode)}
	}
	r := &read{Outcome: "ok", Status: result.Status, Engine: string(result.Engine), MS: result.Usage.DurationMS, Bytes: result.Usage.Bytes}
	var tries []string
	for _, a := range result.Attempts {
		tries = append(tries, string(a.Engine)+":"+a.Outcome)
	}
	r.Attempts = strings.Join(tries, " ")
	if result.Error != nil {
		r.Outcome = string(result.Error.Code)
	}
	for _, w := range result.Warnings {
		if slices.Contains([]string{"page_unfinished", "frames_left_out", "may_need_browser"}, w.Code) {
			r.Warned = append(r.Warned, w.Code)
		}
	}
	if result.Truncated {
		r.Warned = append(r.Warned, "truncated")
	}
	if result.Text != nil {
		r.text = *result.Text
	}
	if result.RawHTML != nil {
		r.raw = *result.RawHTML
	}
	for _, l := range result.Links {
		r.links = append(r.links, l.URL)
	}
	return r
}

// watchCPU follows the processor time of each server and all that it started. What a process used in its
// last tenth of a second is missed.
func watchCPU(ctx context.Context, servers map[string]*server) func() map[string]float64 {
	type process struct{ parent, ticks int }
	seen := map[int]process{} // the last look at every process
	owner := map[int]string{}
	for engine, s := range servers {
		owner[s.cmd.Process.Pid] = engine
	}
	var mu sync.Mutex
	look := func() {
		mu.Lock()
		defer mu.Unlock()
		files, _ := filepath.Glob("/proc/[0-9]*/stat")
		for _, file := range files {
			raw, _ := os.ReadFile(file)
			pid, _ := strconv.Atoi(strings.Split(file, "/")[2])
			// The name is in brackets and may hold spaces.
			if f := strings.Fields(string(raw[bytes.LastIndexByte(raw, ')')+1:])); len(f) > 12 {
				parent, _ := strconv.Atoi(f[1])
				user, _ := strconv.Atoi(f[11])
				system, _ := strconv.Atoi(f[12])
				seen[pid] = process{parent, user + system}
			}
		}
		for pid, p := range seen {
			for up := p.parent; owner[pid] == "" && up > 1; up = seen[up].parent {
				owner[pid] = owner[up]
			}
		}
	}
	go func() {
		for ctx.Err() == nil {
			look()
			time.Sleep(100 * time.Millisecond)
		}
	}()
	return func() map[string]float64 {
		look()
		mu.Lock()
		defer mu.Unlock()
		total := map[string]float64{}
		for pid, p := range seen {
			if owner[pid] != "" {
				total[owner[pid]] += float64(p.ticks) / 100
			}
		}
		return total
	}
}
