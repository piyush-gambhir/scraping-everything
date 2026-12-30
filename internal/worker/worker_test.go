package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

// TestMain lets the test binary be a worker. Some pages make it misbehave, as a library might on a
// page that nobody has thought of.
func TestMain(m *testing.M) {
	if len(os.Args) == 1 || os.Args[1] != "worker" {
		os.Exit(m.Run())
	}
	limitMemory()
	serve(os.Stdin, os.Stdout, func(job *Job, source string) *Answer {
		if strings.HasPrefix(source, "slow") {
			time.Sleep(300 * time.Millisecond)
			return &Answer{}
		}
		if at, ok := strings.CutPrefix(source, "killed the first time, "); ok {
			if os.Mkdir(at, 0o700) == nil {
				syscall.Kill(os.Getpid(), syscall.SIGKILL)
			}
			return &Answer{Model: "done"}
		}
		switch source {
		case "loop":
			for i := 0; ; i++ {
			}
		case "memory":
			var all [][]byte
			for {
				all = append(all, make([]byte, 1<<20))
				clear(all[len(all)-1])
			}
		case "at once":
			all := make([]byte, 16<<30)
			for i := range all {
				all[i] = 1
			}
		case "stack":
			var f func(int) int
			f = func(i int) int { return f(i+1) + 1 }
			f(0)
		case "exit":
			os.Exit(7)
		case "long":
			return &Answer{Model: strings.Repeat("x", maxAnswer)}
		case "environment":
			return &Answer{Model: strings.Join(os.Environ(), " ") + fmt.Sprint(" ", os.Getpid())}
		}
		return work(job, source)
	})
}

func newPool(t *testing.T) *Pool {
	t.Helper()
	p, err := NewPool([]string{os.Args[0], "worker"}, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// inProcess does the work here.
func inProcess(t *testing.T) *Pool {
	t.Helper()
	p, err := NewPool(nil, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func job(formats ...string) *Job {
	u, _ := url.Parse("https://site.example/a?b=1")
	return &Job{Requested: u, URL: u, Status: 200, Header: http.Header{}, Formats: formats, EvenShell: true}
}

const plain = `<title>T</title><h1>Bakery</h1><p>Fresh bread <a href="/x">every morning</a>.</p>
	<script type="application/ld+json">{"@type":"Thing","n":1234567890123456789}</script>`

func TestAnswersAreTheSameInAProcess(t *testing.T) {
	there := newPool(t)
	here := inProcess(t)
	j := job(Markdown, Text, HTML, Links, Images, Metadata, StructuredData, Forms, Tables)
	j.MainContent, j.Follow, j.ForModel, j.Selectors = true, true, 1000, map[string]string{"h": "h1", "none": "h6"}
	a, err := there.Do(t.Context(), t, j, plain)
	if err != nil {
		t.Fatal(err)
	}
	b, err := here.Do(t.Context(), t, j, plain)
	if err != nil {
		t.Fatal(err)
	}
	if x, y := fmt.Sprintf("%+v %+v %s", a, *a.Content, *a.Content.Markdown), fmt.Sprintf("%+v %+v %s", b, *b.Content, *b.Content.Markdown); strip(x) != strip(y) {
		t.Errorf("got  %s\nwant %s", x, y)
	}
	if a.Content.Images == nil || a.Content.Tables == nil || len(a.Follow) != 1 || a.Content.Selectors["none"] == nil {
		t.Errorf("got %+v", a)
	}
}

// strip leaves out addresses in memory.
func strip(s string) string {
	fields := strings.Fields(s)
	for i, f := range fields {
		if j := strings.Index(f, "0x"); j >= 0 {
			fields[i] = f[:j]
		}
	}
	return strings.Join(fields, " ")
}

// TestNothingOutlivesTheDeadline is the promise of this package: it holds for work that never ends.
func TestNothingOutlivesTheDeadline(t *testing.T) {
	p := newPool(t)
	for range 2 {
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		start := time.Now()
		_, err := p.Do(ctx, t, job(), "loop")
		cancel()
		if err != context.DeadlineExceeded || time.Since(start) > time.Second {
			t.Errorf("got %v after %v", err, time.Since(start))
		}
	}
	if _, err := p.Do(t.Context(), t, job(Markdown), plain); err != nil {
		t.Errorf("the next page: %v", err)
	}
	p.Close()
	if left := children(t); left != "" {
		t.Errorf("these are left:\n%s", left)
	}
}

// children lists the workers of this process.
func children(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("ps", "-A", "-o", "ppid=,pid=,stat=,args=").Output()
	if err != nil {
		t.Fatal(err)
	}
	var found strings.Builder
	for line := range strings.Lines(string(out)) {
		if f := strings.Fields(line); f[0] == fmt.Sprint(os.Getpid()) && strings.HasSuffix(strings.TrimSpace(line), " worker") {
			found.WriteString(line)
		}
	}
	return found.String()
}

func TestBadWork(t *testing.T) {
	if withRaceDetector && runtime.GOOS == "linux" {
		t.Skip("the race detector needs more memory than the system gives a worker. The test image runs this without it")
	}
	p := newPool(t)
	for source, want := range map[string]fault.Code{
		"memory": fault.TooLarge, "at once": fault.TooLarge, "long": fault.TooLarge, "stack": fault.Internal, "exit": fault.Internal,
	} {
		start := time.Now()
		_, err := p.Do(t.Context(), t, job(), source)
		if err == nil || fault.From(err, fault.Internal).Code != want {
			t.Errorf("%s: got %v, want %s", source, err, want)
		}
		t.Logf("%s: %v after %v", source, err, time.Since(start))
	}
	if _, err := p.Do(t.Context(), t, job(Markdown), plain); err != nil {
		t.Errorf("the next page: %v", err)
	}
}

func TestWorkersAreUsedAgain(t *testing.T) {
	p := newPool(t)
	first, err := p.Do(t.Context(), t, job(), "environment")
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Do(t.Context(), t, job(), "environment")
	if err != nil || first.Model != second.Model {
		t.Errorf("got %q and %q, %v", first.Model, second.Model, err)
	}

	// One that died while it waited is not the next page's problem.
	p.mu.Lock()
	for _, w := range p.idle {
		w.cmd.Process.Kill()
	}
	p.mu.Unlock()
	if _, err := p.Do(t.Context(), t, job(), "environment"); err != nil {
		t.Errorf("after they died: %v", err)
	}
}

func TestWorkerGetsNoSecrets(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "s3cret")
	a, err := newPool(t).Do(t.Context(), t, job(), "environment")
	if err != nil || !strings.HasPrefix(a.Model, "GOMAXPROCS=2 GOTRACEBACK=none ") {
		t.Errorf("the worker has %q, %v", a.Model, err)
	}
}

// TestWorkerEndsWithoutUs starts a worker by hand and leaves it alone in the middle of a job.
func TestWorkerEndsWithoutUs(t *testing.T) {
	c := exec.Command(os.Args[0], "worker")
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	io.ReadFull(out, make([]byte, len(hello)))
	j := job()
	j.Time = time.Hour
	if err := send(in, j, "loop"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	in.Close()
	gone := make(chan error, 1)
	go func() { gone <- c.Wait() }()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		syscall.Kill(c.Process.Pid, syscall.SIGKILL)
		t.Error("it is still working")
	}
}

func TestOtherPrograms(t *testing.T) {
	for _, command := range []string{"/bin/echo", "/usr/bin/true"} {
		p, err := NewPool([]string{command, "a longer text than a worker says at the start"}, 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Do(t.Context(), t, job(), plain); err == nil || !strings.Contains(err.Error(), "not a page worker") {
			t.Errorf("%s: got %v", command, err)
		}
		p.Close()
	}
}

// TestDetails reads the HTML as it is written, also when a browser has marked it.
func TestDetails(t *testing.T) {
	j := job(Links, Details)
	for name, p := range map[string]*Pool{"in a process": newPool(t), "here": inProcess(t)} {
		for mark, source := range map[page.Mark]string{
			"":  `<p>text and more text<a href="a?b">A</a><a href="a?b">B</a>`,
			"m": `<html><head></head><body><p m-hidden="all">text and more text</p><a href="a?b">A</a><a href="a?b">B</a></body></html>`,
		} {
			j.Mark = mark
			a, err := p.Do(t.Context(), t, j, source)
			if err != nil {
				t.Fatal(err)
			}
			if d := a.Content.Details; len(a.Content.Links) != 1 || d == nil || len(d.Links) != 2 || d.Links[1].Text != "B" || d.Links[0].Href != "a?b" || d.Shape.Elements != 4 {
				t.Errorf("%s, %q: %+v", name, mark, d)
			}
		}
	}
}

// TestAddressesKeepTheirBytes reads a page whose address is not in UTF-8.
func TestAddressesKeepTheirBytes(t *testing.T) {
	for raw, want := range map[string]string{
		"http://a.example/caf%E9/index.html":        "http://a.example/caf%E9/brot.html",
		"http://a.example/a%2Fb/%FF?q=%E9#%E9":      "http://a.example/a%2Fb/brot.html",
		"http://a.example:80/caf\xe9/?q=caf\xe9":    "http://a.example:80/caf%E9/brot.html",
		"http://xn--caf-dma.example/%e9/%zz/a b/..": "",
	} {
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		j := job(Links, Forms)
		j.Requested, j.URL = u, u
		for name, p := range map[string]*Pool{"in a process": newPool(t), "here": inProcess(t)} {
			a, err := p.Do(t.Context(), t, j, `<a href="brot.html">Brot</a><form action="brot.html">`)
			if err != nil {
				t.Fatal(err)
			}
			if got := a.Content.Links[0].URL; got != want || a.Content.Forms[0].Action != want {
				t.Errorf("%q, %s: got %q", raw, name, got)
			}
		}
	}
}

func TestWeightCoversMemoryAndJSON(t *testing.T) {
	many := func(n int, s string) string { return strings.Repeat(s, n) }
	j := job(Markdown, Text, HTML, Links, Images, Metadata, StructuredData, Forms, Tables, Details)
	j.Selectors = map[string]string{"all": "*"}
	for name, source := range map[string]string{
		"empty cells":        "<table><tr><th>a" + many(200, "<tr>"+many(200, "<td>")) + "</table>",
		"small objects":      `<script type="application/ld+json">[` + many(50_000, `{"a":0},`) + `0]</script>`,
		"empty lists":        `<script type="application/ld+json">{"a":[` + many(50_000, `[],`) + `0]}</script>`,
		"control characters": "<p>" + many(100_000, "a\x01"),
		"line separators":    "<p>" + many(100_000, "a\u2028"),
		"quotes":             "<p>" + many(100_000, `"\`),
		"links":              many(20_000, "<a href=?1>") + many(20_000, "<a href=#>x</a>"),
		"options":            "<form><select>" + many(50_000, "<option>a"),
	} {
		var raw bytes.Buffer
		answer := do(j, source)
		if answer.Panic != "" || answer.Refusal != nil {
			t.Fatalf("%s: %+v", name, answer)
		}
		if err := send(&raw, answer, ""); err != nil {
			t.Fatal(err)
		}
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		back := &Answer{}
		if _, err := receive(&raw, back, 1<<30); err != nil {
			t.Fatal(err)
		}
		size := raw.Cap()
		raw = bytes.Buffer{}
		runtime.GC()
		runtime.ReadMemStats(&after)
		weight, held := Weigh(answer), int(after.HeapAlloc-before.HeapAlloc)+size
		if held > weight*3/2 || size/2 > weight {
			t.Errorf("%s: weighs %d, takes %d and is %d long in JSON", name, weight, held, size)
		}
		runtime.KeepAlive(back)
	}
}

// TestLongPagesAreCut reads pages that are too much as a whole.
func TestLongPagesAreCut(t *testing.T) {
	if withRaceDetector {
		t.Skip("it makes this twenty times slower, and there is nothing concurrent here. The container runs it without")
	}
	p := newPool(t)
	row := "<tr><td>one<td>two<td>three<td>four</tr>"
	for name, tc := range map[string]struct {
		source string
		max    int
		cut    bool
		want   fault.Code
	}{
		"many parts":           {source: "<h1>Start</h1><table>" + strings.Repeat(row, 200_000), cut: true},
		"a long answer":        {source: "<h1>Start</h1>" + strings.Repeat("<p>word", 600_000), max: 3 << 20, cut: true},
		"an ordinary page":     {source: "<h1>Start</h1>" + strings.Repeat("<p>word", 1000), max: 3 << 20},
		"a short hostile page": {source: "<h1>Start</h1>" + strings.Repeat("<p>word", 100_000), max: 1000, want: fault.TooLarge},
	} {
		j := job(Markdown)
		j.MaxAnswer = tc.max
		a, err := p.Do(t.Context(), t, j, tc.source)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if tc.want != "" {
			if a.Refusal == nil || a.Refusal.Code != tc.want {
				t.Errorf("%s: got %v", name, a.Refusal)
			}
			continue
		}
		if a.Refusal != nil || a.Cut != tc.cut || !strings.HasPrefix(*a.Content.Markdown, "# Start\n") {
			t.Errorf("%s: got %v, cut %v", name, a.Refusal, a.Cut)
		}
	}
}

// TestLargePagesTakeTurns gives the pool more large pages at once than there is memory for.
func TestLargePagesTakeTurns(t *testing.T) {
	p := newPool(t)
	large := "slow" + strings.Repeat("<a>x</a>", 200_000)
	if n := job().need(large); n < maxMemory/2 || n > maxMemory {
		t.Fatalf("a page with %d tags needs %d MB", 400_000, n>>20)
	}
	start := time.Now()
	var all sync.WaitGroup
	for i := range 6 {
		all.Go(func() {
			if _, err := p.Do(t.Context(), i, job(), large); err != nil {
				t.Error(err)
			}
		})
	}
	for p.memory.Used() == 0 {
		time.Sleep(time.Millisecond)
	}
	if _, err := p.Do(t.Context(), "somebody else", job(), "slow"); err != nil || p.memory.Used() == 0 {
		t.Errorf("a small page came last, %v", err)
	}
	all.Wait()
	if took := time.Since(start); took < 1800*time.Millisecond {
		t.Errorf("six large pages took %v, so they were worked on at once", took)
	}
	if p.memory.Used() != 0 {
		t.Errorf("%d bytes were not given back", p.memory.Used())
	}
}

// TestAWorkerThatIsKilled is about a machine without memory, which ends a process that may have taken little.
func TestAWorkerThatIsKilled(t *testing.T) {
	p := newPool(t)
	p.starts.Wait()
	p.mu.Lock()
	for _, w := range p.idle {
		w.kill()
	}
	p.idle, p.starting = nil, true // so that the next one is new
	p.mu.Unlock()
	a, err := p.Do(t.Context(), t, job(), "killed the first time, "+t.TempDir()+"/x")
	if err != nil || a.Model != "done" {
		t.Errorf("got %+v, %v", a, err)
	}
}

// TestPDFsTakeTurns gives the pool more PDF files at once than there is memory for, because each may have to
// load the parser. A short file takes as much as a long one.
func TestPDFsTakeTurns(t *testing.T) {
	p := newPool(t)
	start := time.Now()
	var all sync.WaitGroup
	for i := range 6 {
		all.Go(func() {
			j := job()
			j.PDF = true
			if _, err := p.Do(t.Context(), i, j, "slow"); err != nil {
				t.Error(err)
			}
		})
	}
	time.Sleep(100 * time.Millisecond)
	if used := p.memory.Used(); used < 2*400<<20 || used > p.memory.Size() {
		t.Errorf("%d MB are taken", used>>20)
	}
	if _, err := p.Do(t.Context(), "somebody else", job(), "slow"); err != nil || p.memory.Used() == 0 {
		t.Errorf("an ordinary page came last, %v", err)
	}
	all.Wait()
	if took := time.Since(start); took < 900*time.Millisecond {
		t.Errorf("all of them were read at once, in %v", took)
	}
	if p.memory.Used() != 0 {
		t.Error("memory was not given back")
	}
}

// TestPDFsHaveTheirOwnWorkers is about the memory that the parser keeps, and the second that it takes to load.
func TestPDFsHaveTheirOwnWorkers(t *testing.T) {
	p := newPool(t)
	id := func(pdf bool) string {
		t.Helper()
		j := job()
		j.PDF = pdf
		a, err := p.Do(t.Context(), t, j, "environment")
		if err != nil {
			t.Fatal(err)
		}
		return a.Model
	}
	reader := id(true)
	for range 3 {
		if id(false) == reader {
			t.Error("an ordinary page went to the worker that has the parser")
		}
		if id(true) != reader {
			t.Error("the parser was loaded again")
		}
	}
	// Only a few of them stay.
	var all sync.WaitGroup
	for i := range 4 {
		all.Go(func() {
			j := job()
			j.PDF = true
			p.Do(t.Context(), i, j, "slow")
		})
	}
	all.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.readers) != 1 {
		t.Errorf("%d workers with the parser wait", len(p.readers))
	}
}

func TestSelectorBoundaries(t *testing.T) {
	job := Job{}
	hash := func(a, b []string) string {
		return job.hash(&Content{Selectors: map[string][]string{"available": a, "sold_out": b}}, nil)
	}
	sku := []string{"SKU7"}
	if hash(sku, nil) == hash(nil, sku) || hash(nil, []string{" "}) != "" {
		t.Error("lost selector boundaries or hashed empty text")
	}
	// Callers keep the hashes of pages with one selector or none, so those stay as they were.
	if got := job.hash(&Content{Selectors: map[string][]string{"price": sku}}, nil); got != Hash("", "SKU7") {
		t.Errorf("one selector: %s", got)
	}
}

func TestFrameBudget(t *testing.T) {
	u, _ := url.Parse("https://a.example")
	source := strings.Repeat(`<iframe srcdoc="<p>one</p>"></iframe>`, 100) + `<iframe srcdoc="<p>last</p>"></iframe>`
	a := work(&Job{URL: u, Requested: u, Status: 200, Formats: []string{Text}, EvenShell: true}, source)
	if a.Content == nil || !a.Cut || strings.Count(*a.Content.Text, "one") != 100 || strings.Contains(*a.Content.Text, "last") {
		t.Errorf("cut %v, characters %d, refusal %v", a.Cut, a.Characters, a.Refusal)
	}
}

func TestNoFrames(t *testing.T) {
	u, _ := url.Parse("https://a.example")
	const inner = `<title>no</title><h2>no</h2><a href=/no>no</a><img src=/no.png><form action=/no><input name=no></form><table><tr><th>no<th>no<tr><td>no<td>no</table><p itemscope><b itemprop=no>no</b><b itemprop=no2>no</b></p>`
	source := `<title>Bakery</title><p>` + strings.Repeat("Bread. ", 40) + `</p><iframe srcdoc="` + inner + `"></iframe><iframe src="https://b.example/book" width=600 height=400></iframe>`
	job := Job{URL: u, Requested: u, Status: 200, Selectors: map[string]string{"b": "b, h2"}, Follow: true, ForModel: 10_000,
		Formats: []string{Markdown, Text, HTML, Links, Images, Metadata, StructuredData, Forms, Tables}}
	if a := work(&job, source); !a.Shell {
		t.Error("a frame is no reason for a browser")
	}
	job.NoFrames = true
	a := work(&job, source)
	raw, _ := json.Marshal(a)
	if a.Shell || a.Content == nil || strings.Contains(strings.ReplaceAll(string(raw), "noindex", ""), "no") {
		t.Errorf("got %s", raw)
	}
}
