package worker

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
	"github.com/piyush-gambhir/scraping-everything/internal/pdf"
)

// smallestCut is where cutting a page ends. One that is too much in so little text was made to be.
const smallestCut = 1 << 20

// work is do for a page of any size. If it is too much, the page is cut in half and tried again,
// because the start of a long page is worth more than an error.
func work(job *Job, source string) *Answer {
	if job.PDF {
		return workPDF(job, source)
	}
	cut := false
	for {
		answer := do(job, source)
		// A start without text says nothing about the page: a script may have been cut in the middle.
		if cut && answer.Refusal == nil && (answer.Characters == 0 || answer.Shell) || job.MaxAnswer > 0 && Weigh(answer) > job.MaxAnswer {
			answer = &Answer{Refusal: fault.New(fault.TooLarge, "the page's content is longer than we take on")}
		}
		answer.Cut = cut || answer.Cut
		if answer.Refusal == nil || answer.Refusal.Code != fault.TooLarge || len(source)/2 < smallestCut {
			return answer
		}
		source, cut = Cut(source, len(source)/2)
	}
}

// workPDF is work for a PDF file. It becomes a page without menus, and then it is one like any other.
func workPDF(job *Job, source string) (answer *Answer) {
	defer func() {
		if p := recover(); p != nil {
			answer = &Answer{Panic: fmt.Sprintf("panic: %v", p)}
		}
	}()
	file, err := pdf.Read([]byte(source))
	if f, ok := errors.AsType[*fault.Error](err); ok {
		return &Answer{Refusal: f}
	} else if err != nil {
		return &Answer{Panic: err.Error()}
	}
	asPage := *job
	asPage.PDF, asPage.MainContent, asPage.EvenShell = false, false, true
	answer = work(&asPage, file.HTML)
	answer.Cut = answer.Cut || file.Cut
	if file.Pictures > 0 && answer.Refusal == nil {
		answer.Warnings = append(answer.Warnings, page.Warning{
			Code: page.PagesWithoutText, Message: "some pages of the PDF are only pictures, and we do not read text from those", Count: file.Pictures})
	}
	return answer
}

// Weigh is about how many bytes a value takes, in memory or as JSON, whichever is more. A page can
// hold a million things with next to nothing in them, so the length of the texts says little.
func Weigh(value any) int { return weigh(reflect.ValueOf(value)) }

func weigh(v reflect.Value) int {
	size := 16
	switch v.Kind() {
	case reflect.String:
		size += escaped(v.String())
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			size += weigh(v.Elem())
		}
	case reflect.Slice:
		size += 8
		for i := range v.Len() {
			size += weigh(v.Index(i))
		}
	case reflect.Map:
		if v.Len() > 0 {
			size += 300 // even for a single key
		}
		for key, item := range v.Seq2() {
			size += weigh(key) + weigh(item) + 32
		}
	case reflect.Struct:
		for i := range v.NumField() {
			// The rest is not for JSON. It can be the cause of an error, and lead anywhere.
			if f := v.Field(i); f.CanInterface() {
				size += weigh(f)
			}
		}
	}
	return size
}

// escaped is how long a text is in JSON.
func escaped(s string) int {
	size := len(s) + 3*strings.Count(s, "\u2028") + 3*strings.Count(s, "\u2029")
	for i := range len(s) {
		switch c := s[i]; {
		case c == '"', c == '\\', c == '\n', c == '\t', c == '\r':
			size++
		case c < ' ':
			size += 5
		}
	}
	return size
}
