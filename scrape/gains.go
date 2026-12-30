package scrape

import (
	"context"
	"sync"
)

// maxInVain is how many pages of a host in a row may gain nothing from a browser before no more are opened for empty places.
const maxInVain = 3

// gains remembers for each host of a crawl or a batch whether browsers bring anything for pages with empty places. All pages of
// a site often have the same one. A nil gains allows everything.
type gains struct {
	mu    sync.Mutex
	hosts map[string]*tries
}

type tries struct {
	vain    int // in a row
	open    int
	worth   bool          // one has gained something
	changed chan struct{} // closed when one is done
}

func (g *gains) of(host string) *tries {
	if g.hosts == nil {
		g.hosts = map[string]*tries{}
	}
	t := g.hosts[host]
	if t == nil {
		t = &tries{changed: make(chan struct{})}
		g.hosts[host] = t
	}
	return t
}

// start reports whether a browser may be opened. As long as none has gained anything, only so many are open at once as may do so
// in vain, and the others wait for them.
func (g *gains) start(ctx context.Context, host string) bool {
	if g == nil {
		return true
	}
	for {
		g.mu.Lock()
		t := g.of(host)
		changed := t.changed
		switch {
		case t.vain >= maxInVain:
			g.mu.Unlock()
			return false
		case t.worth || t.vain+t.open < maxInVain:
			t.open++
			g.mu.Unlock()
			return true
		}
		g.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
			return false
		}
	}
}

func (g *gains) done(host string, gained bool) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	t := g.of(host)
	t.open--
	if gained {
		t.vain, t.worth = 0, true
	} else {
		t.vain++
	}
	close(t.changed)
	t.changed = make(chan struct{})
}
