package robots

import (
	"bytes"
	"math"
	"strconv"
	"strings"
	"time"
)

// maxCrawlDelay keeps an absurd number from overflowing.
const maxCrawlDelay = 24 * time.Hour

// rule is one "allow" or "disallow" line. The pattern is in canonical form.
type rule struct {
	allow   bool
	pattern string
}

// file is a robots.txt as RFC 9309 reads it, for one product token.
type file struct {
	rules      []rule
	crawlDelay time.Duration
	sitemaps   []string
}

// parseFile keeps the groups that name the token, or the groups for "*" if none does.
func parseFile(body []byte, token string) file {
	var named, everyone, out file
	var isNamed, forNamed, forEveryone bool
	inNames := false // whether the group is still at its user-agent lines
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	for line := range strings.FieldsFuncSeq(string(body), func(r rune) bool { return r == '\n' || r == '\r' }) {
		line, _, _ = strings.Cut(line, "#")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		into := func(change func(*file)) {
			if forNamed {
				change(&named)
			}
			if forEveryone {
				change(&everyone)
			}
		}
		switch key {
		case "user-agent":
			if !inNames {
				inNames, forNamed, forEveryone = true, false, false
			}
			name, _, _ := strings.Cut(value, "/")
			name, _, _ = strings.Cut(name, " ")
			forNamed = forNamed || strings.EqualFold(name, token)
			forEveryone = forEveryone || name == "*"
			isNamed = isNamed || forNamed
		case "allow", "disallow":
			inNames = false
			if value != "" {
				into(func(f *file) { f.rules = append(f.rules, rule{key == "allow", canonical(value, true)}) })
			}
		// These are not part of the standard, so they do not end a group.
		case "crawl-delay":
			if delay := parseDelay(value); delay > 0 {
				into(func(f *file) { f.crawlDelay = max(f.crawlDelay, delay) })
			}
		case "sitemap":
			out.sitemaps = append(out.sitemaps, value)
		}
	}
	group := everyone
	if isNamed {
		group = named
	}
	out.rules, out.crawlDelay = group.rules, group.crawlDelay
	return out
}

func parseDelay(text string) time.Duration {
	seconds, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(seconds) || seconds < 0 {
		return 0
	}
	return time.Duration(min(seconds, maxCrawlDelay.Seconds()) * float64(time.Second))
}

// allowed finds the longest rule that matches. Allow wins a tie, and what no rule names is allowed.
func allowed(rules []rule, path string) bool {
	path = canonical(path, false)
	allow, longest := true, -1
	for _, r := range rules {
		n := len(r.pattern)
		if (n > longest || n == longest && r.allow) && matches(r.pattern, path) {
			allow, longest = r.allow, n
		}
	}
	return allow
}

// matches compares from the first character on. "*" stands for anything and "$" for the end.
func matches(pattern, path string) bool {
	pattern, toEnd := strings.CutSuffix(pattern, "$")
	first, rest, more := strings.Cut(pattern, "*")
	path, ok := strings.CutPrefix(path, first)
	for ok && more {
		var part string
		part, rest, more = strings.Cut(rest, "*")
		if !more && toEnd {
			return strings.HasSuffix(path, part)
		}
		_, path, ok = strings.Cut(path, part)
	}
	return ok && (!toEnd || path == "")
}

// canonical writes a path or a pattern so that the same address is always the same text, whatever was
// percent-encoded. In a pattern, a bare "*" and a "$" at the end keep their meaning. An escaped character
// that has a meaning in addresses stays escaped, because "/a%2Fb" and "/a/b" are two pages. Those in inQuery
// have none after the "?", and RFC 9309 has an example with them.
func canonical(s string, pattern bool) string {
	const hex = "0123456789ABCDEF"
	const inQuery = ":/?@"
	var b strings.Builder
	query := false
	for i := 0; i < len(s); i++ {
		c, escaped := s[i], false
		if c == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				c, escaped = byte(v), true
				i += 2
			}
		}
		switch {
		case pattern && !escaped && (c == '*' || c == '$' && i == len(s)-1),
			isUnreserved(c),
			isReserved(c) && (!escaped || query && strings.IndexByte(inQuery, c) >= 0):
			b.WriteByte(c)
		default:
			b.Write([]byte{'%', hex[c>>4], hex[c&15]})
		}
		query = query || c == '?' && !escaped
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0
}

// isReserved leaves out "*" and "$", which mean something else in a pattern.
func isReserved(c byte) bool { return strings.IndexByte(":/?@!&'()+,;=[]", c) >= 0 }
