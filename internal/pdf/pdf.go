// Package pdf turns a PDF file with text in it into simple HTML, so that the rest of the program can treat
// it as a page. The parser is PDFium, compiled to WebAssembly. It has no files, network or clock to reach,
// and a fault in it cannot touch our memory. It can still take too long, so run it in a worker process.
package pdf

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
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

// Prepared is where the images keep the parser as machine code. Making that takes 1.7 seconds of processor time and
// 390 MB, and loading it 0.05 seconds and 50 MB. What is in there runs, so nobody who cannot replace the program
// itself may be able to write to it.
const Prepared = "/usr/local/share/scrape/pdfium"

// Prepare writes the parser as machine code to a folder. It fits this version of the program, and processors with the
// same abilities as this one.
func Prepare(folder string) error {
	pool, err := load(folder)
	if err != nil {
		return err
	}
	defer pool.Close()
	if files, _ := filepath.Glob(filepath.Join(folder, "*", "*")); len(files) == 0 {
		return fmt.Errorf("nothing could be written to %s", folder)
	}
	return nil
}

// parser is PDFium, ready on first use. The process keeps it.
var parser = sync.OnceValues(func() (pdfium.Pool, error) {
	if _, err := os.Stat(Prepared); err == nil {
		if pool, err := load(Prepared); err == nil {
			return pool, nil
		}
	}
	return load("")
})

// load makes the parser ready, with the help of what is in the folder. What is not there is made, and written to it.
func load(folder string) (pdfium.Pool, error) {
	ctx := experimental.WithCompilationWorkers(context.Background(), 2)
	defer debug.FreeOSMemory() // loading it takes much more than keeping it
	config := webassembly.Config{
		Context: ctx, MaxTotal: -1, FSConfig: wazero.NewFSConfig(), Stdout: io.Discard, Stderr: io.Discard,
		RuntimeConfig: wazero.NewRuntimeConfig().WithMemoryLimitPages(maxMemory).
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling),
	}
	if folder != "" {
		cache, err := wazero.NewCompilationCacheWithDir(folder)
		if err != nil {
			return nil, err
		}
		config.RuntimeConfig = config.RuntimeConfig.WithCompilationCache(cache)
	}
	pool, err := webassembly.Init(config)
	if err != nil && folder != "" {
		// If it was made and could only not be written, it is still in memory.
		return webassembly.Init(config)
	}
	return pool, err
}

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
		chars, err := charsOn(p, at)
		if err != nil {
			out.Cut = true
			continue
		}
		if characters += len(chars); characters > maxCharacters {
			out.Cut = true
			break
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

// charsOn returns the characters of a page, each with its place and size.
func charsOn(p pdfium.Pdfium, at requests.Page) ([]char, error) {
	text, err := p.GetPageTextStructured(&requests.GetPageTextStructured{Page: at, Mode: requests.GetPageTextStructuredModeChars})
	if err != nil {
		return nil, err
	}
	// CollectFontInformation would give the size too, but takes longer, because it asks for the name of the font
	// of every character.
	page, err := p.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: at})
	if err != nil {
		return nil, err
	}
	defer p.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: page.TextPage})
	chars := make([]char, 0, len(text.Chars))
	for i, c := range text.Chars {
		font, err := p.FPDFText_GetFontSize(&requests.FPDFText_GetFontSize{TextPage: page.TextPage, Index: i})
		if err != nil {
			return nil, err
		}
		size := font.FontSize
		if m, err := p.FPDFText_GetMatrix(&requests.FPDFText_GetMatrix{TextPage: page.TextPage, Index: i}); err == nil {
			c, d := float64(m.Matrix.C), float64(m.Matrix.D)
			size *= math.Sqrt(c*c + d*d)
		}
		r, _ := utf8.DecodeRuneInString(c.Text)
		b := c.PointPosition
		chars = append(chars, char{r, box{b.Left, b.Top, b.Right, b.Bottom}, math.Round(size*2) / 2})
	}
	return chars, nil
}

func broken() error { return fault.New(fault.UnsupportedContent, "the PDF is broken") }

func isSpace(r rune) bool { return unicode.IsSpace(r) || r == 0 }
