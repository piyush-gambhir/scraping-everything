package pace

import (
	"context"
	"errors"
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
			done, err := p.Wait(t.Context(), "a.example", delay, false)
			if err != nil {
				t.Fatal(err)
			}
			at = append(at, time.Since(start)/time.Second)
			done()
		}
		if want := []time.Duration{0, 1, 2, 22, 42}; !slices.Equal(at, want) {
			t.Errorf("reads started after %d seconds, want %d", at, want)
		}
		before := time.Now()
		done, _ := p.Wait(t.Context(), "b.example", 0, false)
		done()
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
			done, err := p.Wait(ctx, "a.example", time.Minute, false)
			if err == nil {
				done()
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
		p.Pause("A.example", 5*time.Second)
		p.Pause("a.example", 5*time.Second) // two answers to two reads are one wish
		p.Pause("a.example", 2*time.Second)
		if p.Paused("a.example") != 5*time.Second || p.Paused("b.example") != 0 {
			t.Errorf("paused for %v and %v", p.Paused("a.example"), p.Paused("b.example"))
		}
		var all sync.WaitGroup
		for range 3 {
			all.Go(func() {
				if _, err := p.Wait(t.Context(), "a.example", 0, false); err != nil || time.Since(start) != 5*time.Second {
					t.Errorf("a read started after %v, %v", time.Since(start), err)
				}
			})
		}
		// One that is already waiting hears about a longer pause.
		all.Go(func() {
			p.Wait(t.Context(), "c.example", 10*time.Second, false)
			go func() { time.Sleep(time.Second); p.Pause("c.example", 20*time.Second) }()
			if _, err := p.Wait(t.Context(), "c.example", 0, false); err != nil || time.Since(start) != 21*time.Second {
				t.Errorf("a read started after %v, %v", time.Since(start), err)
			}
		})
		all.Wait()
	})
}

func TestPerHostAndCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{PerHost: 1}
		done, _ := p.Wait(t.Context(), "A.example", 0, false)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := p.Wait(ctx, "a.example", 0, false); err == nil {
			t.Error("two reads of one host ran at once")
		}
		done()
		if _, err := p.Wait(t.Context(), "a.example", 0, false); err != nil {
			t.Error(err)
		}
	})
}

func TestCancelledWaitsLeaveNoGap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{Gap: 10 * time.Second, MaxWait: 30 * time.Second, PerHost: 2}
		done, _ := p.Wait(t.Context(), "a.example", 0, false)
		done()
		start := time.Now()
		var all sync.WaitGroup
		for range 30 {
			all.Go(func() {
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				if _, err := p.Wait(ctx, "a.example", 0, false); err == nil {
					t.Error("a read started too early")
				}
			})
		}
		all.Wait()
		if _, err := p.Wait(t.Context(), "a.example", 0, false); err != nil || time.Since(start) != 10*time.Second {
			t.Errorf("the next read started after %v, %v", time.Since(start), err)
		}
	})
}
