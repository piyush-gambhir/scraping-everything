package browser

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

const (
	pagesPerProcess = 50
	idleTime        = time.Minute
	// pageTime is how long one page may keep a browser from the others. It gets longTime when the caller asks
	// for something that takes time.
	pageTime = 20 * time.Second
	longTime = 30 * time.Second
)

// Pool runs browsers. Each one opens a single page at a time, so a page that hangs can be killed
// without hurting another.
type Pool struct {
	proxy     *egress.Proxy
	userAgent string
	slots     *places.Places
	pageTime  time.Duration
	ctx       context.Context
	stop      context.CancelFunc

	mu     sync.Mutex
	idle   []*process
	closed bool
}

// NewPool makes a pool that runs at most size browsers at once. None is started yet. It clears away
// the files of earlier processes that were killed.
func NewPool(size int, userAgent string) (*Pool, error) {
	removeStaleFolders()
	proxy, err := egress.Listen()
	if err != nil {
		return nil, err
	}
	p := &Pool{proxy: proxy, userAgent: userAgent, slots: places.New(int64(size)), pageTime: pageTime}
	p.ctx, p.stop = context.WithCancel(context.Background())
	return p, nil
}

// Close cancels running reads and ends every browser.
func (p *Pool) Close() {
	p.mu.Lock()
	idle, closed := p.idle, p.closed
	p.idle, p.closed = nil, true
	p.mu.Unlock()
	if closed {
		return
	}
	for _, b := range idle {
		b.idle.Stop()
		b.kill()
	}
	p.stop()
	p.proxy.Close()
	// Running reads give their slot back when they have cleaned up.
	for i := range p.slots.Size() {
		p.slots.Enter(context.Background(), i, 1)
	}
}

func (p *Pool) acquire(ctx context.Context, e *Engine, caller any) (*process, error) {
	slot, err := p.slots.Enter(ctx, caller, 1)
	if err != nil {
		return nil, err
	}
	b, err := p.take(ctx, e)
	if err != nil {
		slot.Leave()
		return nil, err
	}
	b.slot = slot
	return b, nil
}

func (p *Pool) take(ctx context.Context, e *Engine) (*process, error) {
	var extra *process
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, fault.New(fault.Cancelled, "the engine is shutting down")
	}
	for i := len(p.idle) - 1; i >= 0; i-- {
		if b := p.idle[i]; b.engine == e && b.idle.Stop() {
			p.idle = slices.Delete(p.idle, i, i+1)
			p.mu.Unlock()
			if b.alive() {
				return b, nil
			}
			b.kill()
			return launch(ctx, e, p.proxy.Addr(), p.userAgent)
		}
	}
	// An idle browser of the other kind makes room for this one.
	if len(p.idle) > 0 && int64(len(p.idle))+p.slots.Used() > p.slots.Size() && p.idle[0].idle.Stop() {
		extra = p.idle[0]
		p.idle = p.idle[1:]
	}
	p.mu.Unlock()
	if extra != nil {
		extra.kill()
	}
	return launch(ctx, e, p.proxy.Addr(), p.userAgent)
}

// release takes a browser back. One that is worn out or broken is ended.
func (p *Pool) release(b *process, healthy bool) {
	slot := b.slot
	b.slot = nil
	defer slot.Leave()
	b.pages++
	p.mu.Lock()
	keep := healthy && b.alive() && b.pages < pagesPerProcess && !p.closed
	if keep {
		p.idle = append(p.idle, b)
		b.idle = time.AfterFunc(idleTime, func() { p.expire(b) })
	}
	p.mu.Unlock()
	if !keep {
		b.kill()
	}
}

func (p *Pool) expire(b *process) {
	p.mu.Lock()
	i := slices.Index(p.idle, b)
	if i >= 0 {
		p.idle = slices.Delete(p.idle, i, i+1)
	}
	p.mu.Unlock()
	if i >= 0 {
		b.kill()
	}
}
