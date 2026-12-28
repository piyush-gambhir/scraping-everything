package scrape

import (
	"net/http"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/egress"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

// BenchmarkScrape reads an ordinary page: 120 KB of HTML with 300 links, from this machine.
func BenchmarkScrape(b *testing.B) {
	body := `<title>News</title><nav>` + strings.Repeat(`<a href="/section/one" class="menu item">Section</a>`, 300) + `</nav><main>` +
		strings.Repeat(words+`<ul class="list"><li>Rye</li><li>White</li></ul><div class="card"><img src="/a.jpg" alt="Bread"></div>`, 200) + `</main>`
	n := testnet.New(b)
	n.Serve(b, "a.example", http.HandlerFunc(testnet.Page("%s", body)))
	s, err := New(benchConfig())
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	s.guard, s.direct = n.Guard, egress.Route{Guard: n.Guard}.Transport()
	s.pacer.Gap = 0
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		if r, err := s.Scrape(b.Context(), NewRequest("http://a.example/")); err != nil || !r.OK {
			b.Fatal(r, err)
		}
	}
}

func benchConfig() Config { return Config{Worker: testWorker} }
