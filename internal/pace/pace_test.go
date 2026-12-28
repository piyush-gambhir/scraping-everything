package pace

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestGapAndCrawlDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{Gap: time.Second, MaxGap: 5 * time.Second, PerHost: 10}
		start := time.Now()
		var at []time.Duration
		for _, delay := range []time.Duration{0, 0, time.Hour, 0} {
			done, err := p.Wait(t.Context(), "a.example", delay)
			if err != nil {
				t.Fatal(err)
			}
			at = append(at, time.Since(start))
			done()
		}
		want := []time.Duration{0, time.Second, 2 * time.Second, 7 * time.Second}
		for i := range want {
			if at[i] != want[i] {
				t.Errorf("read %d started after %v, want %v", i, at[i], want[i])
			}
		}
		before := time.Now()
		done, _ := p.Wait(t.Context(), "b.example", 0)
		done()
		if time.Since(before) != 0 {
			t.Error("one host held up another")
		}
	})
}

func TestPerHostAndCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := Pacer{PerHost: 1}
		done, _ := p.Wait(t.Context(), "A.example", 0)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := p.Wait(ctx, "a.example", 0); err == nil {
			t.Error("two reads of one host ran at once")
		}
		done()
		if _, err := p.Wait(t.Context(), "a.example", 0); err != nil {
			t.Error(err)
		}
	})
}
