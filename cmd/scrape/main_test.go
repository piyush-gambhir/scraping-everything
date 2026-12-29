package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// TestMain lets the test binary be the program itself, so that the tests can run it.
func TestMain(m *testing.M) {
	// A page worker gets no environment, so its argument has to be enough.
	if os.Getenv("SCRAPE_TEST_MAIN") == "1" || len(os.Args) == 2 && os.Args[1] == workerCommand {
		os.Exit(run(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func program(ctx context.Context, env []string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, os.Args[0], args...)
	c.Env = append([]string{"SCRAPE_TEST_MAIN=1", "PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "TMPDIR=" + os.TempDir()}, env...)
	return c
}

func scrapeCLI(t *testing.T, env []string, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	c := program(t.Context(), env, args...)
	var out, errOut bytes.Buffer
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(stdin), &out, &errOut
	c.Run()
	return out.String(), errOut.String(), c.ProcessState.ExitCode()
}

// site is a local website and the options that let the program read it.
func site(t *testing.T, body string) (string, []string) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	return s.URL, []string{"--allow-private-networks", "--allowed-ports", u.Port()}
}

const bakery = `<title>Bakery</title><h1>Bakery</h1><p>We bake bread every morning.</p><a href="/two">two</a>`

func TestCommands(t *testing.T) {
	address, local := site(t, bakery)
	with := func(args ...string) []string { return append(args, local...) }
	for name, tc := range map[string]struct {
		args  []string
		stdin string
		code  int
		out   string
		err   string
	}{
		"markdown":      {args: with("fetch", address), out: "# Bakery\n\nWe bake bread every morning.\n"},
		"json":          {args: with("fetch", address, "--json"), out: `"engine": "http"`},
		"two formats":   {args: with("fetch", address, "--formats", "links,text"), out: `"links": [`},
		"selector":      {args: with("fetch", address, "--selector", "title=h1"), out: `"Bakery"`},
		"private":       {args: []string{"fetch", address}, code: 1, err: "address_not_allowed"},
		"private, json": {args: []string{"fetch", address, "--json"}, code: 1, out: `"code": "address_not_allowed"`},
		"bad option":    {args: []string{"fetch", address, "--nonsense"}, code: 1, err: "nonsense"},
		"bad format":    {args: with("fetch", address, "--formats", "pdf"), code: 1, err: "pdf"},
		"no address":    {args: []string{"fetch"}, code: 1, err: "one address"},
		"map":           {args: with("map", address), out: address + "/two\n"},
		"crawl":         {args: with("crawl", address, "--limit", "2"), out: `{"summary":{"pages":2,"ok":2`},
		"batch":         {args: with("batch"), stdin: address + "/a\n# no\n\n" + address + "/b\n", out: `{"index":1,`},
		"version":       {args: []string{"version"}, out: "dev\n"},
		"help":          {args: []string{"help"}, out: "Usage: scrape"},
		"command help":  {args: []string{"crawl", "--help"}, err: "max-depth"},
		"no command":    {code: 2, err: "Usage: scrape"},
		"unknown":       {args: []string{"steal"}, code: 2, err: "steal"},
		"lambda":        {args: []string{"lambda"}, code: 1, err: "AWS Lambda"},
		"lambda, local": {args: []string{"lambda", "--allow-private-networks"}, code: 1, err: "private networks"},
	} {
		t.Run(name, func(t *testing.T) {
			out, errOut, code := scrapeCLI(t, nil, tc.stdin, tc.args...)
			if code != tc.code || !strings.Contains(out, tc.out) || !strings.Contains(errOut, tc.err) {
				t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
			}
		})
	}
}

func TestFetchIfHash(t *testing.T) {
	address, local := site(t, bakery)
	fetch := func(args ...string) (string, string, int) {
		return scrapeCLI(t, nil, "", append(append([]string{"fetch", address}, args...), local...)...)
	}
	out, _, _ := fetch("--formats", "markdown", "--json")
	var page scrape.Result
	if err := json.Unmarshal([]byte(out), &page); err != nil || page.ContentHash == "" {
		t.Fatalf("%v: %s", err, out)
	}
	if out, errOut, code := fetch("--if-hash", page.ContentHash); code != 0 || out != "" || !strings.Contains(errOut, "not changed") {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if out, _, code := fetch("--if-hash", "other"); code != 0 || !strings.HasPrefix(out, "# Bakery") {
		t.Errorf("exit %d: %s", code, out)
	}
}

// TestFetchHalfAPage has a server that stops in the middle. What came is no proof of a change.
func TestFetchHalfAPage(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Length", "100000")
		io.WriteString(w, bakery)
	}))
	defer web.Close()
	u, _ := url.Parse(web.URL)
	out, errOut, code := scrapeCLI(t, nil, "", "fetch", web.URL, "--ignore-robots", "--if-hash", "other", "--allow-private-networks", "--allowed-ports", u.Port())
	if code != 0 || !strings.HasPrefix(out, "# Bakery") || !strings.Contains(errOut, "cannot be compared") {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestExtractCommand(t *testing.T) {
	address, local := site(t, bakery)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"c","model":"m","choices":[{"message":{"role":"assistant","content":"{\"name\":\"Bakery\"}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2}}`)
	}))
	defer model.Close()
	schema := filepath.Join(t.TempDir(), "schema.json")
	os.WriteFile(schema, []byte(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`), 0o600)
	env := []string{"SCRAPE_LLM_BASE_URL=" + model.URL, "SCRAPE_LLM_API_KEY=k", "SCRAPE_LLM_MODEL=m"}
	out, errOut, code := scrapeCLI(t, env, "", append([]string{"extract", address, "--schema", schema, "--provider", "openai_compatible"}, local...)...)
	if code != 0 || out != "{\n  \"name\": \"Bakery\"\n}\n" {
		t.Errorf("exit %d, %s%s", code, out, errOut)
	}
}

func TestServeRefusesUnsafeSettings(t *testing.T) {
	for name, tc := range map[string]struct {
		env  []string
		args []string
		want string
	}{
		"open without a token":    {nil, []string{"--listen", "0.0.0.0:0"}, "SCRAPE_TOKEN"},
		"every interface":         {nil, []string{"--listen", ":0"}, "SCRAPE_TOKEN"},
		"private networks, open":  {[]string{"SCRAPE_TOKEN=x", "SCRAPE_ALLOW_PRIVATE_NETWORKS=true"}, []string{"--listen", "0.0.0.0:0"}, "private networks"},
		"nonsense in environment": {[]string{"SCRAPE_CONCURRENCY=many"}, nil, "SCRAPE_CONCURRENCY"},
		"too much in environment": {[]string{"SCRAPE_CONCURRENCY=4294967297"}, nil, "SCRAPE_CONCURRENCY"},
		"proxy without a country": {[]string{"SCRAPE_PROXY_URL=http://u-{country}:s3cret@p.example"}, nil, "country"},
	} {
		out, errOut, code := scrapeCLI(t, tc.env, "", append([]string{"serve"}, tc.args...)...)
		if code != 1 || !strings.Contains(errOut, tc.want) || strings.Contains(out+errOut, "s3cret") {
			t.Errorf("%s: exit %d, %s%s", name, code, out, errOut)
		}
	}
}

// start runs "serve" and returns its address.
func start(t *testing.T, env []string, args ...string) (*exec.Cmd, string) {
	t.Helper()
	c := program(context.Background(), env, append([]string{"serve", "--listen", "127.0.0.1:0"}, args...)...)
	log, _ := c.StderrPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	lines := bufio.NewScanner(log)
	if !lines.Scan() {
		t.Fatal("the server did not start")
	}
	var line struct{ Address string }
	if err := json.Unmarshal(lines.Bytes(), &line); err != nil {
		t.Fatalf("%s: %v", lines.Text(), err)
	}
	go io.Copy(io.Discard, log)
	return c, "http://" + line.Address
}

func TestServeWarnsAboutTheUserAgent(t *testing.T) {
	for name, tc := range map[string]struct {
		env  []string
		args []string
		want bool
	}{
		"not set": {nil, nil, true}, "in the environment": {[]string{"SCRAPE_USER_AGENT=Bot/1 (+https://b.example/bot)"}, nil, false},
		"as an option": {nil, []string{"--user-agent", "Bot/1"}, false},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		c := program(ctx, tc.env, append([]string{"serve", "--listen", "127.0.0.1:0"}, tc.args...)...)
		var log bytes.Buffer
		c.Stderr = &log
		c.Run()
		cancel()
		if !strings.Contains(log.String(), `"listening"`) || strings.Contains(log.String(), "SCRAPE_USER_AGENT") != tc.want {
			t.Errorf("%s: got %s", name, log.String())
		}
	}
}

func childProcesses(t *testing.T, parent int) []string {
	t.Helper()
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=").Output()
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for line := range strings.Lines(string(out)) {
		if f := strings.Fields(line); len(f) == 2 && f[1] == strconv.Itoa(parent) {
			found = append(found, f[0])
		}
	}
	return found
}

func alive(pid string) bool {
	out, _ := exec.Command("ps", "-o", "stat=", "-p", pid).Output()
	stat := strings.TrimSpace(string(out))
	return stat != "" && !strings.HasPrefix(stat, "Z")
}

func TestBrowsersNeverOutliveTheProgram(t *testing.T) {
	chromium := os.Getenv("SCRAPE_CHROMIUM_PATH")
	if chromium == "" {
		chromium = scrape.FindChromium()
	}
	if chromium == "" {
		t.Skip("Chromium is not installed here")
	}
	address, local := site(t, `<div id="root"></div><script>document.getElementById('root').textContent = 'Read by a browser'</script>`)
	env := []string{"SCRAPE_CHROMIUM_PATH=" + chromium, "SCRAPE_CHROMIUM_NO_SANDBOX=" + os.Getenv("SCRAPE_CHROMIUM_NO_SANDBOX")}
	for name, signal := range map[string]syscall.Signal{"stopped": syscall.SIGTERM, "killed": syscall.SIGKILL} {
		t.Run(name, func(t *testing.T) {
			// Not t.TempDir, whose long names are too much for some browsers.
			temp, err := os.MkdirTemp("", "")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(temp)
			env := append(env, "TMPDIR="+temp)
			c, api := start(t, env, local...)
			resp, err := http.Post(api+"/v1/scrape", "application/json", strings.NewReader(`{"url":"`+address+`"}`))
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if !strings.Contains(string(body), "Read by a browser") {
				t.Fatalf("got %s", body)
			}
			browsers := childProcesses(t, c.Process.Pid)
			if len(browsers) == 0 {
				t.Fatal("no browser is running")
			}
			c.Process.Signal(signal)
			c.Wait()
			if signal == syscall.SIGTERM && c.ProcessState.ExitCode() != 0 {
				t.Errorf("exit %d", c.ProcessState.ExitCode())
			}
			for _, pid := range browsers {
				for deadline := time.Now().Add(10 * time.Second); alive(pid); time.Sleep(50 * time.Millisecond) {
					if time.Now().After(deadline) {
						t.Fatalf("browser %s is still running", pid)
					}
				}
			}
			if signal == syscall.SIGKILL {
				// Nobody could clean up. The next start does.
				_, _ = start(t, env, local...)
			}
			if left, _ := filepath.Glob(filepath.Join(temp, "scrape-*")); len(left) > 0 {
				t.Errorf("these are left: %q", left)
			}
		})
	}
}

// TestSlowPagesDoNotHoldTheServer asks for pages that take seconds of work, with a time limit of one
// second, and then for an ordinary page.
func TestSlowPagesDoNotHoldTheServer(t *testing.T) {
	slow := `<form>` + strings.Repeat("<select><option>a</select>", 190_000)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/slow" {
			io.WriteString(w, slow)
			return
		}
		io.WriteString(w, bakery)
	}))
	defer web.Close()
	u, _ := url.Parse(web.URL)
	c, api := start(t, nil, "--allow-private-networks", "--allowed-ports", u.Port(), "--concurrency", "2")
	ask := func(body string) string {
		resp, err := http.Post(api+"/v1/scrape", "application/json", strings.NewReader(body))
		if err != nil {
			t.Error(err)
			return ""
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return string(out)
	}
	var both sync.WaitGroup
	begun := time.Now()
	for range 2 {
		both.Go(func() {
			if got := ask(`{"url":"` + web.URL + `/slow","timeout_ms":1000,"formats":["markdown","html","text","forms","tables","metadata"]}`); !strings.Contains(got, `"code":"timeout"`) {
				t.Errorf("got %.300s", got)
			}
		})
	}
	both.Wait()
	if took := time.Since(begun); took > 3*time.Second {
		t.Errorf("took %v", took)
	}
	if got := ask(`{"url":"` + web.URL + `/","timeout_ms":2000}`); !strings.Contains(got, "We bake bread") {
		t.Errorf("the next page gave %.300s", got)
	}

	// Without the program, its workers go too, also in the middle of a page.
	go http.Post(api+"/v1/scrape", "application/json", strings.NewReader(`{"url":"`+web.URL+`/slow","formats":["markdown","html","text","forms","tables","metadata"]}`))
	time.Sleep(500 * time.Millisecond)
	workers := childProcesses(t, c.Process.Pid)
	if len(workers) == 0 {
		t.Error("there is no worker")
	}
	c.Process.Kill()
	c.Wait()
	for _, pid := range workers {
		for deadline := time.Now().Add(5 * time.Second); alive(pid); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("worker %s is still running", pid)
			}
		}
	}
}

// TestServeOutlivesItsFile removes the program while it runs, as an update does.
func TestServeOutlivesItsFile(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux keeps a way to the program")
	}
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "scrape")
	if err := os.WriteFile(file, self, 0o755); err != nil {
		t.Fatal(err)
	}
	old := os.Args[0]
	os.Args[0] = file
	defer func() { os.Args[0] = old }()
	address, local := site(t, bakery)
	c, api := start(t, nil, local...)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	for _, pid := range childProcesses(t, c.Process.Pid) {
		id, _ := strconv.Atoi(pid)
		syscall.Kill(id, syscall.SIGKILL)
	}
	resp, err := http.Post(api+"/v1/scrape", "application/json", strings.NewReader(`{"url":"`+address+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if body, _ := io.ReadAll(resp.Body); !strings.Contains(string(body), "We bake bread") {
		t.Errorf("got %s", body)
	}
}

func TestMCPCommand(t *testing.T) {
	address, local := site(t, bakery)
	c := program(t.Context(), nil, append([]string{"mcp"}, local...)...)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), &mcp.CommandTransport{Command: c}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	r, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "scrape", Arguments: map[string]any{"url": address}})
	if err != nil || r.IsError || !strings.Contains(r.Content[0].(*mcp.TextContent).Text, "# Bakery") {
		t.Errorf("got %+v, %v", r, err)
	}
}

func TestDoctor(t *testing.T) {
	out, errOut, code := scrapeCLI(t, []string{"SCRAPE_CHROMIUM_PATH=/no/such/browser", "SCRAPE_PROXY_URL=http://u:s3cret@p.example", "ANTHROPIC_API_KEY=s3cret"}, "", "doctor")
	if code != 1 || !strings.Contains(out, "chromium   FAILED") || strings.Contains(out+errOut, "s3cret") {
		t.Errorf("exit %d, %s%s", code, out, errOut)
	}
}

func TestNoFramesFlag(t *testing.T) {
	address, local := site(t, `<p>We bake bread.</p><iframe srcdoc="<p>Book a table.</p>"></iframe>`)
	if out, errOut, _ := scrapeCLI(t, nil, "", append([]string{"fetch", address}, local...)...); !strings.Contains(out, "Book a table.") {
		t.Errorf("got %s%s", out, errOut)
	}
	if out, errOut, _ := scrapeCLI(t, nil, "", append([]string{"fetch", address, "--no-frames"}, local...)...); out != "We bake bread.\n" {
		t.Errorf("got %s%s", out, errOut)
	}
}
