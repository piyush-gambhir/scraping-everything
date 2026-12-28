// Package pace keeps us from hurrying one site: a few reads at a time, with a gap between them.
package pace

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

const (
	// maxPause is the longest that one answer can stop others from reading a host. The answer may have
	// been about something that only its own caller did.
	maxPause = 5 * time.Minute
	// maxHosts is how many hosts are remembered that nobody is reading.
	maxHosts = 10_000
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
	// sweepAt is how many hosts there are when it is time to forget some.
	sweepAt int
}

// Lane says who is reading and which way. A pause holds for one lane.
type Lane struct {
	// Caller is the one who reads. In a pause it is nil if everyone has to keep to it.
	Caller any
	// Proxied reads come from other addresses, so the site knows them as somebody else.
	Proxied bool
}

type host struct {
	slots *places.Places
	// turn belongs to the one that reads next. Whoever gives up only passes it on.
	turn  chan struct{}
	users int
	next  time.Time
	// paused is until when the site wants no reads at all.
	paused map[Lane]time.Time
}

// Later says that a site wants no read before some time has passed.
type Later struct{ In time.Duration }

func (l *Later) Error() string {
	return "the site wants no read before " + l.In.String() + " have passed"
}

// Turn is the right to read a host now.
type Turn struct {
	pacer        *Pacer
	name         string
	host         *host
	slot         *places.Place
	before, next time.Time
}

// Done is for when the read is over.
func (t *Turn) Done() {
	t.slot.Leave()
	t.pacer.leave(t.name, t.host)
}

// GiveBack is Done for a read that never started, so that the next one need not keep its distance.
func (t *Turn) GiveBack() {
	t.pacer.mu.Lock()
	if t.host.next.Equal(t.next) {
		t.host.next = t.before
	}
	t.pacer.mu.Unlock()
	t.Done()
}

// Wait blocks until a read of the host may start. The error is a *Later when that is too far away for
// us or for the context.
func (p *Pacer) Wait(ctx context.Context, name string, lane Lane, crawlDelay time.Duration) (*Turn, error) {
	name = strings.ToLower(name)
	h := p.enter(name)
	for {
		// Others may read during a pause that is not theirs, so nobody holds a place while it lasts.
		if err := p.sleep(ctx, p.Paused(name, lane)); err != nil {
			p.leave(name, h)
			return nil, err
		}
		slot, err := h.slots.Enter(ctx, lane.Caller, 1)
		if err != nil {
			p.leave(name, h)
			return nil, err
		}
		t := &Turn{pacer: p, name: name, host: h, slot: slot}
		ok, err := p.take(ctx, t, lane, max(p.Gap, crawlDelay))
		if ok {
			return t, nil
		}
		slot.Leave()
		if err != nil {
			p.leave(name, h)
			return nil, err
		}
	}
}

// take waits until enough time has passed since the last read. It is not ok if there is a pause then.
func (p *Pacer) take(ctx context.Context, t *Turn, lane Lane, gap time.Duration) (ok bool, err error) {
	select {
	case t.host.turn <- struct{}{}:
		defer func() { <-t.host.turn }()
	case <-ctx.Done():
		return false, ctx.Err()
	}
	for {
		p.mu.Lock()
		now := time.Now()
		left, paused := t.host.next.Sub(now), t.host.pause(lane, now)
		if left <= 0 && paused <= 0 {
			t.before, t.next = t.host.next, now.Add(gap)
			t.host.next = t.next
		}
		p.mu.Unlock()
		if paused > 0 {
			return false, nil
		}
		if left <= 0 {
			return true, nil
		}
		if err := p.sleep(ctx, left); err != nil {
			return false, err
		}
	}
}

func (p *Pacer) sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	if deadline, ok := ctx.Deadline(); d > p.MaxWait || ok && time.Now().Add(d).After(deadline) {
		return &Later{In: d}
	}
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Pause stops the reads of a host in one lane for some time, though not for longer than a few minutes.
// A shorter pause does not end a longer one.
func (p *Pacer) Pause(name string, lane Lane, d time.Duration) {
	name = strings.ToLower(name)
	h := p.enter(name)
	p.mu.Lock()
	now := time.Now()
	for l, until := range h.paused {
		if until.Before(now) {
			delete(h.paused, l)
		}
	}
	if until := now.Add(min(d, maxPause)); until.After(h.paused[lane]) {
		if h.paused == nil {
			h.paused = map[Lane]time.Time{}
		}
		h.paused[lane] = until
	}
	p.mu.Unlock()
	p.leave(name, h)
}

// Paused is how much longer a host is paused for a lane.
func (p *Pacer) Paused(name string, lane Lane) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.hosts[strings.ToLower(name)]
	if h == nil {
		return 0
	}
	return max(0, h.pause(lane, time.Now()))
}

func (h *host) pause(lane Lane, now time.Time) time.Duration {
	return max(h.paused[lane].Sub(now), h.paused[Lane{Proxied: lane.Proxied}].Sub(now))
}

func (h *host) idle(now time.Time) bool {
	for _, until := range h.paused {
		if until.After(now) {
			return false
		}
	}
	return h.next.Before(now)
}

func (p *Pacer) enter(name string) *host {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hosts == nil {
		p.hosts = map[string]*host{}
	}
	h := p.hosts[name]
	if h == nil {
		h = &host{slots: places.NewGreedy(int64(max(1, p.PerHost))), turn: make(chan struct{}, 1)}
		p.hosts[name] = h
	}
	h.users++
	return h
}

// leave forgets hosts that nobody is reading and that need no more waiting, and others if there are
// too many.
func (p *Pacer) leave(name string, h *host) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h.users--
	if len(p.hosts) < max(1000, p.sweepAt) {
		return
	}
	now := time.Now()
	for n, other := range p.hosts {
		if other.users == 0 && other.idle(now) {
			delete(p.hosts, n)
		}
	}
	for n, other := range p.hosts {
		if len(p.hosts) <= maxHosts {
			break
		}
		if other.users == 0 {
			delete(p.hosts, n)
		}
	}
	// Looking at every host takes a while, so there must be many new ones before the next time.
	p.sweepAt = 2 * len(p.hosts)
}
