package worker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
)

// TestMain lets the test binary be a worker. Some pages make it misbehave, as a library might on a
// page that nobody has thought of.
func TestMain(m *testing.M) {
	if len(os.Args) == 1 || os.Args[1] != "worker" {
		os.Exit(m.Run())
	}
	limitMemory()
	serve(os.Stdin, os.Stdout, func(job *Job, source string) *Answer {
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
		return do(job, source)
	})
}

func newPool(t *testing.T) *Pool {
	t.Helper()
	p, err := NewPool([]string{os.Args[0], "worker"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func job(formats ...string) *Job {
	u, _ := url.Parse("https://site.example/a?b=1")
	return &Job{Requested: u, URL: u, Status: 200, Header: http.Header{}, Formats: formats, EvenShell: true}
}

const plain = `<title>T</title><h1>Bakery</h1><p>Fresh bread <a href="/x">every morning</a>.</p>
	<script type="application/ld+json">{"@type":"Thing","n":1234567890123456789}</script>`

func TestAnswersAreTheSameInAProcess(t *testing.T) {
	there, here := newPool(t), &Pool{}
	j := job(Markdown, Text, HTML, Links, Images, Metadata, StructuredData, Forms, Tables)
	j.MainContent, j.Follow, j.ForModel, j.Selectors = true, true, 1000, map[string]string{"h": "h1", "none": "h6"}
	a, err := there.Do(t.Context(), j, plain)
	if err != nil {
		t.Fatal(err)
	}
	b, err := here.Do(t.Context(), j, plain)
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
		_, err := p.Do(ctx, job(), "loop")
		cancel()
		if err != context.DeadlineExceeded || time.Since(start) > time.Second {
			t.Errorf("got %v after %v", err, time.Since(start))
		}
	}
	if _, err := p.Do(t.Context(), job(Markdown), plain); err != nil {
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
	p := newPool(t)
	for source, want := range map[string]fault.Code{
		"memory": fault.TooLarge, "at once": fault.TooLarge, "long": fault.TooLarge, "stack": fault.Internal, "exit": fault.Internal,
	} {
		start := time.Now()
		_, err := p.Do(t.Context(), job(), source)
		if err == nil || fault.From(err, fault.Internal).Code != want {
			t.Errorf("%s: got %v, want %s", source, err, want)
		}
		t.Logf("%s: %v after %v", source, err, time.Since(start))
	}
	if _, err := p.Do(t.Context(), job(Markdown), plain); err != nil {
		t.Errorf("the next page: %v", err)
	}
}

func TestWorkersAreUsedAgain(t *testing.T) {
	p := newPool(t)
	first, err := p.Do(t.Context(), job(), "environment")
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Do(t.Context(), job(), "environment")
	if err != nil || first.Model != second.Model {
		t.Errorf("got %q and %q, %v", first.Model, second.Model, err)
	}

	// One that died while it waited is not the next page's problem.
	p.mu.Lock()
	for _, w := range p.idle {
		w.cmd.Process.Kill()
	}
	p.mu.Unlock()
	if _, err := p.Do(t.Context(), job(), "environment"); err != nil {
		t.Errorf("after they died: %v", err)
	}
}

func TestWorkerGetsNoSecrets(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "s3cret")
	a, err := newPool(t).Do(t.Context(), job(), "environment")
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
		p, err := NewPool([]string{command, "a longer text than a worker says at the start"}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Do(t.Context(), job(), plain); err == nil || !strings.Contains(err.Error(), "not a page worker") {
			t.Errorf("%s: got %v", command, err)
		}
		p.Close()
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
		for name, p := range map[string]*Pool{"in a process": newPool(t), "here": {}} {
			a, err := p.Do(t.Context(), j, `<a href="brot.html">Brot</a><form action="brot.html">`)
			if err != nil {
				t.Fatal(err)
			}
			if got := a.Content.Links[0].URL; got != want || a.Content.Forms[0].Action != want {
				t.Errorf("%q, %s: got %q", raw, name, got)
			}
		}
	}
}
