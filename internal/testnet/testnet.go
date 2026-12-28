// Package testnet is a pretend internet for tests. Names get public-looking addresses, and the
// guard's Dial sends those to local servers. Only tests import it.
package testnet

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/netguard"
)

// Net is one pretend internet.
type Net struct {
	Guard *netguard.Guard

	mu      sync.Mutex
	names   map[string][]netip.Addr
	servers map[netip.AddrPort]string
	next    byte
	dialled []string
}

// New makes an empty internet.
func New(t testing.TB) *Net {
	n := &Net{names: map[string][]netip.Addr{}, servers: map[netip.AddrPort]string{}, next: 1}
	n.Guard = &netguard.Guard{Resolver: n, Dial: n.dial}
	t.Cleanup(func() {
		for _, addr := range n.Dialled() {
			if ap := netip.MustParseAddrPort(addr); !(&netguard.Guard{}).Allowed(ap.Addr()) {
				t.Errorf("a connection to %s got past the guard", addr)
			}
		}
	})
	return n
}

// Serve puts a site on http://host/ and, with a certificate nobody trusts, on https://host/.
func (n *Net) Serve(t testing.TB, host string, h http.Handler) {
	plain, secure := httptest.NewServer(h), httptest.NewUnstartedServer(h)
	secure.Config.ErrorLog = nil
	secure.StartTLS()
	t.Cleanup(plain.Close)
	t.Cleanup(secure.Close)
	n.Listen(host, 80, plain.Listener.Addr().String())
	n.Listen(host, 443, secure.Listener.Addr().String())
}

// Listen sends host:port to a local address.
func (n *Net) Listen(host string, port uint16, local string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.names[host] == nil {
		n.names[host] = []netip.Addr{netip.AddrFrom4([4]byte{93, 184, 215, n.next})}
		n.next++
	}
	n.servers[netip.AddrPortFrom(n.names[host][0], port)] = local
}

// Name makes a name resolve to an address, whatever it is.
func (n *Net) Name(host string, addrs ...string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.names[host] = nil
	for _, a := range addrs {
		n.names[host] = append(n.names[host], netip.MustParseAddr(a))
	}
}

// Dialled lists every address that was connected to.
func (n *Net) Dialled() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.dialled...)
}

// LookupNetIP implements netguard.Resolver.
func (n *Net) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	addrs, ok := n.names[strings.ToLower(strings.TrimSuffix(host, "."))]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	return addrs, nil
}

func (n *Net) dial(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	n.mu.Lock()
	n.dialled = append(n.dialled, addr.String())
	local, ok := n.servers[addr]
	n.mu.Unlock()
	if !ok {
		return nil, errors.New("nobody listens on " + addr.String())
	}
	var d net.Dialer
	return d.DialContext(ctx, "tcp", local)
}

// Page answers with an HTML page.
func Page(format string, args ...any) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, format, args...)
	}
}
