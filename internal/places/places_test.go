package places

import (
	"context"
	"math/rand/v2"
	"sync"
	"testing"
	"time"
)

// free asks for a place that must be there at once, or must not.
func free(p *Places, who any, amount int64) (*Place, bool) {
	over, cancel := context.WithCancel(context.Background())
	cancel()
	place, err := p.Enter(over, who, amount)
	return place, err == nil
}

func TestSomethingIsLeftForTheNext(t *testing.T) {
	p := New(8)
	for i, want := range []int{4, 2, 1, 1, 0} {
		got := 0
		for range 10 {
			if _, ok := free(p, i, 1); ok {
				got++
			}
		}
		if got != want {
			t.Errorf("caller %d got %d places, want %d", i, got, want)
		}
	}
	if p.Used() != 8 || len(p.waiting) != 0 {
		t.Errorf("%d are used and %d wait", p.Used(), len(p.waiting))
	}
	for i := range 3 {
		if _, ok := free(New(1), i, 1); !ok {
			t.Error("the only place was refused")
		}
	}
	g := NewGreedy(2)
	free(g, "a", 1)
	if _, ok := free(g, "a", 1); !ok {
		t.Error("a greedy caller was refused")
	}
}

func TestManyLeaveSomeToOthers(t *testing.T) {
	for _, tc := range []struct{ size, many int }{{1, 1}, {2, 1}, {4, 3}, {8, 6}} {
		p, got := New(int64(tc.size)), 0
		for i := range 40 {
			if place, ok := free(p, Many{i % 10}, 1); ok {
				defer place.Leave()
				got++
			}
		}
		if got != tc.many {
			t.Errorf("ten batches got %d of %d places, want %d", got, tc.size, tc.many)
		}
		if _, ok := free(p, "one", 1); !ok && tc.size > 1 {
			t.Errorf("a single read found none of %d", tc.size)
		}
	}
}

func TestMuchIsNotOvertaken(t *testing.T) {
	p := New(100)
	small, _ := free(p, "a", 50)
	much := p.Ask("b", 80)
	if _, ok := free(p, "c", 10); ok {
		t.Error("somebody who came later was served first")
	}
	small.Leave()
	<-much.Granted()
	batch := p.Ask(Many{"d"}, 90)
	defer batch.Leave()
	if _, ok := free(p, "c", 10); !ok {
		t.Error("a single read waited for a batch")
	}
}

func TestWhoHoldsLeastGoesFirst(t *testing.T) {
	p := NewGreedy(2)
	first, second := p.Ask("a", 1), p.Ask("a", 1)
	third, other := p.Ask("a", 1), p.Ask("b", 1)
	gave := func(w *Place) bool {
		select {
		case <-w.Granted():
			return true
		default:
			return false
		}
	}
	if !gave(first) || !gave(second) || gave(third) || gave(other) {
		t.Fatal("the first two places went elsewhere")
	}
	first.Leave()
	if gave(third) || !gave(other) {
		t.Error("the caller with a place was served before the one without")
	}
	second.Leave()
	if !gave(third) {
		t.Error("nobody got the free place")
	}
}

func TestAmounts(t *testing.T) {
	p := New(100)
	big, ok := free(p, "a", 100)
	if !ok {
		t.Fatal("all of it was refused, and nobody has any")
	}
	waits := p.Ask("b", 60)
	big.Shrink(50)
	if _, ok := free(p, "a", 1); ok {
		t.Error("a caller got more than it leaves free")
	}
	big.Shrink(40)
	<-waits.Granted()
	if big.Leave(); p.Used() != 60 {
		t.Errorf("%d are used", p.Used())
	}
	if waits.Leave(); p.Used() != 0 || len(p.callers) != 0 {
		t.Errorf("%d are used by %d callers", p.Used(), len(p.callers))
	}
}

// TestNothingGetsLost lets many callers come and go, and give up while they wait.
func TestNothingGetsLost(t *testing.T) {
	p := New(10)
	var all sync.WaitGroup
	for i := range 400 {
		all.Go(func() {
			ctx, cancel := context.WithTimeout(t.Context(), time.Duration(rand.IntN(20))*time.Millisecond)
			defer cancel()
			if place, err := p.Enter(ctx, i%7, 1+rand.Int64N(4)); err == nil {
				if p.Used() > 10 {
					t.Error("more is used than there is")
				}
				time.Sleep(time.Millisecond)
				place.Leave()
			}
		})
	}
	all.Wait()
	if p.Used() != 0 || len(p.waiting) != 0 || len(p.callers) != 0 {
		t.Errorf("%d are used, %d wait, %d callers", p.Used(), len(p.waiting), len(p.callers))
	}
}

func TestCancelHead(t *testing.T) {
	p := New(100)
	defer p.Ask("a", 50).Leave()
	b := p.Ask("b", 80)
	c := p.Ask("c", 10)
	defer c.Leave()
	b.Leave()
	select {
	case <-c.Granted():
	default:
		t.Error("small request still waiting")
	}
}
