package robots

import "strings"

// NoIndex reports whether robots directives ask us not to list a page. Values are those of X-Robots-Tag headers, or the
// contents of robots meta tags. A header may name the bot that the directives after it are for. Those for others do not count.
func NoIndex(values []string, token string) bool {
	for _, value := range values {
		for line := range strings.SplitSeq(value, "\n") { // browsers join headers of one name like this
			ours := true
			for part := range strings.SplitSeq(line, ",") {
				if name, rest, ok := strings.Cut(part, ":"); ok {
					switch name = strings.ToLower(strings.TrimSpace(name)); name {
					case "unavailable_after", "max-snippet", "max-image-preview", "max-video-preview":
						continue // a directive with a value
					}
					ours, part = strings.EqualFold(name, token), rest
				}
				for _, directive := range strings.Fields(part) {
					if ours && (strings.EqualFold(directive, "noindex") || strings.EqualFold(directive, "none")) {
						return true
					}
				}
			}
		}
	}
	return false
}
