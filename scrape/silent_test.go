package scrape

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// TestSilentHTTP has a site that only answers at https. Nobody says no at http, so the wait for it has to end long before
// the read does.
func TestSilentHTTP(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "silent.example", testnet.Page("<p>text"))
	s, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	secure := make(chan time.Time, 1)
	s.guard.Resolver = n.Guard.Resolver
	s.guard.Dial = func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
		if addr.Port() == 443 {
			select {
			case secure <- time.Now():
			default:
			}
			return n.Guard.Dial(ctx, addr)
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	r := NewRequest("http://silent.example/")
	r.RespectRobots, r.Engine, r.Render, r.TimeoutMS = false, HTTP, Never, 12_000
	start := time.Now()
	s.Scrape(t.Context(), r) // its certificate is one that nobody trusts, so only the way there counts
	select {
	case at := <-secure:
		if at.Sub(start) > 8*time.Second {
			t.Errorf("https was tried after %v", at.Sub(start))
		}
	default:
		t.Error("https was not tried")
	}
}
