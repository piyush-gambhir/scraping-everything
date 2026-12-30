// Package netguard decides which addresses may be reached. Every outgoing connection to a page,
// from the HTTP client and from both browsers, is dialled here.
package netguard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
)

// dialTimeout bounds one address, so that a dead one leaves time for the next, or for https.
const dialTimeout = 5 * time.Second

// maxURL is the longest address. Most servers take no more, and every rule of a robots.txt has to be
// compared with it.
const maxURL = 8 << 10

// Resolver is the part of net.Resolver that the guard needs.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Guard checks addresses. The zero value allows only public addresses on ports 80 and 443.
type Guard struct {
	// Ports are the allowed ports. Empty means 80 and 443.
	Ports []uint16
	// AnyPort allows them all.
	AnyPort bool
	// Refuse may refuse an address that is allowed otherwise. It cannot allow any.
	Refuse func(netip.Addr) bool
	// Patient gives the only address of a name the whole time of the read to connect, and not five seconds. It is for a
	// caller that has no other place to try.
	Patient bool
	// AllowPrivate also allows loopback and private networks. It is for local development.
	AllowPrivate bool
	// Resolver is net.DefaultResolver when nil.
	Resolver Resolver
	// Dial connects to an address that passed the check. Tests replace it to send a public
	// address to a local server. It is net.Dialer when nil.
	Dial func(ctx context.Context, addr netip.AddrPort) (net.Conn, error)
}

// blocked lists what is not public unicast space, plus cloud metadata addresses that are.
// Everything in IPv6 outside 2000::/3 is refused separately.
var blocked = prefixes(
	"0.0.0.0/8",         // this network
	"10.0.0.0/8",        // private
	"100.64.0.0/10",     // carrier-grade NAT, and Alibaba metadata
	"127.0.0.0/8",       // loopback
	"168.63.129.16/32",  // Azure metadata and wire server
	"169.254.0.0/16",    // link-local, and most cloud metadata
	"172.16.0.0/12",     // private
	"192.0.0.0/24",      // protocol assignments, and Oracle metadata
	"192.0.2.0/24",      // documentation
	"192.31.196.0/24",   // AS112
	"192.52.193.0/24",   // AMT
	"192.88.99.0/24",    // 6to4 relays
	"192.168.0.0/16",    // private
	"192.175.48.0/24",   // AS112
	"198.18.0.0/15",     // benchmarking
	"198.51.100.0/24",   // documentation
	"203.0.113.0/24",    // documentation
	"224.0.0.0/4",       // multicast
	"240.0.0.0/4",       // reserved, and broadcast
	"2001::/23",         // protocol assignments: Teredo, benchmarking, ORCHID
	"2001:db8::/32",     // documentation
	"2002::/16",         // 6to4, which can carry any IPv4 address
	"2620:4f:8000::/48", // AS112
	"3fff::/20",         // documentation
)

// private is the part of the refused space that AllowPrivate opens.
var private = prefixes("10.0.0.0/8", "127.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128", "fc00::/7")

// metadata stays refused even with AllowPrivate.
var metadata = prefixes("fd00:ec2::254/128", "fd20:ce::254/128")

var (
	globalIPv6 = netip.MustParsePrefix("2000::/3")
	nat64      = netip.MustParsePrefix("64:ff9b::/96")
)

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

func contains(list []netip.Prefix, addr netip.Addr) bool {
	return slices.ContainsFunc(list, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// Allowed reports whether the guard lets a connection go to addr.
func (g *Guard) Allowed(addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("")
	if g.Refuse != nil && g.Refuse(addr) {
		return false
	}
	if nat64.Contains(addr) {
		b := addr.As16()
		return g.Allowed(netip.AddrFrom4([4]byte(b[12:])))
	}
	if contains(metadata, addr) {
		return false
	}
	if g.AllowPrivate && contains(private, addr) {
		return true
	}
	if !addr.IsValid() || contains(blocked, addr) {
		return false
	}
	return addr.Is4() || globalIPv6.Contains(addr)
}

func (g *Guard) portAllowed(port uint16) bool {
	if g.AnyPort {
		return port > 0
	}
	if len(g.Ports) == 0 {
		return port == 80 || port == 443
	}
	return slices.Contains(g.Ports, port)
}

// CheckURL checks what can be known before the name is looked up.
func (g *Guard) CheckURL(u *url.URL) error {
	switch {
	case len(u.String()) > maxURL:
		return fault.New(fault.InvalidURL, "the address is too long")
	case u.Scheme != "http" && u.Scheme != "https":
		return fault.New(fault.InvalidURL, "the address must start with http:// or https://")
	case u.Hostname() == "":
		return fault.New(fault.InvalidURL, "the address has no host name")
	case u.User != nil:
		return fault.New(fault.InvalidURL, "the address must not hold a user name or password")
	}
	port, err := Port(u)
	if err != nil {
		return err
	}
	if !g.portAllowed(port) {
		return fault.New(fault.AddressNotAllowed, "port %d is not allowed", port)
	}
	if addr, err := netip.ParseAddr(u.Hostname()); err == nil && !g.Allowed(addr) {
		return refused(u.Hostname())
	}
	return nil
}

// Port returns the port of an http or https address.
func Port(u *url.URL) (uint16, error) {
	if u.Port() == "" {
		if u.Scheme == "https" {
			return 443, nil
		}
		return 80, nil
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil {
		return 0, fault.New(fault.InvalidURL, "the address has a bad port")
	}
	return uint16(port), nil
}

func refused(host string) error {
	return fault.New(fault.AddressNotAllowed, "%s is not a public address", host)
}

// Resolve looks a "host:port" up and returns its addresses, or an error if any is not allowed.
// A name that mixes public and private addresses is refused as a whole.
func (g *Guard) Resolve(ctx context.Context, hostport string) ([]netip.AddrPort, error) {
	host, portText, err := net.SplitHostPort(hostport)
	if err != nil {
		return nil, fault.New(fault.InvalidURL, "bad host or port")
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return nil, fault.New(fault.InvalidURL, "bad port")
	}
	if !g.portAllowed(uint16(port)) {
		return nil, fault.New(fault.AddressNotAllowed, "port %d is not allowed", port)
	}
	addrs, err := g.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]netip.AddrPort, 0, len(addrs))
	for _, addr := range addrs {
		if !g.Allowed(addr) {
			return nil, refused(host)
		}
		out = append(out, netip.AddrPortFrom(addr.Unmap(), uint16(port)))
	}
	return out, nil
}

func (g *Guard) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if addr, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{addr}, nil
	}
	var resolver Resolver = net.DefaultResolver
	if g.Resolver != nil {
		resolver = g.Resolver
	}
	// The trailing dot stops the machine's search domains from turning a public name into a local one.
	addrs, err := resolver.LookupNetIP(ctx, "ip", strings.TrimSuffix(host, ".")+".")
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		dns := fault.Wrap(err, fault.DNSFailed, "%s could not be found", host)
		if e, ok := errors.AsType[*net.DNSError](err); ok && e.IsNotFound {
			dns.Retryable = false
		}
		return nil, dns
	}
	if len(addrs) == 0 {
		return nil, fault.New(fault.DNSFailed, "%s has no address", host)
	}
	return addrs, nil
}

// DialContext resolves, checks and connects. It dials the very address it checked, so a name that
// changes its answer in between cannot get past it.
func (g *Guard) DialContext(ctx context.Context, _, hostport string) (net.Conn, error) {
	addrs, err := g.Resolve(ctx, hostport)
	if err != nil {
		return nil, err
	}
	conn, err := g.race(ctx, takeTurns(addrs))
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fault.Wrap(err, fault.ConnectFailed, "no connection to %s", hostport)
	}
	return conn, nil
}

// headStart is how long an address may take before the next one is tried beside it, as in RFC 8305. Many
// networks have IPv6 addresses that lead nowhere.
const headStart = 300 * time.Millisecond

// takeTurns puts IPv6 and IPv4 addresses in turns, starting with the kind of the first one.
func takeTurns(addrs []netip.AddrPort) []netip.AddrPort {
	var same, other []netip.AddrPort
	for _, a := range addrs {
		if a.Addr().Is4() == addrs[0].Addr().Is4() {
			same = append(same, a)
		} else {
			other = append(other, a)
		}
	}
	out := make([]netip.AddrPort, 0, len(addrs))
	for i := range max(len(same), len(other)) {
		out = append(out, same[min(i, len(same)):min(i+1, len(same))]...)
		out = append(out, other[min(i, len(other)):min(i+1, len(other))]...)
	}
	return out
}

// race connects to the addresses, each with a head start on the next, and keeps the first connection.
func (g *Guard) race(ctx context.Context, addrs []netip.AddrPort) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		conn net.Conn
		err  error
	}
	results := make(chan result)
	next := time.NewTimer(0)
	defer next.Stop()
	var last error
	for started, ended := 0, 0; ended < len(addrs); {
		select {
		case <-next.C:
			if started == len(addrs) {
				continue
			}
			addr := addrs[started]
			started++
			next.Reset(headStart)
			go func() {
				conn, err := g.dial(ctx, addr, g.Patient && len(addrs) == 1)
				select {
				case results <- result{conn, err}:
				case <-ctx.Done():
					if err == nil {
						conn.Close()
					}
				}
			}()
		case r := <-results:
			if r.err == nil {
				return r.conn, nil
			}
			ended++
			last = r.err
			next.Reset(0)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, last
}

func (g *Guard) dial(ctx context.Context, addr netip.AddrPort, patient bool) (net.Conn, error) {
	if !patient {
		limited, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
		ctx = limited
	}
	if g.Dial != nil {
		return g.Dial(ctx, addr)
	}
	var d net.Dialer
	return d.DialContext(ctx, "tcp", addr.String())
}
