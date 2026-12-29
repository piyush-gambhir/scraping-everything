package pace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestGapAndCrawlDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{Gap: time.Second, MaxWait: 30 * time.Second, PerHost: 10}
		start := time.Now()
		var at []time.Duration
		for _, delay := range []time.Duration{0, 0, 20 * time.Second, 20 * time.Second, 0} {
			turn, err := p.Wait(t.Context(), "a.example", Lane{}, delay)
			if err != nil {
				t.Fatal(err)
			}
			at = append(at, time.Since(start)/time.Second)
			turn.Done()
		}
		if want := []time.Duration{0, 1, 2, 22, 42}; !slices.Equal(at, want) {
			t.Errorf("reads started after %d seconds, want %d", at, want)
		}
		before := time.Now()
		turn, _ := p.Wait(t.Context(), "b.example", Lane{}, 0)
		turn.Done()
		if time.Since(before) != 0 {
			t.Error("one host held up another")
		}
	})
}

func TestTooLongToWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{MaxWait: 30 * time.Second, PerHost: 1}
		start := time.Now()
		read := func(ctx context.Context) error {
			turn, err := p.Wait(ctx, "a.example", Lane{}, time.Minute)
			if err == nil {
				turn.Done()
			}
			return err
		}
		if err := read(t.Context()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Second)
		if later, ok := errors.AsType[*Later](read(t.Context())); !ok || later.In != 40*time.Second || time.Since(start) != 20*time.Second {
			t.Errorf("got %+v after %v", later, time.Since(start))
		}
		time.Sleep(20 * time.Second)
		if err := read(t.Context()); err != nil || time.Since(start) != time.Minute {
			t.Errorf("got %v after %v", err, time.Since(start))
		}

		// Whoever has less time than that hears it at once.
		time.Sleep(40 * time.Second)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if later, ok := errors.AsType[*Later](read(ctx)); !ok || later.In != 20*time.Second {
			t.Errorf("got %+v", later)
		}
	})
}

func TestPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{MaxWait: 30 * time.Second, PerHost: 10}
		start := time.Now()
		p.Pause("A.example", Lane{}, 5*time.Second)
		p.Pause("a.example", Lane{}, 5*time.Second) // two answers to two reads are one wish
		p.Pause("a.example", Lane{}, 2*time.Second)
		if p.Paused("a.example", Lane{}) != 5*time.Second || p.Paused("b.example", Lane{}) != 0 {
			t.Errorf("paused for %v and %v", p.Paused("a.example", Lane{}), p.Paused("b.example", Lane{}))
		}
		var all sync.WaitGroup
		for range 3 {
			all.Go(func() {
				if _, err := p.Wait(t.Context(), "a.example", Lane{}, 0); err != nil || time.Since(start) != 5*time.Second {
					t.Errorf("a read started after %v, %v", time.Since(start), err)
				}
			})
		}
		// One that is already waiting hears about a longer pause.
		all.Go(func() {
			p.Wait(t.Context(), "c.example", Lane{}, 10*time.Second)
			go func() { time.Sleep(time.Second); p.Pause("c.example", Lane{}, 20*time.Second) }()
			if _, err := p.Wait(t.Context(), "c.example", Lane{}, 0); err != nil || time.Since(start) != 21*time.Second {
				t.Errorf("a read started after %v, %v", time.Since(start), err)
			}
		})
		all.Wait()
	})
}

func TestPerHostAndCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{PerHost: 1}
		turn, _ := p.Wait(t.Context(), "A.example", Lane{}, 0)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := p.Wait(ctx, "a.example", Lane{}, 0); err == nil {
			t.Error("two reads of one host ran at once")
		}
		turn.Done()
		if _, err := p.Wait(t.Context(), "a.example", Lane{}, 0); err != nil {
			t.Error(err)
		}
	})
}

func TestCancelledWaitsLeaveNoGap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{Gap: 10 * time.Second, MaxWait: 30 * time.Second, PerHost: 2}
		turn, _ := p.Wait(t.Context(), "a.example", Lane{}, 0)
		turn.Done()
		start := time.Now()
		var all sync.WaitGroup
		for range 30 {
			all.Go(func() {
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				if _, err := p.Wait(ctx, "a.example", Lane{}, 0); err == nil {
					t.Error("a read started too early")
				}
			})
		}
		all.Wait()
		if _, err := p.Wait(t.Context(), "a.example", Lane{}, 0); err != nil || time.Since(start) != 10*time.Second {
			t.Errorf("the next read started after %v, %v", time.Since(start), err)
		}
	})
}

// TestPausesOfOthers looks at who has to keep to a pause.
func TestPausesOfOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{Gap: time.Second, MaxWait: 30 * time.Second, PerHost: 2}
		p.Pause("a.example", Lane{Caller: "batch"}, 20*time.Second)
		p.Pause("a.example", Lane{Proxied: true}, 24*time.Hour)
		start := time.Now()
		var all sync.WaitGroup
		// All that wait for the end of a pause may not take the places of those who need not.
		for range 5 {
			all.Go(func() {
				turn, err := p.Wait(t.Context(), "a.example", Lane{Caller: "batch"}, 0)
				if err != nil || time.Since(start) < 20*time.Second {
					t.Errorf("a read started after %v, %v", time.Since(start), err)
				}
				turn.Done()
			})
		}
		synctest.Wait()
		if turn, err := p.Wait(t.Context(), "a.example", Lane{Caller: "other"}, 0); err != nil || time.Since(start) != 0 {
			t.Errorf("another caller waited %v, %v", time.Since(start), err)
		} else {
			turn.Done()
		}
		if left := p.Paused("a.example", Lane{Caller: "other", Proxied: true}); left != maxPause {
			t.Errorf("one answer stops everyone for %v", left)
		}
		all.Wait()
	})
}

func TestTurnsCanBeGivenBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{MaxWait: 30 * time.Second, PerHost: 1}
		for range 2 {
			turn, err := p.Wait(t.Context(), "a.example", Lane{}, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			turn.GiveBack()
		}
	})
}

func TestHostsAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{PerHost: 1}
		for i := range 50_000 {
			p.Pause(fmt.Sprint(i), Lane{}, time.Hour)
		}
		if n := len(p.hosts); n > 2*maxHosts {
			t.Errorf("%d hosts are remembered", n)
		}
	})
}

// TestABusyHostIsShared lets a batch wait for one host with everything it has, and then one other caller.
func TestABusyHostIsShared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{Gap: 250 * time.Millisecond, MaxWait: 30 * time.Second, PerHost: 2}
		read := func(caller string) {
			turn, err := p.Wait(t.Context(), "a.example", Lane{Caller: caller}, 0)
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Second)
			turn.Done()
		}
		start := time.Now()
		var all sync.WaitGroup
		for range 100 {
			all.Go(func() { read("batch") })
		}
		synctest.Wait()
		if read("other"); time.Since(start) > 3*time.Second {
			t.Errorf("the other caller had its page after %v", time.Since(start))
		}
		all.Wait()
	})
}
