// Package pdf turns a PDF file with text in it into simple HTML, so that the rest of the program can treat
// it as a page. The parser is PDFium, compiled to WebAssembly. It has no files, network or clock to reach,
// and a fault in it cannot touch our memory. It can still take too long, so run it in a worker process.
package pdf

import (
	"context"
	"errors"
	"io"
	"math"
	"runtime/debug"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
)

const (
	// MaxPages is how many pages of a file are read.
	MaxPages = 300
	// maxMemory is what the parser may take for one file, in pages of 64 KB.
	maxMemory = 256 << 20 / (64 << 10)
	// maxCharacters is how many characters of a file are read. A character comes with its place and font.
	maxCharacters = 2_000_000
)

// File is what was in a PDF.
type File struct {
	HTML string
	// Cut is true when pages are missing, because there are too many or they are broken.
	Cut bool
	// Pictures is how many pages show something, but have no text.
	Pictures int
}

// parser compiles PDFium on first use, which takes about a second. The process keeps it.
var parser = sync.OnceValues(func() (pdfium.Pool, error) {
	ctx := experimental.WithCompilationWorkers(context.Background(), 2)
	defer debug.FreeOSMemory() // loading it takes much more than keeping it
	return webassembly.Init(webassembly.Config{
		Context: ctx, MaxTotal: -1, FSConfig: wazero.NewFSConfig(), Stdout: io.Discard, Stderr: io.Discard,
		RuntimeConfig: wazero.NewRuntimeConfig().WithMemoryLimitPages(maxMemory).
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling),
	})
})

// Read reads a file. An error that is a fault says what is wrong with the file.
func Read(source []byte) (*File, error) {
	pool, err := parser()
	if err != nil {
		return nil, err
	}
	// Every file gets a parser with fresh memory.
	p, err := pool.GetInstance(time.Minute)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	open, err := p.OpenDocument(&requests.OpenDocument{File: &source})
	switch {
	case errors.Is(err, pdfiumerrors.ErrPassword), errors.Is(err, pdfiumerrors.ErrSecurity):
		return nil, fault.New(fault.UnsupportedContent, "the PDF is locked with a password")
	case err != nil:
		return nil, broken()
	}
	count, err := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: open.Document})
	if err != nil {
		return nil, broken()
	}
	out := &File{Cut: count.PageCount > MaxPages}
	var pages [][]line
	characters := 0
	for i := range min(count.PageCount, MaxPages) {
		at := requests.Page{ByIndex: &requests.PageByIndex{Document: open.Document, Index: i}}
		text, err := p.GetPageTextStructured(&requests.GetPageTextStructured{
			Page: at, Mode: requests.GetPageTextStructuredModeChars, CollectFontInformation: true,
		})
		if err != nil {
			out.Cut = true
			continue
		}
		if characters += len(text.Chars); characters > maxCharacters {
			out.Cut = true
			break
		}
		chars := make([]char, 0, len(text.Chars))
		for _, c := range text.Chars {
			r, _ := utf8.DecodeRuneInString(c.Text)
			b := c.PointPosition
			chars = append(chars, char{r, box{b.Left, b.Top, b.Right, b.Bottom}, math.Round(c.FontInformation.RenderedSize*2) / 2})
		}
		lines := layout(chars)
		if len(lines) == 0 {
			if objects, err := p.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: at}); err == nil && objects.Count > 0 {
				out.Pictures++
			}
			continue
		}
		pages = append(pages, lines)
	}
	switch {
	case len(pages) > 0:
	case out.Pictures > 0:
		return nil, fault.New(fault.EmptyPage, "the PDF has no text layer. It is probably a scan, and we do not read text from pictures")
	case out.Cut || count.PageCount == 0:
		return nil, broken()
	}
	var title, author string
	if info, err := p.GetMetaData(&requests.GetMetaData{Document: open.Document, Tags: &[]string{"Title", "Author"}}); err == nil && len(info.Tags) == 2 {
		title, author = info.Tags[0].Value, info.Tags[1].Value
	}
	out.HTML = write(title, author, pages)
	return out, nil
}

func broken() error { return fault.New(fault.UnsupportedContent, "the PDF is broken") }

func isSpace(r rune) bool { return unicode.IsSpace(r) || r == 0 }
