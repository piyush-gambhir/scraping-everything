// Command load measures what a read costs on this machine: processor time, memory, waiting time, and
// whether the same page gives the same answer every time. Nothing is read from the internet. The pages are
// generated, or come from the archive of bench/content.
//
// Run it in the container as root, which it needs to see the memory of the browsers: see bench/README.md.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
	"github.com/piyush-gambhir/scraping-everything/scrape"
)

const (
	sitePort   = 8000
	serverPort = 18070
)

func main() {
	program := flag.String("scrape", "", "the scrape program to measure")
	user := flag.Int("user", 10001, "user that the program runs as")
	levels := flag.String("concurrency", "1,2,4", "reads at once, one run for each")
	repeat := flag.Int("repeat", 10, "how often each page is read")
	only := flag.String("engines", "http,blood,chromium,auto", "engines to measure, and \"batch\" and \"crawl\" for many plain pages at once")
	names := flag.String("pages", "", "measure only these pages")
	each := flag.Bool("each", false, "also a line for each page")
	parts := flag.Bool("parts", false, "also the processor time of each kind of process")
	archive := flag.String("archive", "", "read the pages of this archive instead")
	first := flag.Int("first", 0, "read only so many pages of the archive")
	keep := flag.String("keep", "", "write what came back for each page to this folder, to compare two programs")
	flag.Parse()

	pages := samples()
	if *archive != "" {
		var err error
		if pages, err = recorded(*archive, *first); err != nil {
			log.Fatal(err)
		}
	}
	if *names != "" {
		pages = slices.DeleteFunc(pages, func(p *sample) bool { return !slices.Contains(strings.Split(*names, ","), p.name) })
	}
	l, err := net.Listen("tcp", "0.0.0.0:"+strconv.Itoa(sitePort))
	if err != nil {
		log.Fatal(err)
	}
	go http.Serve(l, site(pages))

	fmt.Println("| Engine | At once | Reads | Failed or incomplete | Differ | Median s | 90% s | CPU s a page | Pages a CPU second | Pages a second | Peak MB | Pages a second and GB |\n|---|---|---|---|---|---|---|---|---|---|---|---|")
	for _, engine := range strings.Split(*only, ",") {
		for _, level := range strings.Split(*levels, ",") {
			at, err := strconv.Atoi(level)
			if err != nil {
				log.Fatal(err)
			}
			run(*program, *user, engine, at, *repeat, pages, *each, *parts, *keep)
		}
	}
}

type outcome struct {
	page    *sample
	seconds float64
	problem string
	text    string
}

func run(program string, user int, engine string, at, repeat int, pages []*sample, each, parts bool, keep string) {
	cmd := exec.Command(program, "serve", "--listen", fmt.Sprintf("127.0.0.1:%d", serverPort), "--allow-private-networks", "--allowed-ports", strconv.Itoa(sitePort),
		"--browsers", strconv.Itoa(at), "--concurrency", strconv.Itoa(2*at))
	if err := as(cmd, user); err != nil {
		log.Fatal(err)
	}
	var printed bytes.Buffer
	cmd.Stderr = &printed
	if err := cmd.Start(); err != nil {
		log.Fatal(err)
	}
	defer func() {
		cmd.Process.Signal(os.Interrupt)
		cmd.Wait()
	}()
	way := egress.Route{Guard: &netguard.Guard{AllowPrivate: true, Ports: []uint16{serverPort}}}.Transport()
	defer way.CloseIdleConnections()
	for range 100 {
		ready, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/readyz", serverPort), nil)
		if resp, err := way.RoundTrip(ready); err == nil {
			resp.Body.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// "batch" and "crawl" are not engines, but ways to read many plain pages with one request.
	together := engine == "batch" || engine == "crawl"
	var work []*sample
	for range repeat {
		for _, p := range pages {
			if p.suits(engine) {
				work = append(work, p)
			}
		}
	}
	if len(work) == 0 {
		return
	}
	// The first reads start the processes, and count for nobody.
	for i := range at {
		if !together {
			read(way, engine, work[i%len(work)])
		}
	}
	m := watch(cmd.Process.Pid)
	start := time.Now()
	results := make([]outcome, 0, len(work))
	if together {
		results = many(way, engine, work)
	} else {
		queue := make(chan *sample)
		var mu sync.Mutex
		var all sync.WaitGroup
		for range at {
			all.Go(func() {
				for p := range queue {
					o := read(way, engine, p)
					mu.Lock()
					results = append(results, o)
					mu.Unlock()
				}
			})
		}
		for _, p := range work {
			queue <- p
		}
		close(queue)
		all.Wait()
	}
	took := time.Since(start).Seconds()
	kinds, peak := m()
	cpu := 0.0
	for _, seconds := range kinds {
		cpu += seconds
	}
	if each {
		for _, p := range pages {
			line(engine, at, slices.DeleteFunc(slices.Clone(results), func(o outcome) bool { return o.page != p }), 0, 0, 0, p.name)
		}
	}
	line(engine, at, results, took, cpu, peak, "")
	if parts {
		for _, kind := range slices.Sorted(maps.Keys(kinds)) {
			fmt.Printf("|   %s | | | | | | | %.4f | | | | |\n", kind, kinds[kind]/float64(len(results)))
		}
	}
	if keep != "" {
		for _, o := range results {
			if err := os.WriteFile(filepath.Join(keep, engine+"-"+o.page.name+".md"), []byte(o.problem+"\n"+o.text), 0o644); err != nil {
				log.Fatal(err)
			}
		}
	}
}

func line(engine string, at int, results []outcome, took, cpu, peak float64, name string) {
	if len(results) == 0 {
		return
	}
	first := map[*sample]string{}
	failed, differ := 0, 0
	problems := map[string]int{}
	var seconds []float64
	for _, o := range results {
		if o.problem != "" {
			failed++
			problems[o.page.name+": "+o.problem]++
			continue
		}
		seconds = append(seconds, o.seconds)
		if before, ok := first[o.page]; !ok {
			first[o.page] = o.text
		} else if before != o.text {
			differ++
		}
	}
	n := float64(len(results))
	if name != "" {
		fmt.Printf("|   %s | %d | %d | %d | %d | %.2f | %.2f | | | | | |\n", name, at, len(results), failed, differ, middle(seconds, 0.5), middle(seconds, 0.9))
		return
	}
	fmt.Printf("| %s | %d | %d | %d | %d | %.3f | %.3f | %.4f | %.1f | %.1f | %.0f | %.1f |\n", engine, at, len(results), failed, differ,
		middle(seconds, 0.5), middle(seconds, 0.9), cpu/n, n/cpu, n/took, peak, n/took/(peak/1024))
	for problem, count := range problems {
		log.Printf("%s: %d times %s", engine, count, problem)
	}
}

func middle(v []float64, share float64) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[min(len(v)-1, int(share*float64(len(v))))]
}

// host gives every read an address of its own on the loopback network, so that nobody waits for a turn.
var host atomic.Uint32

func read(way *http.Transport, engine string, p *sample) outcome {
	req := scrape.NewRequest(address(p))
	req.Options = options(engine)
	start := time.Now()
	resp, err := post(way, "scrape", req)
	if err != nil {
		return outcome{page: p, problem: "no answer"}
	}
	defer resp.Body.Close()
	var result scrape.Result
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return outcome{page: p, problem: "a broken answer"}
	}
	return judge(p, &result, time.Since(start).Seconds())
}

func address(p *sample) string {
	n := host.Add(1)
	return fmt.Sprintf("http://127.%d.%d.%d:%d/%s", 1+n/62500%200, n/250%250, 1+n%250, sitePort, p.name)
}

func options(engine string) scrape.Options {
	o := scrape.DefaultOptions()
	if engine == "pdf" {
		engine = "http"
	}
	o.Engine, o.Formats = scrape.Engine(engine), []scrape.Format{scrape.Markdown, scrape.MetadataFormat, scrape.Links}
	return o
}

func post(way *http.Transport, endpoint string, body any) (*http.Response, error) {
	raw, _ := json.Marshal(body)
	raw = bytes.Replace(raw, []byte(`"main_content":true`), []byte(`"main_content":false`), 1)
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/v1/%s", serverPort, endpoint), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	return way.RoundTrip(req)
}

// many reads pages with one request: a batch of pages of different hosts, or a crawl of one host, which leads
// to all of them.
func many(way *http.Transport, engine string, work []*sample) (results []outcome) {
	start := time.Now()
	var body any
	if engine == "batch" {
		batch := scrape.BatchRequest{Options: options("http")}
		for _, p := range work {
			batch.URLs = append(batch.URLs, address(p))
		}
		body = batch
	} else {
		body = scrape.CrawlRequest{Request: scrape.Request{URL: address(&sample{name: "start"}), Options: options("http")}, Limit: len(work) + 1, MaxDepth: 1}
	}
	resp, err := post(way, engine, body)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	for d := json.NewDecoder(resp.Body); ; {
		var one struct {
			Index int
			scrape.Result
		}
		if err := d.Decode(&one); errors.Is(err, io.EOF) {
			return results
		} else if err != nil {
			log.Fatal(err)
		}
		name, _, _ := strings.Cut(one.URL[strings.LastIndexByte(one.URL, '/')+1:], "?")
		if at := slices.IndexFunc(work, func(p *sample) bool { return p.name == name }); at >= 0 {
			results = append(results, judge(work[at], &one.Result, time.Since(start).Seconds()))
		}
	}
}

func judge(p *sample, result *scrape.Result, seconds float64) outcome {
	o := outcome{page: p, seconds: seconds}
	if !result.OK {
		o.problem = string(result.Error.Code)
		return o
	}
	origin := result.URL[:strings.LastIndexByte(result.URL, '/')+1]
	o.text = strings.ReplaceAll(*result.Markdown, origin, "/")
	for _, text := range p.must {
		if !strings.Contains(o.text, text) {
			o.problem = "without " + text
		}
	}
	if p.name == "restless" || p.name == "moving" {
		o.text = "" // their clocks are never the same
	}
	return o
}

// recorded takes the pages out of the archive that bench/content downloads.
func recorded(name string, first int) ([]*sample, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	var pages []*sample
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return pages, nil
		}
		if err != nil {
			return nil, err
		}
		if !strings.HasSuffix(h.Name, ".html.gz") {
			continue
		}
		if first > 0 && len(pages) == first {
			return pages, nil
		}
		page, err := gzip.NewReader(t)
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(page)
		if err != nil {
			return nil, err
		}
		pages = append(pages, &sample{name: "p" + strconv.Itoa(len(pages)), html: string(raw)})
	}
}

// kind names what a process is for, by its command line. Chromium writes its own with spaces.
func kind(pid, root int) string {
	raw, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	args := strings.FieldsFunc(string(raw), func(r rune) bool { return r == 0 || r == ' ' })
	name := "browser"
	for _, arg := range args {
		if of, ok := strings.CutPrefix(arg, "--type="); ok {
			name = "browser: " + of
		}
		if of, ok := strings.CutPrefix(arg, "--utility-sub-type="); ok {
			return "browser: " + of
		}
	}
	switch {
	case pid == root:
		return "program"
	case len(args) > 1 && args[1] == "worker":
		return "page worker"
	}
	return name
}

// watch follows a process and all that it starts. The function it returns gives the seconds of processor
// time of each kind of process, and the most memory in MB, in which shared memory counts once.
func watch(root int) func() (cpu map[string]float64, peak float64) {
	type process struct{ parent, ticks int }
	seen := map[int]process{}
	mine := map[int]bool{root: true}
	before := map[int]int{}
	kinds := map[int]string{}
	var most float64
	look := func() {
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
			for up := p.parent; !mine[pid] && up > 1; up = seen[up].parent {
				if mine[up] {
					mine[pid] = true
				}
			}
			// One that was just started may still have the command line of the other that did it.
			if mine[pid] && (kinds[pid] == "" || kinds[pid] == "browser: zygote" || p.ticks < 3) {
				kinds[pid] = kind(pid, root)
			}
		}
	}
	memory := func() (kb int) {
		for pid := range mine {
			raw, _ := os.ReadFile(fmt.Sprintf("/proc/%d/smaps_rollup", pid))
			for line := range strings.Lines(string(raw)) {
				if f := strings.Fields(line); len(f) == 3 && f[0] == "Pss:" {
					size, _ := strconv.Atoi(f[1])
					kb += size
				}
			}
		}
		return kb
	}
	look()
	for pid := range mine {
		before[pid] = seen[pid].ticks
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			look()
			if i%10 == 0 {
				most = max(most, float64(memory())/1024)
			}
			select {
			case <-stop:
				look()
				return
			case <-time.After(25 * time.Millisecond):
			}
		}
	}()
	return func() (cpu map[string]float64, peak float64) {
		close(stop)
		<-done
		cpu = map[string]float64{}
		for pid := range mine {
			cpu[kinds[pid]] += float64(seen[pid].ticks-before[pid]) / 100
		}
		return cpu, most
	}
}
