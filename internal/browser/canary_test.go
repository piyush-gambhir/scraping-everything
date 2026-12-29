package browser

import (
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// canary listens on UDP and TCP and remembers who came by.
type canary struct {
	port int
	mu   sync.Mutex
	seen []string
}

func newCanary(t *testing.T, ip string) *canary {
	t.Helper()
	tcp, err := net.Listen("tcp", ip+":0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tcp.Close() })
	c := &canary{port: tcp.Addr().(*net.TCPAddr).Port}
	udp, err := net.ListenPacket("udp", fmt.Sprintf("%s:%d", ip, c.port))
	if err != nil {
		t.Skipf("the port is taken: %v", err)
	}
	t.Cleanup(func() { udp.Close() })
	note := func(what string) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if !slices.Contains(c.seen, what) {
			c.seen = append(c.seen, what)
		}
	}
	go func() {
		for {
			if _, _, err := udp.ReadFrom(make([]byte, 1500)); err != nil {
				return
			}
			note("udp")
		}
	}()
	go func() {
		for {
			conn, err := tcp.Accept()
			if err != nil {
				return
			}
			note("tcp")
			conn.Close()
		}
	}()
	return c
}

func (c *canary) visits() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.seen)
}

// talk uses every way that WebRTC has to reach an address: as a STUN server, as a TURN server over
// UDP and TCP, and as the other side of a call, over UDP and TCP. WebTransport, which is UDP too, needs
// a page on https.
const talk = `<p id="p">Trying</p><script>
const at = [%s]
const servers = at.flatMap(a => [{urls: 'stun:' + a}, {urls: 'turn:' + a, username: 'u', credential: 'c'},
	{urls: 'turn:' + a + '?transport=tcp', username: 'u', credential: 'c'}, {urls: 'turns:' + a + '?transport=tcp', username: 'u', credential: 'c'}])
const call = async () => {
	if (window.WebTransport) for (const a of at) { p.textContent += ' WebTransport'; new WebTransport('https://' + a + '/').ready.catch(() => {}) }
	const a = new RTCPeerConnection({iceServers: servers}), b = new RTCPeerConnection()
	a.createDataChannel('x')
	await a.setLocalDescription(await a.createOffer())
	await b.setRemoteDescription(a.localDescription)
	await b.setLocalDescription(await b.createAnswer())
	await a.setRemoteDescription(b.localDescription)
	for (const address of at) {
		const [ip, port] = address.split(':')
		for (const c of ['udp 2113937151 ' + ip + ' ' + port + ' typ host', 'tcp 1518280447 ' + ip + ' ' + port + ' typ host tcptype passive'])
			await a.addIceCandidate({candidate: 'candidate:1 1 ' + c, sdpMid: '0', sdpMLineIndex: 0}).catch(() => {})
	}
	await new Promise(done => setTimeout(done, 3000))
	p.className = 'done'
}
call().catch(e => { p.textContent = e; p.className = 'done' })
</script>`

// ownAddress is this machine's address on its network, or "".
func ownAddress() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ip, ok := a.(*net.IPNet); ok && ip.IP.To4() != nil && !ip.IP.IsLoopback() {
			return ip.IP.String()
		}
	}
	return ""
}

// visitsBy opens the page that tries WebRTC, and returns what came to the canaries: one on loopback,
// and one on this machine's own network if it has one.
func visitsBy(t *testing.T, e *Engine) []string {
	t.Helper()
	ips := []string{"127.0.0.1"}
	if own := ownAddress(); own != "" {
		ips = append(ips, own)
	}
	var canaries []*canary
	var targets []string
	for _, ip := range ips {
		c := newCanary(t, ip)
		canaries = append(canaries, c)
		targets = append(targets, fmt.Sprintf("'%s:%d'", ip, c.port))
	}
	n := testnet.New(t)
	n.Serve(t, "evil.example", testnet.Page(talk, strings.Join(targets, ", ")))
	address := "http://evil.example/"
	if e.Name == "chromium" {
		address = "https://evil.example/"
		e.Args = append(e.Args, "--ignore-certificate-errors")
	}
	r := request(n, e, address)
	r.WaitFor = ".done"
	resp, _, err := newPool(t, 1).Read(timeout(t, 30*time.Second), r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.HTML, "Trying") {
		t.Logf("the page could not try everything: %.200s", resp.HTML)
	}
	if e.Name == "chromium" && !strings.Contains(resp.HTML, "Trying WebTransport") {
		t.Error("the page could not try WebTransport")
	}
	var visits []string
	for i, c := range canaries {
		for _, v := range c.visits() {
			visits = append(visits, v+" on "+ips[i])
		}
	}
	return visits
}

func TestWebRTCStaysInside(t *testing.T) {
	eachEngine(t, func(t *testing.T, e *Engine) {
		if visits := visitsBy(t, e); len(visits) > 0 {
			t.Errorf("the page went around the proxy: %q", visits)
		}
	})
}

// TestCanarySings opens the same page without the switches that keep WebRTC in, so that the test
// above cannot pass because nothing ever reaches the canary.
func TestCanarySings(t *testing.T) {
	if ownAddress() == "" {
		// CI runs this test once more, in a container with a network that leads nowhere.
		t.Skip("without a network, full Chromium does not try WebRTC")
	}
	for name, path := range chromiums() {
		t.Run(name, func(t *testing.T) {
			e := Chromium(path, os.Getenv("SCRAPE_CHROMIUM_NO_SANDBOX") == "true")
			e.Args = slices.DeleteFunc(e.Args, func(arg string) bool { return strings.Contains(arg, "webrtc") || strings.Contains(arg, "quic") })
			if visits := visitsBy(t, e); len(visits) == 0 {
				t.Error("nothing came, so the canary proves nothing")
			} else {
				t.Logf("without the switches: %q", visits)
			}
		})
	}
}

// TestLoopbackLeadsNowhere takes the proxy away from the browser. What is left is Chromium's own
// resolver, the second wall. It must not find this machine either.
func TestLoopbackLeadsNowhere(t *testing.T) {
	for name, path := range chromiums() {
		t.Run(name, func(t *testing.T) {
			c := newCanary(t, "127.0.0.1")
			n := testnet.New(t)
			for _, host := range []string{"127.0.0.1", "localhost", "[::1]"} {
				e := Chromium(path, os.Getenv("SCRAPE_CHROMIUM_NO_SANDBOX") == "true")
				e.Args = append(e.Args, "--no-proxy-server")
				newPool(t, 1).Read(timeout(t, 20*time.Second), request(n, e, fmt.Sprintf("http://%s:%d/", host, c.port)))
			}
			if visits := c.visits(); len(visits) > 0 {
				t.Errorf("the page reached this machine: %q", visits)
			}
		})
	}
}
