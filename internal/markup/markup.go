// Package markup looks at HTML before it is parsed, for what makes the parser slow.
package markup

import "strings"

// maxMerges is far above what real pages need: 100 body tags with 1000 different attributes make 100,000.
const maxMerges = 4_000_000

// maxRead is how many bytes of tags are looked at. A page is 20 MB at most.
const maxRead = 64 << 20

// ManyMerges reports whether html and body tags come so often, and with so many attributes, that the parser would
// spend seconds on them. A page has one of each. Of every other one, the parser adds the attributes to the first, and
// looks at all that are there each time.
//
// It counts tags wherever they are, also in scripts, because only the parser knows what is one.
func ManyMerges(source string) bool {
	tags, read, names := 0, 0, map[string]bool{}
	for rest := source; ; {
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			return false
		}
		if rest = rest[start+1:]; len(rest) < 5 || !strings.EqualFold(rest[:4], "html") && !strings.EqualFold(rest[:4], "body") ||
			strings.IndexByte(space+"/>", rest[4]) < 0 {
			continue
		}
		rest = rest[4:]
		tags++
		// The search goes on right after the name, because what looks like the end of this tag in a script may hide others.
		// So a page of such tags without an end would be read again and again, and what was read counts too.
		if read += collect(rest, names); read > maxRead || tags*len(names) > maxMerges {
			return true
		}
	}
}

const space = "\t\n\f\r "

// collect adds the names of a tag's attributes, and returns how long the tag is.
func collect(s string, names map[string]bool) int {
	for i := 0; ; {
		for i < len(s) && strings.IndexByte(space+"/", s[i]) >= 0 {
			i++
		}
		if i == len(s) || s[i] == '>' {
			return i
		}
		start := i
		for i++; i < len(s) && strings.IndexByte(space+"/>=", s[i]) < 0; {
			i++
		}
		names[strings.ToLower(s[start:i])] = true
		at := i
		for at < len(s) && strings.IndexByte(space, s[at]) >= 0 {
			at++
		}
		if at == len(s) || s[at] != '=' {
			continue
		}
		for i = at + 1; i < len(s) && strings.IndexByte(space, s[i]) >= 0; {
			i++
		}
		if i < len(s) && (s[i] == '"' || s[i] == '\'') {
			end := strings.IndexByte(s[i+1:], s[i])
			if end < 0 {
				return len(s) // the tag never ends
			}
			i += end + 2
			continue
		}
		for i < len(s) && strings.IndexByte(space+">", s[i]) < 0 {
			i++
		}
	}
}
