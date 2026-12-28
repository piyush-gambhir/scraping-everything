// Package pace keeps us from hurrying one site: a few reads at a time, with a gap between them.
package pace

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Pacer spaces out reads per host.
type Pacer struct {
	// Gap is the shortest time between the start of two reads of one host.
	Gap time.Duration
	// MaxGap caps what a site can ask for with Crawl-delay.
	MaxGap time.Duration
	// PerHost is how many reads of one host may run at once.
	PerHost int

	mu    sync.Mutex
	hosts map[string]*host
}

type host struct {
	slots chan struct{}
	users int
	next  time.Time
}

// Wait blocks until a read of the host may start. Call done when the read is over.
func (p *Pacer) Wait(ctx context.Context, name string, crawlDelay time.Duration) (done func(), err error) {
	name = strings.ToLower(name)
	h := p.enter(name)
	select {
	case h.slots <- struct{}{}:
	case <-ctx.Done():
		p.leave(name, h)
		return nil, ctx.Err()
	}
	done = func() {
		<-h.slots
		p.leave(name, h)
	}

	p.mu.Lock()
	start := time.Now()
	if h.next.After(start) {
		start = h.next
	}
	h.next = start.Add(max(p.Gap, min(crawlDelay, p.MaxGap)))
	p.mu.Unlock()

	wait := time.NewTimer(time.Until(start))
	defer wait.Stop()
	select {
	case <-wait.C:
		return done, nil
	case <-ctx.Done():
		done()
		return nil, ctx.Err()
	}
}

func (p *Pacer) enter(name string) *host {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hosts == nil {
		p.hosts = map[string]*host{}
	}
	h := p.hosts[name]
	if h == nil {
		h = &host{slots: make(chan struct{}, max(1, p.PerHost))}
		p.hosts[name] = h
	}
	h.users++
	return h
}

// leave forgets hosts that nobody is reading and that need no more waiting.
func (p *Pacer) leave(name string, h *host) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h.users--
	if len(p.hosts) < 1000 {
		return
	}
	now := time.Now()
	for n, other := range p.hosts {
		if other.users == 0 && other.next.Before(now) {
			delete(p.hosts, n)
		}
	}
}
