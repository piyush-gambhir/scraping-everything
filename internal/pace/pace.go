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
	// turn belongs to the one that reads next. Whoever gives up only passes it on.
	turn  chan struct{}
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
	if err := p.wait(ctx, h, max(p.Gap, min(crawlDelay, p.MaxGap))); err != nil {
		done()
		return nil, err
	}
	return done, nil
}

func (p *Pacer) wait(ctx context.Context, h *host, gap time.Duration) error {
	select {
	case h.turn <- struct{}{}:
		defer func() { <-h.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	for {
		p.mu.Lock()
		now := time.Now()
		left := h.next.Sub(now)
		if left <= 0 {
			h.next = now.Add(gap)
		}
		p.mu.Unlock()
		if left <= 0 {
			return nil
		}
		select {
		case <-time.After(left):
		case <-ctx.Done():
			return ctx.Err()
		}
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
		h = &host{slots: make(chan struct{}, max(1, p.PerHost)), turn: make(chan struct{}, 1)}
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
