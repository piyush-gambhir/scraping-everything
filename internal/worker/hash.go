package worker

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

// Hash stands for the texts of a page in their order. White space does not count, because a site changes
// it without a reader noticing. Everything else does, down to a decimal point. The key is what the texts
// depend on besides the page. Without any text the hash is empty: two pages without one are not the same.
func Hash(key string, texts ...string) string {
	h := sha256.New()
	h.Write([]byte(key))
	var words []byte
	empty := true
	for _, text := range texts {
		words = append(words[:0], 0)
		for word := range strings.FieldsFuncSeq(text, page.IsSpace) {
			words = append(append(words, word...), ' ')
			empty = false
		}
		h.Write(words)
	}
	if empty {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// hash is Hash for the main text of a page, if a format was asked for, and what the selectors match.
func (job *Job) hash(out *Content, main func() string) string {
	var texts []string
	if len(job.Formats) > 0 {
		texts = append(texts, main())
	}
	key := job.HashKey
	for _, name := range slices.Sorted(maps.Keys(out.Selectors)) {
		if len(out.Selectors) > 1 {
			// So that a text which moves from one name to another counts. With one name it cannot.
			key += "/" + strconv.Itoa(len(out.Selectors[name]))
		}
		texts = append(texts, out.Selectors[name]...)
	}
	return Hash(key, texts...)
}
