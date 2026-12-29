// Package places shares what there is a limited amount of, such as reads at once or memory, so that
// nobody can take it all.
package places

import (
	"context"
	"slices"
	"sync"
)

// Places is an amount that callers take from and give back to. A caller is anything that can be
// compared: all reads of a batch come as one.
type Places struct {
	size int64
	// reserve is what the callers with many reads leave to the others, all together.
	reserve int64
	// greedy callers may take all there is. Others may never hold more than they leave free, unless it
	// is a single place. So one caller gets half, and there is always something left for the next.
	greedy bool

	mu      sync.Mutex
	used    int64
	callers map[any]*caller
	waiting []*Place
}

// Many is a caller with many reads, such as a batch. All of them together leave a quarter of the places to
// those with one, however many there are.
type Many struct{ Caller any }

type caller struct {
	held   int64
	places int // also those it waits for
}

// Place is what one caller holds or waits for.
type Place struct {
	of      *Places
	who     any
	caller  *caller
	many    bool
	amount  int64
	granted chan struct{}
}

// New makes an amount of which nobody can take everything.
func New(size int64) *Places {
	return &Places{size: size, reserve: (size + 2) / 4, callers: map[any]*caller{}}
}

// NewGreedy makes an amount of which one caller can take everything, for as long as nobody else waits.
func NewGreedy(size int64) *Places {
	return &Places{size: size, greedy: true, callers: map[any]*caller{}}
}

// Used is how much is taken.
func (p *Places) Used() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.used
}

// Size is how much there is.
func (p *Places) Size() int64 { return p.size }

// Ask gets in line for an amount. Whoever stops waiting has to Leave as well.
func (p *Places) Ask(who any, amount int64) *Place {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.callers[who]
	if c == nil {
		c = &caller{}
		p.callers[who] = c
	}
	c.places++
	_, many := who.(Many)
	place := &Place{of: p, who: who, caller: c, many: many, amount: amount, granted: make(chan struct{})}
	p.waiting = append(p.waiting, place)
	p.next()
	return place
}

// Enter waits for an amount. If the context is over, it takes only what is free now.
func (p *Places) Enter(ctx context.Context, who any, amount int64) (*Place, error) {
	place := p.Ask(who, amount)
	select {
	case <-place.granted:
		return place, nil
	default:
	}
	select {
	case <-place.granted:
		return place, nil
	case <-ctx.Done():
		place.Leave()
		return nil, ctx.Err()
	}
}

// may reports whether a caller may have an amount if there is enough. Whoever comes when nothing is taken
// may have any.
func (p *Places) may(w *Place) bool {
	if w.many && p.used > 0 && p.used+w.amount > p.size-p.reserve {
		return false // and nobody waits because of it
	}
	return p.greedy || w.caller.held == 0 || w.caller.held+w.amount <= p.size-p.used
}

func (p *Places) grant(w *Place) {
	p.used += w.amount
	w.caller.held += w.amount
	close(w.granted)
}

// next hands out what is free. Whoever holds least goes first, and then whoever came first. If there is not
// enough for that one, the others wait too, because somebody who wants much would never get it otherwise.
func (p *Places) next() {
	for p.used < p.size {
		best := -1
		for i, w := range p.waiting {
			if (best < 0 || w.caller.held < p.waiting[best].caller.held) && p.may(w) {
				if best = i; w.caller.held == 0 {
					break
				}
			}
		}
		if best < 0 || p.waiting[best].amount > p.size-p.used {
			return
		}
		p.grant(p.waiting[best])
		p.waiting = slices.Delete(p.waiting, best, best+1)
	}
}

// Granted is closed when the place is there.
func (w *Place) Granted() <-chan struct{} { return w.granted }

// Leave gives the place back, or stops waiting for it.
func (w *Place) Leave() {
	p := w.of
	p.mu.Lock()
	defer p.mu.Unlock()
	if w.caller.places--; w.caller.places == 0 {
		delete(p.callers, w.who)
	}
	select {
	case <-w.granted:
		p.used -= w.amount
		w.caller.held -= w.amount
		p.next()
	default:
		i := slices.Index(p.waiting, w)
		p.waiting = slices.Delete(p.waiting, i, i+1)
	}
}

// Shrink gives back all but an amount.
func (w *Place) Shrink(amount int64) {
	p := w.of
	p.mu.Lock()
	defer p.mu.Unlock()
	if less := w.amount - amount; less > 0 {
		w.amount = amount
		p.used -= less
		w.caller.held -= less
		p.next()
	}
}
