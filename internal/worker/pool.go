package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

const (
	startTimeout = 10 * time.Second
	// ordinary is what a worker takes for nearly every page. Such a page waits for no other, and its worker is used
	// again. One that took more keeps the memory, so it is ended.
	ordinary = 64 << 20
	// pdfMemory is what one takes for a PDF file, whatever its length says. Loading the parser takes 390 MB for a
	// second, and the longest files that we read take as much.
	pdfMemory = 448 << 20
)

// need is about how much memory the work on a page takes: some for the program, and then nearly all of it
// for the parts of the page and less for its length. It was measured with pages of links, tables, prose and
// scripts, and with real ones, and is meant to be too much rather than too little.
func (job *Job) need(source string) int64 {
	if job.PDF {
		return pdfMemory
	}
	return min(24<<20+1536*int64(strings.Count(source, "<"))+24*int64(len(source)), maxMemory)
}

// Pool runs workers. There is always one waiting, because starting one takes longer than most pages.
type Pool struct {
	command []string
	memory  *places.Places // what the pages that are more than ordinary may take together
	keep    int
	ctx     context.Context
	stop    context.CancelFunc
	starts  sync.WaitGroup

	mu       sync.Mutex
	idle     []*process
	starting bool
	// readers wait as well, but only for PDF files. They have the parser loaded, which takes a second and stays
	// in their memory. keepReaders is how many of them may wait.
	readers     []*process
	keepReaders int
}

// NewPool makes a pool of processes that run the command, and starts the first. It keeps some for
// the next page. Those that work on more than ordinary pages take about so much memory together, or what a
// single page may take if that is more.
// Without a command the work is done in this process, where nothing can stop it.
func NewPool(command []string, keep int, memory int64) (*Pool, error) {
	memory = max(memory, maxMemory)
	p := &Pool{command: command, keep: max(1, keep), memory: places.New(memory)}
	// It takes at least so many reads to use up the memory. Those are not at work on ordinary pages then, so there is
	// room for as many that wait.
	p.keepReaders = int((memory + maxMemory - 1) / maxMemory)
	p.ctx, p.stop = context.WithCancel(context.Background())
	if len(command) > 0 {
		if _, err := exec.LookPath(command[0]); err != nil {
			return nil, fmt.Errorf("the page worker cannot be run: %w", err)
		}
		p.startSpare()
	}
	return p, nil
}

// Close ends every worker. Running jobs fail.
func (p *Pool) Close() {
	p.stop()
	p.starts.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, w := range slices.Concat(p.idle, p.readers) {
		w.kill()
	}
	p.idle, p.readers = nil, nil
}

// Do does the job on a page, and stops when the context ends. who shares the memory with others.
func (p *Pool) Do(ctx context.Context, who any, job *Job, source string) (*Answer, error) {
	n := job.need(source)
	if n > ordinary {
		share, err := p.memory.Enter(ctx, who, n)
		if err != nil {
			return nil, err
		}
		defer share.Leave()
	}
	if len(p.command) == 0 {
		return work(job, source).check()
	}
	job.Time = time.Hour
	if deadline, ok := ctx.Deadline(); ok {
		job.Time = time.Until(deadline)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(p.ctx, cancel)()

	w, used, err := p.take(ctx, job.PDF)
	if err != nil {
		return nil, err
	}
	answer, err := w.do(ctx, job, source)
	if err != nil && (used || errors.Is(err, errKilled)) && ctx.Err() == nil {
		// It may have died while it waited, or because the machine had no memory left, which is not this page's fault.
		if w, err = p.start(ctx); err == nil {
			answer, err = w.do(ctx, job, source)
		}
	}
	if err != nil {
		return nil, err
	}
	p.release(w, job.PDF || n <= ordinary)
	return answer.check()
}

func (a *Answer) check() (*Answer, error) {
	if a.Panic != "" {
		return nil, errors.New(a.Panic)
	}
	return a, nil
}

func (p *Pool) take(ctx context.Context, pdf bool) (w *process, used bool, err error) {
	p.mu.Lock()
	if n := len(p.readers); pdf && n > 0 {
		w, p.readers = p.readers[n-1], p.readers[:n-1]
	} else if n := len(p.idle); n > 0 {
		w, p.idle = p.idle[n-1], p.idle[:n-1]
	}
	empty := len(p.idle) == 0
	p.mu.Unlock()
	if empty {
		p.startSpare()
	}
	if w != nil {
		return w, true, nil
	}
	w, err = p.start(ctx)
	return w, false, err
}

func (p *Pool) release(w *process, reuse bool) {
	p.mu.Lock()
	list, keep := &p.idle, p.keep
	if w.reader {
		list, keep = &p.readers, p.keepReaders
	}
	reuse = reuse && len(*list) < keep && p.ctx.Err() == nil
	if reuse {
		*list = append(*list, w)
	}
	p.mu.Unlock()
	if !reuse {
		w.kill()
	}
}

func (p *Pool) startSpare() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.starting || p.ctx.Err() != nil {
		return
	}
	p.starting = true
	p.starts.Go(func() {
		w, err := p.start(p.ctx)
		p.mu.Lock()
		p.starting = false
		p.mu.Unlock()
		if err == nil {
			p.release(w, true)
		}
	})
}

// process is a running worker.
type process struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    io.ReadCloser
	stderr *head
	end    sync.Once
	reader bool // it has the parser for PDF files loaded
}

func (p *Pool) start(ctx context.Context) (*process, error) {
	w := &process{cmd: exec.Command(p.command[0], p.command[1:]...), stderr: &head{}}
	// The worker reads pages from strangers, so it gets none of our environment. Two threads are
	// enough for one page and its garbage.
	w.cmd.Env = []string{"GOMAXPROCS=2", "GOTRACEBACK=none"}
	w.cmd.Dir = os.TempDir()
	w.cmd.Stderr = w.stderr
	w.cmd.WaitDelay = time.Second
	// A Ctrl-C in the terminal is for us. We decide what happens to the worker.
	w.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var err error
	if w.in, err = w.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if w.out, err = w.cmd.StdoutPipe(); err != nil {
		return nil, err
	}
	if err := w.cmd.Start(); err != nil {
		return nil, fmt.Errorf("the page worker did not start: %w", err)
	}
	limited, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	stop := context.AfterFunc(limited, w.kill)
	said := make([]byte, len(hello))
	_, err = io.ReadFull(w.out, said)
	if !stop() && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || string(said) != hello {
		w.kill()
		return nil, fmt.Errorf("%s is not a page worker of this version: %s", p.command[0], w.stderr.line())
	}
	return w, nil
}

// do gives the worker one job. After an error the worker is gone.
func (w *process) do(ctx context.Context, job *Job, source string) (*Answer, error) {
	stop := context.AfterFunc(ctx, w.kill)
	w.reader = w.reader || job.PDF
	answer, limit := &Answer{}, int64(maxAnswer)
	if job.MaxAnswer > 0 {
		limit = int64(job.MaxAnswer) + 64<<10 // for the names around the content
	}
	err := send(w.in, job, source)
	if err == nil {
		_, err = receive(w.out, answer, limit)
	}
	if !stop() {
		w.kill() // wait until it is gone
		return nil, ctx.Err()
	}
	if err == nil {
		return answer, nil
	}
	w.kill()
	switch {
	case errors.Is(err, errTooLong):
		return nil, fault.New(fault.TooLarge, "the page's content is longer than we take on")
	case w.cmd.ProcessState.ExitCode() == memoryExit, strings.Contains(w.stderr.String(), "out of memory"):
		return nil, fault.New(fault.TooLarge, "the page needs more memory than one page may take")
	}
	if s, ok := w.cmd.ProcessState.Sys().(syscall.WaitStatus); ok && s.Signaled() && s.Signal() == syscall.SIGKILL {
		return nil, fmt.Errorf("%w: %w", errKilled, err)
	}
	return nil, fmt.Errorf("the page worker stopped: %w, %v: %s", err, w.cmd.ProcessState, w.stderr.line())
}

var errKilled = errors.New("the page worker was killed")

// kill ends the process, if it has not ended by itself, and waits for that.
func (w *process) kill() {
	w.end.Do(func() {
		// If it ended by itself, its own exit code is what Wait reports.
		w.in.Close()
		w.cmd.Process.Kill()
		w.cmd.Wait()
	})
}

// head keeps the start of what a worker prints, where Go says what went wrong.
type head struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (h *head) Write(b []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.buf.Write(b[:min(len(b), max(0, 1000-h.buf.Len()))])
	return len(b), nil
}

func (h *head) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.TrimSpace(h.buf.String())
}

// line is the first line, which says what happened. The rest is a stack.
func (h *head) line() string {
	first, _, _ := strings.Cut(h.String(), "\n")
	return first
}

func unmarshal(raw []byte, value any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(value)
}
