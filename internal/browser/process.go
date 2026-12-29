// Package browser opens pages in Chromium or Blood Browser. Both are driven the same way, and both
// can only reach the network through the egress proxy.
package browser

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

const launchTimeout = 20 * time.Second

// Engine is an installed browser.
type Engine struct {
	Name string
	Path string
	// Args are added to the ones that every browser gets.
	Args []string
	// proxyName stands for 127.0.0.1 in the address of the proxy, if it is set.
	proxyName string
}

// Blood describes Blood Browser. It refuses flags that it does not know.
func Blood(path string) *Engine { return &Engine{Name: "blood", Path: path} }

// Chromium describes Chromium, Chrome or the headless shell.
func Chromium(path string, noSandbox bool) *Engine {
	args := []string{
		"--headless",
		// With these, nothing leaves except through the proxy: no QUIC, no WebRTC over UDP, no DNS.
		"--disable-quic",
		// The headless shell knows the first of these two, and the full browser the second.
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--webrtc-ip-handling-policy=disable_non_proxied_udp",
		// Only the proxy has a name that leads somewhere. Loopback itself leads nowhere either.
		"--host-resolver-rules=MAP " + proxyName + " 127.0.0.1 , MAP * ~NOTFOUND",
		"--block-new-web-contents",
		// Chromium's own traffic, which no page asked for.
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-domain-reliability",
		"--disable-sync",
		"--disable-features=Translate,OptimizationHints,MediaRouter,DialMediaRouteProvider,AutofillServerCommunication",
		"--no-pings",
		"--metrics-recording-only",
		// Containers have a small /dev/shm and no keychain.
		"--disable-dev-shm-usage",
		"--password-store=basic",
		"--use-mock-keychain",
		"--disable-breakpad",
		"--disable-extensions",
		"--disable-gpu",
		"--hide-scrollbars",
		"--mute-audio",
		"--no-first-run",
		"--no-default-browser-check",
	}
	if noSandbox {
		args = append(args, "--no-sandbox")
	}
	return &Engine{Name: "chromium", Path: path, Args: args, proxyName: proxyName}
}

// proxyName is what Chromium calls our proxy. It is not a name that a site can have.
const proxyName = "egress.scrape.invalid"

// process is a running browser.
type process struct {
	engine *Engine
	pipe   *pipe
	cmd    *exec.Cmd
	dir    string
	owner  *os.File // says that dir is in use
	stderr *tail
	exited chan struct{}
	pages  int
	slot   *places.Place // while it reads a page
	idle   *time.Timer
}

func launch(ctx context.Context, e *Engine, proxyAddr, userAgent string) (*process, error) {
	if e.Path == "" {
		return nil, fault.New(fault.BrowserUnavailable, "%s is not installed", e.Name)
	}
	dir, owner, err := makeFolder(e.Name)
	if err != nil {
		return nil, fault.Wrap(err, fault.BrowserUnavailable, "there is no place for temporary files")
	}
	p := &process{engine: e, dir: dir, owner: owner, stderr: &tail{}, exited: make(chan struct{})}
	if err := p.start(proxyAddr, userAgent); err != nil {
		p.removeFolder()
		return nil, fault.Wrap(err, fault.BrowserUnavailable, "%s could not be started", e.Name)
	}
	ctx, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	if err := p.pipe.call(ctx, "", "Browser.getVersion", struct{}{}, nil); err != nil {
		p.kill()
		return nil, p.startError(err)
	}
	return p, nil
}

func (p *process) start(proxyAddr, userAgent string) error {
	theirIn, ourOut, err := os.Pipe()
	if err != nil {
		return err
	}
	defer theirIn.Close()
	ourIn, theirOut, err := os.Pipe()
	if err != nil {
		ourOut.Close()
		return err
	}
	defer theirOut.Close()

	if p.engine.proxyName != "" {
		proxyAddr = strings.Replace(proxyAddr, "127.0.0.1", p.engine.proxyName, 1)
	}
	args := append([]string{
		"--remote-debugging-pipe",
		"--no-startup-window",
		"--user-data-dir=" + p.dir,
		"--user-agent=" + userAgent,
		"--proxy-server=http://" + proxyAddr,
		// Without this, browsers connect to loopback addresses directly.
		"--proxy-bypass-list=<-loopback>",
	}, p.engine.Args...)
	p.cmd = exec.Command(p.engine.Path, args...)
	// The browser gets none of our environment, because that holds keys and passwords.
	p.cmd.Env = []string{
		"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=en_US.UTF-8", "TZ=UTC",
		"HOME=" + p.dir, "TMPDIR=" + p.dir, "XDG_CONFIG_HOME=" + p.dir, "XDG_CACHE_HOME=" + p.dir,
	}
	p.cmd.Dir = p.dir
	p.cmd.Stderr = p.stderr
	p.cmd.ExtraFiles = []*os.File{theirIn, theirOut} // file descriptors 3 and 4
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Children may hold stderr open after the browser itself is gone.
	p.cmd.WaitDelay = time.Second
	if err := p.cmd.Start(); err != nil {
		ourIn.Close()
		ourOut.Close()
		return err
	}
	p.pipe = newPipe(ourIn, ourOut)
	go func() {
		p.cmd.Wait()
		p.pipe.close()
		ourIn.Close()
		ourOut.Close()
		close(p.exited)
	}()
	return nil
}

func (p *process) startError(err error) error {
	log := p.stderr.String()
	switch {
	case strings.Contains(log, "No usable sandbox") || strings.Contains(log, "without --no-sandbox") ||
		strings.Contains(log, "Failed to move to new namespace") || strings.Contains(log, "credentials.cc"):
		return fault.Wrap(err, fault.BrowserUnavailable, "Chromium's sandbox cannot start here. SECURITY.md explains what the container must allow")
	case errors.Is(err, context.Canceled):
		return err
	}
	return fault.Wrap(err, fault.BrowserUnavailable, "%s did not start", p.engine.Name)
}

// kill ends the browser and all its children, and removes its files.
func (p *process) kill() {
	syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
	<-p.exited
	p.removeFolder()
}

func (p *process) removeFolder() {
	os.RemoveAll(p.dir)
	p.owner.Close()
}

func (p *process) alive() bool {
	select {
	case <-p.pipe.done:
		return false
	default:
		return true
	}
}

// tail keeps the end of what a browser prints.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if extra := len(t.buf) - 8<<10; extra > 0 {
		t.buf = bytes.Clone(t.buf[extra:])
	}
	return len(b), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
