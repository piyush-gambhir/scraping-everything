// Package weburl reads and writes addresses the way browsers do: https://url.spec.whatwg.org.
//
// net/url follows RFC 3986 instead. It refuses many addresses that every browser opens, and leaves others as
// they are written, so that one page has several names. Use this package to compare the links of a page.
package weburl

import (
	"errors"
	"strconv"
	"strings"
)

// ErrInvalid is returned for what no browser takes as an address.
var ErrInvalid = errors.New("not an address")

// URL is an address in its parts. All of them are written as in the address, so they are ASCII.
type URL struct {
	Scheme             string // without the colon
	Username, Password string
	// Host is a name, an IPv4 address or an IPv6 address in brackets. HasHost is false for addresses such as
	// mailto:, which have none.
	Host    string
	HasHost bool
	// Port is empty when it is the usual one of the scheme.
	Port string
	// Path is all that follows the scheme if Opaque is true, as in mailto:.
	Path   string
	Opaque bool
	// Query and Fragment are without their "?" and "#".
	Query       string
	HasQuery    bool
	Fragment    string
	HasFragment bool
}

func defaultPort(scheme string) (port string, special bool) {
	switch scheme {
	case "http", "ws":
		return "80", true
	case "https", "wss":
		return "443", true
	case "ftp":
		return "21", true
	case "file":
		return "", true
	}
	return "", false
}

// Special reports whether the scheme is one that browsers treat as an address of a server or a file.
func (u *URL) Special() bool { _, ok := defaultPort(u.Scheme); return ok }

// Hostname is Host without brackets.
func (u *URL) Hostname() string {
	return strings.TrimSuffix(strings.TrimPrefix(u.Host, "["), "]")
}

// HostPort is the host with its port, if that is not the usual one.
func (u *URL) HostPort() string {
	if u.Port == "" {
		return u.Host
	}
	return u.Host + ":" + u.Port
}

// String writes the whole address.
func (u *URL) String() string {
	var b strings.Builder
	b.Grow(len(u.Scheme) + len(u.Host) + len(u.Path) + len(u.Query) + len(u.Fragment) + 12)
	b.WriteString(u.Scheme)
	b.WriteByte(':')
	if u.HasHost {
		b.WriteString("//")
		if u.Username != "" || u.Password != "" {
			b.WriteString(u.Username)
			if u.Password != "" {
				b.WriteByte(':')
				b.WriteString(u.Password)
			}
			b.WriteByte('@')
		}
		b.WriteString(u.Host)
		if u.Port != "" {
			b.WriteByte(':')
			b.WriteString(u.Port)
		}
	} else if !u.Opaque && strings.HasPrefix(u.Path, "//") {
		b.WriteString("/.")
	}
	b.WriteString(u.Path)
	if u.HasQuery {
		b.WriteByte('?')
		b.WriteString(u.Query)
	}
	if u.HasFragment {
		b.WriteByte('#')
		b.WriteString(u.Fragment)
	}
	return b.String()
}

// Parse reads an address. A relative one is an error.
func Parse(raw string) (*URL, error) { return parse(raw, nil) }

// Parse reads an address that may be relative to u.
func (u *URL) Parse(ref string) (*URL, error) { return parse(ref, u) }

func parse(raw string, base *URL) (*URL, error) {
	raw = strings.TrimFunc(raw, func(r rune) bool { return r <= ' ' })
	if strings.ContainsAny(raw, "\t\n\r") {
		raw = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(raw)
	}
	u := &URL{}
	rest, ok := u.scheme(raw)
	_, special := defaultPort(u.Scheme)
	switch {
	case ok && u.Scheme == "file":
		return u.file(rest, base)
	case ok && special && base != nil && base.Scheme == u.Scheme && !strings.HasPrefix(rest, "//"):
		return u.relative(rest, base) // as in "https:page.html"
	case ok && special:
		return u.authority(strings.TrimLeft(rest, `/\`))
	case ok && strings.HasPrefix(rest, "//"):
		return u.authority(rest[2:])
	case ok && strings.HasPrefix(rest, "/"):
		return u.pathOnward(rest, nil)
	case ok:
		u.Opaque = true
		return u.opaque(rest), nil
	case base == nil:
		return nil, ErrInvalid
	case base.Opaque:
		if !strings.HasPrefix(raw, "#") {
			return nil, ErrInvalid
		}
		*u = *base
		u.setFragment(raw[1:])
		return u, nil
	}
	u.Scheme = base.Scheme
	if u.Scheme == "file" {
		return u.file(raw, base)
	}
	return u.relative(raw, base)
}

func (u *URL) scheme(raw string) (rest string, ok bool) {
	for i := range len(raw) {
		switch c := raw[i]; {
		case c|0x20 >= 'a' && c|0x20 <= 'z':
		case i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		case i > 0 && c == ':':
			u.Scheme = strings.ToLower(raw[:i])
			return raw[i+1:], true
		default:
			return raw, false
		}
	}
	return raw, false
}

func (u *URL) isSlash(s string, i int) bool {
	return i < len(s) && (s[i] == '/' || s[i] == '\\' && u.Special())
}

// relative reads what follows when the scheme is that of the base.
func (u *URL) relative(rest string, base *URL) (*URL, error) {
	switch {
	case u.isSlash(rest, 0) && u.isSlash(rest, 1):
		rest = rest[2:]
		if u.Special() {
			rest = strings.TrimLeft(rest, `/\`)
		}
		return u.authority(rest)
	case u.isSlash(rest, 0):
		u.copyServer(base)
		return u.pathOnward(rest, nil)
	}
	return u.beside(rest, base)
}

func (u *URL) copyServer(base *URL) {
	u.Username, u.Password, u.Host, u.HasHost, u.Port = base.Username, base.Password, base.Host, base.HasHost, base.Port
}

// beside reads a reference that starts without a slash.
func (u *URL) beside(rest string, base *URL) (*URL, error) {
	u.copyServer(base)
	switch {
	case rest == "":
		u.Path, u.Query, u.HasQuery = base.Path, base.Query, base.HasQuery
		return u, nil
	case rest[0] == '#':
		u.Path, u.Query, u.HasQuery = base.Path, base.Query, base.HasQuery
		u.setFragment(rest[1:])
		return u, nil
	case rest[0] == '?':
		u.Path = base.Path
		u.queryOnward(rest)
		return u, nil
	}
	folder := strings.Split(strings.TrimPrefix(base.Path, "/"), "/")
	folder = folder[:len(folder)-1]
	if base.Path == "" {
		folder = nil
	}
	return u.pathOnward(rest, folder)
}

func (u *URL) authority(rest string) (*URL, error) {
	end := strings.IndexAny(rest, "/?#")
	if u.Special() {
		end = strings.IndexAny(rest, `/\?#`)
	}
	if end < 0 {
		end = len(rest)
	}
	server, rest := rest[:end], rest[end:]
	if at := strings.LastIndexByte(server, '@'); at >= 0 {
		name, password, _ := strings.Cut(server[:at], ":")
		u.Username, u.Password = encode(name, inUserinfo), encode(password, inUserinfo)
		if server = server[at+1:]; server == "" {
			return nil, ErrInvalid
		}
	}
	host, port := server, ""
	if colon := strings.LastIndexByte(server, ':'); colon >= 0 && !strings.Contains(server[colon:], "]") {
		host, port = server[:colon], server[colon+1:]
		if first := strings.IndexByte(server, ':'); first < colon && !strings.HasPrefix(server, "[") {
			return nil, ErrInvalid
		}
		if host == "" {
			return nil, ErrInvalid
		}
	}
	if host == "" && u.Special() {
		return nil, ErrInvalid
	}
	var err error
	if u.Host, err = parseHost(host, u.Special()); err != nil {
		return nil, err
	}
	u.HasHost = true
	if port != "" {
		for i := range len(port) {
			if port[i] < '0' || port[i] > '9' {
				return nil, ErrInvalid
			}
		}
		number := strings.TrimLeft(port, "0")
		if number == "" {
			number = "0"
		}
		if n, err := strconv.ParseUint(number, 10, 16); err != nil || n > 65535 {
			return nil, ErrInvalid
		}
		if usual, _ := defaultPort(u.Scheme); number != usual {
			u.Port = number
		}
	}
	return u.pathOnward(rest, nil)
}

// file reads addresses of files, which may have a drive letter where others have a host.
func (u *URL) file(rest string, base *URL) (*URL, error) {
	u.HasHost = true
	slash := func(i int) bool { return i < len(rest) && (rest[i] == '/' || rest[i] == '\\') }
	if base != nil && base.Scheme != "file" {
		base = nil
	}
	switch {
	case slash(0) && slash(1):
		rest = rest[2:]
		end := strings.IndexAny(rest, `/\?#`)
		if end < 0 {
			end = len(rest)
		}
		if isDrive(rest[:end]) {
			return u.pathOnward(rest, nil)
		}
		if end > 0 {
			host, err := parseHost(rest[:end], true)
			if err != nil {
				return nil, err
			}
			if host != "localhost" {
				u.Host = host
			}
		}
		return u.pathOnward(rest[end:], nil)
	case slash(0):
		var folder []string
		if base != nil {
			u.Host = base.Host
			if drive, _, _ := strings.Cut(strings.TrimPrefix(base.Path, "/"), "/"); isNormalDrive(drive) && !startsWithDrive(rest[1:]) {
				folder = []string{drive}
			}
		}
		return u.pathOnward(rest, folder)
	case base != nil:
		if rest != "" && rest[0] != '?' && rest[0] != '#' && startsWithDrive(rest) {
			u.Host = base.Host
			return u.pathOnward(rest, nil)
		}
		return u.beside(rest, base)
	}
	return u.pathOnward(rest, nil)
}

func isDrive(s string) bool {
	return len(s) == 2 && (s[0]|0x20 >= 'a' && s[0]|0x20 <= 'z') && (s[1] == ':' || s[1] == '|')
}

func isNormalDrive(s string) bool { return isDrive(s) && s[1] == ':' }

func startsWithDrive(s string) bool {
	return len(s) >= 2 && isDrive(s[:2]) && (len(s) == 2 || strings.IndexByte(`/\?#`, s[2]) >= 0)
}

// pathOnward reads a path and what follows it. folder is what a relative path starts from.
func (u *URL) pathOnward(rest string, folder []string) (*URL, error) {
	end := strings.IndexAny(rest, "?#")
	if end < 0 {
		end = len(rest)
	}
	path, rest := rest[:end], rest[end:]
	special := u.Special()
	if path == "" && len(folder) == 0 {
		if special {
			u.Path = "/"
		}
		u.queryOnward(rest)
		return u, nil
	}
	if special && strings.IndexByte(path, '\\') >= 0 {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	if len(folder) == 0 && path[0] == '/' && u.Scheme != "file" && !strings.Contains(path, "/.") && !hasFoldedPrefix(path, "/%2e") {
		u.Path = encode(path, inPath)
		u.queryOnward(rest)
		return u, nil
	}
	parts := folder
	list := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, part := range list {
		last := i == len(list)-1
		switch dots(part) {
		case 2:
			if len(parts) > 0 && !(u.Scheme == "file" && len(parts) == 1 && isNormalDrive(parts[0])) {
				parts = parts[:len(parts)-1]
			}
			if last {
				parts = append(parts, "")
			}
		case 1:
			if last {
				parts = append(parts, "")
			}
		default:
			if u.Scheme == "file" && len(parts) == 0 && isDrive(part) {
				part = part[:1] + ":"
			}
			parts = append(parts, encode(part, inPath))
		}
	}
	u.Path = "/" + strings.Join(parts, "/")
	u.queryOnward(rest)
	return u, nil
}

func hasFoldedPrefix(path, part string) bool {
	if strings.IndexByte(path, '%') < 0 {
		return false
	}
	return strings.Contains(strings.ToLower(path), part)
}

// dots is 1 for "." and 2 for "..", also when they are escaped.
func dots(part string) int {
	n := 0
	for part != "" {
		switch {
		case part[0] == '.':
			part = part[1:]
		case len(part) >= 3 && part[0] == '%' && part[1] == '2' && part[2]|0x20 == 'e':
			part = part[3:]
		default:
			return 0
		}
		if n++; n > 2 {
			return 0
		}
	}
	return n
}

func (u *URL) opaque(rest string) *URL {
	end := strings.IndexAny(rest, "?#")
	if end < 0 {
		end = len(rest)
	}
	path := rest[:end]
	if end < len(rest) && strings.HasSuffix(path, " ") {
		path = path[:len(path)-1] + "%20"
	}
	u.Path = encode(path, inOpaque)
	u.queryOnward(rest[end:])
	return u
}

// queryOnward reads "?query#fragment", or either, or nothing.
func (u *URL) queryOnward(rest string) {
	if strings.HasPrefix(rest, "?") {
		query, fragment, ok := strings.Cut(rest[1:], "#")
		set := inQuery
		if u.Special() {
			set = inSpecialQuery
		}
		u.Query, u.HasQuery = encode(query, set), true
		if ok {
			u.setFragment(fragment)
		}
	} else if strings.HasPrefix(rest, "#") {
		u.setFragment(rest[1:])
	}
}

func (u *URL) setFragment(s string) { u.Fragment, u.HasFragment = encode(s, inFragment), true }

// Which characters must be escaped, by the part that they are in. Every one takes those of the parts before it,
// except for the fragment.
const (
	inOpaque byte = 1 << iota
	inFragment
	inQuery
	inSpecialQuery
	inPath
	inUserinfo
	inForm
)

var escaped = func() (table [256]byte) {
	add := func(chars string, sets byte) {
		for i := range len(chars) {
			table[chars[i]] |= sets
		}
	}
	for c := range table {
		if c < 0x20 || c > 0x7e {
			table[c] = 0xff
		}
		letter := c|0x20 >= 'a' && c|0x20 <= 'z' || c >= '0' && c <= '9'
		if !letter && !strings.ContainsRune("*-._", rune(c)) {
			table[c] |= inForm
		}
	}
	add(" \"<>`", inFragment)
	add(" \"#<>", inQuery|inSpecialQuery|inPath|inUserinfo)
	add("'", inSpecialQuery)
	add("?^`{}", inPath|inUserinfo)
	add("/:;=@[\\]|", inUserinfo)
	return table
}()

const digits = "0123456789ABCDEF"

func encode(s string, set byte) string {
	i := 0
	for i < len(s) && escaped[s[i]]&set == 0 {
		i++
	}
	if i == len(s) {
		return s
	}
	s = strings.ToValidUTF8(s, "\uFFFD")
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i := range len(s) {
		if c := s[i]; escaped[c]&set != 0 {
			b.WriteByte('%')
			b.WriteByte(digits[c>>4])
			b.WriteByte(digits[c&15])
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c|0x20 >= 'a' && c|0x20 <= 'f':
		return c | 0x20 - 'a' + 10, true
	}
	return 0, false
}

// Unescape undoes percent-encoding. A percent sign that starts none stays as it is.
func Unescape(s string) string {
	if strings.IndexByte(s, '%') < 0 {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			high, ok := unhex(s[i+1])
			low, ok2 := unhex(s[i+2])
			if ok && ok2 {
				b = append(b, high<<4|low)
				i += 2
				continue
			}
		}
		b = append(b, s[i])
	}
	return string(b)
}
