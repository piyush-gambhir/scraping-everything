package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/testnet"
)

func read(t *testing.T, pages ...string) string {
	t.Helper()
	f, err := Read(testnet.PDF("Prices", pages...))
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(f.HTML, "<body>")
	return body
}

func TestLayout(t *testing.T) {
	text := testnet.PDFText
	const long = "We bake bread every morning from six, and sell it until it is"
	for name, tc := range map[string]struct{ page, want string }{
		"heading and lines": {
			text(50, 800, 24, "Bakery") + text(50, 750, 10, "12 Mill Street") + text(50, 738, 10, "Leeds"),
			"<h1>Bakery</h1><p>12 Mill Street<br>Leeds</p>"},
		"levels": {
			text(50, 800, 24, "Bakery") + text(50, 750, 16, "Bread") + text(50, 730, 10, "Rye from the oven") + text(50, 700, 16, "Cakes") + text(50, 680, 10, "Plum & apple"),
			"<h1>Bakery</h1><h2>Bread</h2><p>Rye from the oven</p><h2>Cakes</h2><p>Plum &amp; apple</p>"},
		"wrapped sentence": {
			text(50, 700, 10, long) + text(50, 688, 10, "gone. Our rye keeps."),
			"<p>" + long + " gone. Our rye keeps.</p>"},
		"divided words": {
			text(50, 700, 10, "The loaf in the docu-") + text(50, 688, 10, "ment, and form SS-") + text(50, 676, 10, "5 too"),
			"<p>The loaf in the document, and form SS-5 too</p>"},
		"large text is no heading": {
			text(50, 700, 16, "Open every day but Monday.") + text(50, 600, 10, "Call us before you come to the bakery in the mill"),
			"<p>Open every day but Monday.</p><p>Call us before you come to the bakery in the mill</p>"},
		"table": {
			text(50, 700, 10, "Rye") + text(200, 700, 10, "500 g") + text(300, 700, 10, "€4.20") +
				text(50, 685, 10, "White") + text(300, 685, 10, "€3.10") +
				text(50, 670, 10, "Seeds") + text(200, 670, 10, "750 g") + text(300, 670, 10, "€5.00"),
			"<table><tr><td>Rye</td><td>500 g</td><td>€4.20</td></tr><tr><td>White</td><td></td><td>€3.10</td></tr><tr><td>Seeds</td><td>750 g</td><td>€5.00</td></tr></table>"},
		"prices drawn after the products": {
			text(50, 700, 10, "Rye loaf") + text(50, 685, 10, "White loaf") + text(300, 700, 10, "€4.20") + text(300, 685, 10, "€3.10"),
			"<table><tr><td>Rye loaf</td><td>€4.20</td></tr><tr><td>White loaf</td><td>€3.10</td></tr></table>"},
		"two columns of text": {
			text(50, 700, 10, "Left one") + text(50, 688, 10, "left two") + text(300, 700, 10, "Right one") + text(300, 688, 10, "right two"),
			"<p>Left one<br>left two</p><p>Right one<br>right two</p>"},
		"wide letters": {
			"BT /F 10 Tf 5 Tc 50 700 Td (\\20055 / \\20085) Tj ET\n",
			"<p>€55 / €85</p>"},
		"single numbers": {
			text(50, 700, 10, "1  2  3  4  5  6  7"),
			"<p>1 2 3 4 5 6 7</p>"},
		"a price ends its line": {
			text(50, 700, 10, "Petit filet with mashed potato and vegetables €28 (small)") + text(50, 688, 10, "Duck leg"),
			"<p>Petit filet with mashed potato and vegetables €28 (small)<br>Duck leg</p>"},
	} {
		if got := read(t, tc.page); got != tc.want {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, tc.want)
		}
	}
	if got := read(t, text(50, 700, 10, "One"), "", text(50, 700, 10, "Three")); got != "<p>One</p><hr><p>Three</p>" {
		t.Errorf("pages: got %s", got)
	}
}

// TestCellWithoutAWidth is a row from a damaged file, which once was a panic.
func TestCellWithoutAWidth(t *testing.T) {
	at := func(left, right, y float64) cell { return cell{text: "x", box: box{left, y + 8, right, y}, size: 10} }
	rows := columns([]line{
		{cells: []cell{at(50, 70, 700), at(150, 150, 700), at(300, 320, 700)}},
		{cells: []cell{at(50, 70, 685), at(300, 320, 685)}},
	})
	if len(rows) != 2 || rows[0][1] != "x" || rows[1][1] != "" || rows[1][2] != "x" {
		t.Errorf("got %q", rows)
	}
}

func TestFilesWithoutText(t *testing.T) {
	locked, err := os.ReadFile("testdata/locked.pdf")
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		file []byte
		code fault.Code
		says string
	}{
		"scan":    {testnet.PDF("", testnet.PDFPicture, testnet.PDFPicture), fault.EmptyPage, "no text layer"},
		"locked":  {locked, fault.UnsupportedContent, "password"},
		"broken":  {[]byte("%PDF-1.7\n\x00\x01\x02\x03 1 0 obj"), fault.UnsupportedContent, "broken"},
		"nothing": {nil, fault.UnsupportedContent, "broken"},
	} {
		_, err := Read(tc.file)
		if f := fault.From(err, fault.Internal); err == nil || f.Code != tc.code || !strings.Contains(f.Message, tc.says) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	f, err := Read(testnet.PDF("", testnet.PDFPicture, testnet.PDFText(50, 700, 10, "Rye 4.20")))
	if err != nil || f.Pictures != 1 || !strings.Contains(f.HTML, "Rye") {
		t.Errorf("a file with one scanned page: %+v, %v", f, err)
	}
}

func TestPagesAreLimited(t *testing.T) {
	pages := make([]string, MaxPages+1)
	for i := range pages {
		pages[i] = testnet.PDFText(50, 700, 10, "Page")
	}
	f, err := Read(testnet.PDF("", pages...))
	if err != nil || !f.Cut || strings.Count(f.HTML, "Page") != MaxPages {
		t.Errorf("got %v", err)
	}
}

// TestBomb has a page that is 2 GB long when it is unpacked.
func TestBomb(t *testing.T) {
	var packed bytes.Buffer
	z, _ := zlib.NewWriterLevel(&packed, zlib.BestSpeed)
	for part := make([]byte, 1<<20); packed.Len() < 2<<20; {
		z.Write(part)
	}
	z.Close()
	file := bytes.Replace(testnet.PDF("", packed.String()), []byte("<< /Length"), []byte("<< /Filter /FlateDecode /Length"), 1)
	if f, err := Read(file); err == nil && !f.Cut && strings.Contains(f.HTML, "<p>") {
		t.Errorf("got %.100s", f.HTML)
	}
	if _, err := Read(testnet.PDF("", testnet.PDFText(50, 700, 10, "Rye 4.20"))); err != nil {
		t.Errorf("the next file: %v", err)
	}
}

// TestDamagedFiles changes bytes of a good file. Whatever comes out, it has to come out.
func TestDamagedFiles(t *testing.T) {
	good := testnet.PDF("Prices", testnet.PDFText(50, 700, 10, "Rye 4.20"), testnet.PDFText(50, 700, 10, "White 3.10"))
	r := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		bad := append([]byte(nil), good...)
		for range 1 + r.IntN(20) {
			bad[r.IntN(len(bad))] = byte(r.IntN(256))
		}
		if _, err := Read(bad[:r.IntN(len(bad))+1]); err != nil && fault.From(err, fault.Internal).Code == fault.Internal {
			t.Errorf("got %v", err)
		}
	}
}

// BenchmarkRead reads a price list of 20 full pages.
func BenchmarkRead(b *testing.B) {
	var pages []string
	for i := range 20 {
		page := testnet.PDFText(60, 780, 20, "Price list")
		for row := range 45 {
			y := float64(740 - row*15)
			page += testnet.PDFText(60, y, 10, fmt.Sprintf("Loaf %d of page %d", row, i+1)) + testnet.PDFText(400, y, 10, fmt.Sprintf("€%d.50", row+i))
		}
		pages = append(pages, page)
	}
	file := testnet.PDF("Price list", pages...)
	if _, err := Read(file); err != nil { // the first one waits for the parser
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Read(file); err != nil {
			b.Fatal(err)
		}
	}
}
