package netguard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
)

func TestAllowed(t *testing.T) {
	refused := []string{
		// IPv4
		"0.0.0.0", "0.1.2.3", "10.0.0.1", "10.255.255.255", "100.64.0.1", "100.100.100.200", "100.127.255.255",
		"127.0.0.1", "127.255.255.255", "168.63.129.16", "169.254.169.254", "169.254.170.2", "172.16.0.1", "172.31.255.255",
		"192.0.0.1", "192.0.0.192", "192.0.2.1", "192.88.99.1", "192.168.0.1", "192.168.255.255", "198.18.0.1", "198.19.255.255",
		"198.51.100.7", "203.0.113.9", "224.0.0.1", "239.255.255.250", "240.0.0.1", "255.255.255.255",
		// IPv6
		"::", "::1", "::7f00:1", "fe80::1", "fe80::1%en0", "febf::1", "fec0::1", "fc00::1", "fd12:3456::1", "fd00:ec2::254",
		"ff02::1", "ff0e::1", "2001:db8::1", "3fff::1", "2001:2::1", "2001:10::1", "2001:20::1", "100::1", "5f00::1", "4000::1",
		// IPv4 inside IPv6
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", "::ffff:0:127.0.0.1",
		"64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", "64:ff9b::10.1.2.3", "64:ff9b:1::a00:1",
		"2002:7f00:1::", "2002:a9fe:a9fe::1", "2002:c0a8:101::1", "2002:808:808::1",
		"2001:0:4136:e378:8000:63bf:80ff:fffe", "2001::1",
	}
	allowed := []string{
		"1.1.1.1", "8.8.8.8", "9.255.255.255", "11.0.0.1", "100.63.255.255", "100.128.0.1", "126.255.255.255", "128.0.0.1",
		"169.253.255.255", "172.15.255.255", "172.32.0.1", "192.167.255.255", "192.169.0.1", "198.17.255.255", "198.20.0.1", "223.255.255.255",
		"2606:4700:4700::1111", "2a00:1450:4001:80b::200e", "2001:4860:4860::8888",
		"::ffff:8.8.8.8", "64:ff9b::808:808",
	}
	var g Guard
	for _, s := range refused {
		if g.Allowed(netip.MustParseAddr(s)) {
			t.Errorf("%s was allowed", s)
		}
	}
	for _, s := range allowed {
		if !g.Allowed(netip.MustParseAddr(s)) {
			t.Errorf("%s was refused", s)
		}
	}
	if g.Allowed(netip.Addr{}) {
		t.Error("an empty address was allowed")
	}
}

func TestAllowPrivateKeepsMetadataClosed(t *testing.T) {
	g := Guard{AllowPrivate: true}
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "::1", "fd12::1", "::ffff:127.0.0.1", "8.8.8.8"} {
		if !g.Allowed(netip.MustParseAddr(s)) {
			t.Errorf("%s was refused", s)
		}
	}
	for _, s := range []string{"169.254.169.254", "fd00:ec2::254", "100.100.100.200", "168.63.129.16", "0.0.0.0", "224.0.0.1", "::ffff:169.254.169.254"} {
		if g.Allowed(netip.MustParseAddr(s)) {
			t.Errorf("%s was allowed", s)
		}
	}
}

func TestCheckURL(t *testing.T) {
	g := Guard{Ports: []uint16{80, 443, 8080}}
	for raw, want := range map[string]fault.Code{
		"https://example.com/":      "",
		"http://example.com:8080/x": "",
		"http://8.8.8.8/":           "",
		"ftp://example.com/":        fault.InvalidURL,
		"file:///etc/passwd":        fault.InvalidURL,
		"gopher://example.com/":     fault.InvalidURL,
		"//example.com/":            fault.InvalidURL,
		"https:///path":             fault.InvalidURL,
		"https://example.com/" + strings.Repeat("a", maxURL): fault.InvalidURL,
		"https://user:pw@example.com/":                       fault.InvalidURL,
		"https://user@example.com/":                          fault.InvalidURL,
		"http://example.com:99999/":                          fault.InvalidURL,
		"http://example.com:22/":                             fault.AddressNotAllowed,
		"http://127.0.0.1/":                                  fault.AddressNotAllowed,
		"http://[::1]/":                                      fault.AddressNotAllowed,
		"http://[::ffff:169.254.169.254]/":                   fault.AddressNotAllowed,
		"http://[fe80::1%25en0]/":                            fault.AddressNotAllowed,
		"http://169.254.169.254/meta-data/":                  fault.AddressNotAllowed,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		checkCode(t, raw, g.CheckURL(u), want)
	}
}

func checkCode(t *testing.T, name string, err error, want fault.Code) {
	t.Helper()
	var got fault.Code
	if err != nil {
		got = fault.From(err, fault.Internal).Code
	}
	if got != want {
		t.Errorf("%s: got %q, want %q", name, got, want)
	}
}

// answers replies to each lookup with the next list, and repeats the last one.
type answers struct {
	lists [][]string
	calls int
}

func (a *answers) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	list := a.lists[min(a.calls, len(a.lists)-1)]
	a.calls++
	if list == nil {
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	var out []netip.Addr
	for _, s := range list {
		out = append(out, netip.MustParseAddr(s))
	}
	return out, nil
}

func TestDialUsesTheCheckedAddress(t *testing.T) {
	var dialled []string
	g := Guard{
		// The first answer is public, every later one is private: DNS rebinding.
		Resolver: &answers{lists: [][]string{{"93.184.215.14"}, {"127.0.0.1"}}},
		Dial: func(_ context.Context, addr netip.AddrPort) (net.Conn, error) {
			dialled = append(dialled, addr.String())
			a, _ := net.Pipe()
			return a, nil
		},
	}
	if _, err := g.DialContext(t.Context(), "tcp", "rebind.example:80"); err != nil {
		t.Fatal(err)
	}
	_, err := g.DialContext(t.Context(), "tcp", "rebind.example:80")
	checkCode(t, "second dial", err, fault.AddressNotAllowed)
	if len(dialled) != 1 || dialled[0] != "93.184.215.14:80" {
		t.Errorf("dialled %v", dialled)
	}
}

func TestDialRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		addr   string
		answer []string
		want   fault.Code
	}{
		"private name":            {"intranet.example:80", []string{"10.0.0.8"}, fault.AddressNotAllowed},
		"public and private":      {"mixed.example:80", []string{"8.8.8.8", "192.168.1.1"}, fault.AddressNotAllowed},
		"mapped metadata address": {"meta.example:80", []string{"::ffff:169.254.169.254"}, fault.AddressNotAllowed},
		"literal loopback":        {"127.0.0.1:80", nil, fault.AddressNotAllowed},
		"literal with zone":       {"[fe80::1%lo0]:80", nil, fault.AddressNotAllowed},
		"port":                    {"site.example:6379", []string{"8.8.8.8"}, fault.AddressNotAllowed},
		"unknown name":            {"nowhere.example:80", nil, fault.DNSFailed},
		"no answer":               {"empty.example:80", []string{}, fault.DNSFailed},
	} {
		g := Guard{
			Resolver: &answers{lists: [][]string{tc.answer}},
			Dial: func(_ context.Context, addr netip.AddrPort) (net.Conn, error) {
				t.Errorf("%s: dialled %s", name, addr)
				return nil, errors.New("no")
			},
		}
		_, err := g.DialContext(t.Context(), "tcp", tc.addr)
		checkCode(t, name, err, tc.want)
	}
}

func TestDialTriesEveryAddress(t *testing.T) {
	tried := 0
	g := Guard{
		Resolver: &answers{lists: [][]string{{"8.8.8.8", "8.8.4.4"}}},
		Dial: func(context.Context, netip.AddrPort) (net.Conn, error) {
			tried++
			if tried == 1 {
				return nil, errors.New("refused")
			}
			a, _ := net.Pipe()
			return a, nil
		},
	}
	if _, err := g.DialContext(t.Context(), "tcp", "two.example:443"); err != nil || tried != 2 {
		t.Errorf("tried %d addresses, err %v", tried, err)
	}
}

// TestDeadAddressesCostLittle has a site with IPv6 addresses that swallow every packet.
func TestDeadAddressesCostLittle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var open atomic.Int32
		g := Guard{
			Resolver: &answers{lists: [][]string{{"2606:4700::1", "2606:4700::2", "93.184.215.14", "93.184.215.15"}}},
			Dial: func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
				if addr.Addr().Is6() {
					<-ctx.Done()
					return nil, ctx.Err()
				}
				open.Add(1)
				a, _ := net.Pipe()
				return a, nil
			},
		}
		start := time.Now()
		conn, err := g.DialContext(t.Context(), "tcp", "site.example:443")
		if err != nil || time.Since(start) > time.Second || open.Load() != 1 {
			t.Errorf("%v after %v, %d connections", err, time.Since(start), open.Load())
		}
		conn.Close()

		g.Resolver = &answers{lists: [][]string{{"2606:4700::1", "2606:4700::2"}}}
		_, err = g.DialContext(t.Context(), "tcp", "site.example:443")
		checkCode(t, "only dead ones", err, fault.ConnectFailed)
	})
}
