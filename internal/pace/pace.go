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
	// MaxWait is the longest that a read waits for a site which asked for time. A longer wait is an
	// error, so that nobody reads faster than the site wants and nobody waits for hours.
	MaxWait time.Duration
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
	// paused is until when the site wants no reads at all.
	paused time.Time
}

// Later says that a site wants no read before some time has passed.
type Later struct{ In time.Duration }

func (l *Later) Error() string {
	return "the site wants no read before " + l.In.String() + " have passed"
}

// Wait blocks until a read of the host may start. The error is a *Later when that is too far away for
// us or for the context. A pause does not count with evenPaused. Call done when the read is over.
func (p *Pacer) Wait(ctx context.Context, name string, crawlDelay time.Duration, evenPaused bool) (done func(), err error) {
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
	if err := p.wait(ctx, h, max(p.Gap, crawlDelay), evenPaused); err != nil {
		done()
		return nil, err
	}
	return done, nil
}

func (p *Pacer) wait(ctx context.Context, h *host, gap time.Duration, evenPaused bool) error {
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
		if !evenPaused {
			left = max(left, h.paused.Sub(now))
		}
		if left <= 0 {
			h.next = now.Add(gap)
		}
		p.mu.Unlock()
		if left <= 0 {
			return nil
		}
		if deadline, ok := ctx.Deadline(); left > p.MaxWait || ok && now.Add(left).After(deadline) {
			return &Later{In: left}
		}
		select {
		case <-time.After(left):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Pause stops every read of a host for some time. A shorter pause does not end a longer one.
func (p *Pacer) Pause(name string, d time.Duration) {
	name = strings.ToLower(name)
	h := p.enter(name)
	p.mu.Lock()
	if until := time.Now().Add(d); until.After(h.paused) {
		h.paused = until
	}
	p.mu.Unlock()
	p.leave(name, h)
}

// Paused is how much longer a host is paused.
func (p *Pacer) Paused(name string) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.hosts[strings.ToLower(name)]
	if h == nil {
		return 0
	}
	return max(0, time.Until(h.paused))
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
		if other.users == 0 && other.next.Before(now) && other.paused.Before(now) {
			delete(p.hosts, n)
		}
	}
}
