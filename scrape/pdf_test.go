package scrape

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

var priceList = testnet.PDF("Price list",
	testnet.PDFText(50, 800, 24, "Bakery")+testnet.PDFText(50, 750, 10, "Rye loaf")+testnet.PDFText(300, 750, 10, "€4.20")+
		testnet.PDFText(50, 735, 10, "White loaf")+testnet.PDFText(300, 735, 10, "€3.10"),
	testnet.PDFText(50, 800, 10, "Call 0113 496 0123"))

// pdfSite serves PDF files under several names.
func pdfSite(w http.ResponseWriter, r *http.Request) {
	send := func(media string, body []byte) {
		w.Header().Set("Content-Type", media)
		w.Write(body)
	}
	switch r.URL.Path {
	case "/":
		testnet.Page(`<title>Home</title>%s<a href="/prices.pdf">Prices</a> <a href="/download?id=1">Same</a> <a href="/about">About</a> <a href="/x.zip">Zip</a>`, words)(w, r)
	case "/about":
		testnet.Page("%s", words)(w, r)
	case "/prices.pdf", "/download":
		send("application/pdf", priceList)
	case "/stored.PDF":
		send("application/octet-stream", priceList)
	case "/data.bin":
		send("application/octet-stream", priceList)
	case "/other.pdf":
		send("application/octet-stream", []byte("no PDF at all"))
	case "/unnamed":
		send("", priceList)
	case "/misnamed":
		send("text/html", priceList)
	case "/scan.pdf":
		send("application/pdf", testnet.PDF("", testnet.PDFPicture))
	case "/part.pdf":
		send("application/pdf", testnet.PDF("", testnet.PDFText(50, 700, 10, "Rye 4.20"), testnet.PDFPicture))
	case "/blank.pdf":
		send("application/pdf", testnet.PDF("", ""))
	case "/broken.pdf":
		send("application/pdf", []byte("%PDF-1.7\n\x00\x01"))
	case "/stops.pdf":
		w.Header().Set("Content-Length", "100000")
		send("application/pdf", priceList)
	default:
		http.NotFound(w, r)
	}
}

func TestPDF(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(pdfSite))
	s := newScraper(t, n, Config{})
	req := NewRequest("http://a.example/prices.pdf")
	req.Formats = slices.DeleteFunc(slices.Clone(Formats), func(f Format) bool { return f == Screenshot })
	req.Expect.Contains = []string{"rye loaf"}
	r := get(t, s, req)
	if !r.OK || r.ContentType != "application/pdf" || r.Engine != HTTP || outcomes(r) != "http:ok" {
		t.Fatalf("got %+v, %v", r, r.Error)
	}
	const want = "# Bakery\n\n| Rye loaf | €4.20 |\n|---|---|\n| White loaf | €3.10 |\n\n* * *\n\nCall 0113 496 0123"
	if *r.Markdown != want || !strings.Contains(*r.Text, "White loaf\t€3.10") || !strings.HasPrefix(*r.HTML, "<h1>Bakery</h1>") {
		t.Errorf("got %q, %q, %q", *r.Markdown, *r.Text, *r.HTML)
	}
	if r.Metadata.Title != "Price list" || r.Metadata.Author != "Mill Bakery" || len(r.Tables) != 1 || *r.RawHTML != "" || len(r.Warnings) != 0 {
		t.Errorf("got %+v, %+v, %q, %v", r.Metadata, r.Tables, *r.RawHTML, r.Warnings)
	}
	for path, want := range map[string]fault.Code{
		"/stored.PDF": "", "/misnamed": "", "/unnamed": "", "/data.bin": fault.UnsupportedContent, "/other.pdf": fault.UnsupportedContent, "/scan.pdf": fault.EmptyPage, "/blank.pdf": fault.EmptyPage,
		"/broken.pdf": fault.UnsupportedContent, "/stops.pdf": fault.TooLarge,
	} {
		if r := get(t, s, NewRequest("http://a.example"+path)); code(r) != want || r.OK && !strings.Contains(*r.Markdown, "€4.20") {
			t.Errorf("%s: got %v", path, r.Error)
		}
	}
	if r := get(t, s, NewRequest("http://a.example/scan.pdf")); !strings.Contains(r.Error.Message, "no text layer") {
		t.Errorf("got %v", r.Error)
	}
	if r := get(t, s, NewRequest("http://a.example/part.pdf")); !r.OK || warned(r) != "pages_without_text" || r.Warnings[0].Count != 1 {
		t.Errorf("got %v, %v", r.Warnings, r.Error)
	}
	small := NewRequest("http://a.example/prices.pdf")
	small.MaxBytes = 500
	if r := get(t, s, small); code(r) != fault.TooLarge || !strings.Contains(r.Error.Message, "max_bytes") {
		t.Errorf("got %v", r.Error)
	}
	lacks := NewRequest("http://a.example/prices.pdf")
	lacks.Expect.Contains = []string{"croissant"}
	if r := get(t, s, lacks); code(r) != fault.Incomplete || r.Markdown == nil || outcomes(r) != "http:incomplete" {
		t.Errorf("got %v, %s", r.Error, outcomes(r))
	}
	if got := askModel(t, n, Config{}, "http://a.example/prices.pdf"); !strings.Contains(got, "White loaf | €3.10") {
		t.Errorf("the model got %s", got)
	}
	batch := BatchRequest{URLs: []string{"http://a.example/prices.pdf", "http://a.example/stored.PDF"}, Options: DefaultOptions()}
	if err := s.Batch(t.Context(), batch, func(r BatchResult) error {
		if !r.OK || !strings.Contains(*r.Markdown, "€3.10") {
			t.Errorf("in a batch: %v", r.Error)
		}
		return nil
	}); err != nil {
		t.Error(err)
	}
}

func TestBrowserAndPDF(t *testing.T) {
	c := withBrowsers(t)
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(pdfSite))
	req := NewRequest("http://a.example/prices.pdf")
	req.Render = Always
	if r := get(t, newScraper(t, n, c), req); code(r) != fault.UnsupportedContent {
		t.Errorf("got %v, %s, %+v", r.Error, outcomes(r), r)
	}
}

func TestCrawlReadsPDFsWhenAsked(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(pdfSite))
	s := newScraper(t, n, Config{})
	for _, asked := range []bool{false, true} {
		req := NewCrawlRequest("http://a.example/")
		req.IncludePDFs = asked
		var got []string
		if _, err := s.Crawl(t.Context(), req, func(r CrawlResult) error {
			got = append(got, strings.TrimPrefix(r.URL, "http://a.example")+" "+string(code(&r.Result)))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		want := []string{"/ ", "/about ", "/download?id=1 unsupported_content"}
		if asked {
			want = []string{"/ ", "/about ", "/download?id=1 ", "/prices.pdf "}
		}
		if !slices.Equal(got, want) {
			t.Errorf("asked %v: got %q", asked, got)
		}
	}
}

// TestHostilePDFs reads a file that takes too long, and then a good one.
func TestHostilePDFs(t *testing.T) {
	n := testnet.New(t)
	n.Serve(t, "a.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		switch r.URL.Path {
		case "/slow.pdf": // a million small texts on each page
			w.Write(testnet.PDF("", slices.Repeat([]string{strings.Repeat("BT /F 1 Tf 1 1 Td (abcdefghij klmnopqrst) Tj ET\n", 60_000)}, 5)...))
		case "/ok.pdf":
			w.Write(priceList)
		default:
			io.WriteString(w, "")
		}
	}))
	s := newScraper(t, n, Config{})
	req := NewRequest("http://a.example/slow.pdf")
	req.TimeoutMS, req.MaxBytes, req.RespectRobots = 1000, 20_000_000, false
	if r := get(t, s, req); r.OK || code(r) != fault.Timeout && code(r) != fault.TooLarge || r.Usage.DurationMS > 4000 {
		t.Errorf("got %v after %d ms", r.Error, r.Usage.DurationMS)
	}
	if r := get(t, s, NewRequest("http://a.example/ok.pdf")); !r.OK {
		t.Errorf("the next file: %v", r.Error)
	}
}
