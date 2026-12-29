package scrape

import (
	"crypto/tls"
	"crypto/x509"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

func TestAddressesThatPeopleMean(t *testing.T) {
	n := testnet.New(t)
	page := testnet.Page("%s", words)
	n.Serve(t, "www.only-www.com", page)
	n.Serve(t, "only-bare.com", page)
	n.Serve(t, "sub.named.com", page)
	// The certificate of httptest is for example.com and all below it, but not for www.shop.org.
	secure := httptest.NewUnstartedServer(page)
	secure.StartTLS()
	defer secure.Close()
	n.Listen("example.com", 443, secure.Listener.Addr().String())
	n.Name("down.com", "93.184.215.250")
	n.Name("www.example.com", "93.184.215.251") // nobody listens there
	s := newScraper(t, n, Config{})
	pool := x509.NewCertPool()
	pool.AddCert(secure.Certificate())
	s.direct.TLSClientConfig = &tls.Config{RootCAs: pool}

	for _, tc := range []struct {
		address, final string
		want           fault.Code
	}{
		{"http://only-www.com/menu", "http://www.only-www.com/menu", ""},
		{"http://www.only-bare.com/", "http://only-bare.com/", ""},
		{"http://named.com/", "", fault.DNSFailed},
		{"http://other.named.com/", "", fault.DNSFailed},
		{"http://example.com/menu", "https://example.com/menu", ""},
		{"http://down.com/", "", fault.RobotsUnavailable},
		{"https://www.example.com/", "", fault.RobotsUnavailable},
	} {
		r := get(t, s, NewRequest(tc.address))
		if code(r) != tc.want || r.FinalURL != tc.final {
			t.Errorf("%s: got %v at %q", tc.address, r.Error, r.FinalURL)
		}
	}

	req := NewRequest("http://only-www.com/")
	req.Headers = map[string]string{"Authorization": "Bearer x"}
	if r := get(t, s, req); code(r) != fault.DNSFailed {
		t.Errorf("a caller's header went to a name that it did not give: %v", r.Error)
	}
}

func TestCertificateForTheOtherName(t *testing.T) {
	n := testnet.New(t)
	secure := httptest.NewUnstartedServer(testnet.Page("%s", words))
	secure.StartTLS()
	defer secure.Close()
	// *.example.com is not for www.www.example.com, so that name stands for one that has no certificate.
	n.Listen("www.example.com", 443, secure.Listener.Addr().String())
	n.Listen("www.www.example.com", 443, secure.Listener.Addr().String())
	s := newScraper(t, n, Config{})
	pool := x509.NewCertPool()
	pool.AddCert(secure.Certificate())
	s.direct.TLSClientConfig = &tls.Config{RootCAs: pool}
	r := get(t, s, NewRequest("https://www.www.example.com/"))
	if !r.OK || r.FinalURL != "https://www.example.com/" {
		t.Errorf("got %v at %q", r.Error, r.FinalURL)
	}
}

// TestTheOtherNameIsAlwaysTried is about reads that ask no robots.txt first, and about maps.
func TestTheOtherNameIsAlwaysTried(t *testing.T) {
	n := testnet.New(t)
	page := testnet.Page("%s", words+`<a href="/menu">Menu</a>`)
	n.Serve(t, "www.only-www.com", page)
	n.Serve(t, "only-bare.com", page)
	s := newScraper(t, n, Config{})
	for address, final := range map[string]string{
		"http://only-www.com/menu": "http://www.only-www.com/menu", "http://www.only-bare.com/": "http://only-bare.com/", "http://named.com/": "",
	} {
		req := NewRequest(address)
		req.RespectRobots = false
		if r := get(t, s, req); r.OK != (final != "") || r.FinalURL != final {
			t.Errorf("%s: got %v at %q", address, r.Error, r.FinalURL)
		}
		if s.slots.Used() != 0 || s.memory.Used() != 0 {
			t.Error("a place was not given back")
		}
	}
	req := NewRequest("http://only-www.com/")
	req.RespectRobots, req.Headers = false, map[string]string{"Authorization": "Bearer x"}
	if r := get(t, s, req); code(r) != fault.DNSFailed {
		t.Errorf("a caller's header went to a name that it did not give: %v", r.Error)
	}
	for address, want := range map[string]string{"http://only-www.com/": "http://www.only-www.com/menu", "http://www.only-bare.com/": "http://only-bare.com/menu"} {
		out, err := s.Map(t.Context(), NewMapRequest(address))
		if err != nil || !out.OK || !slices.Contains(out.URLs, want) {
			t.Errorf("a map of %s: %v, %+v, %v", address, err, out.Error, out.URLs)
		}
	}
}
