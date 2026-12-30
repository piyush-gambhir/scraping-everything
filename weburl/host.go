package weburl

import (
	"net/netip"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

// names maps a name to ASCII as UTS #46 says, with the options that browsers use.
var names = idna.New(idna.MapForLookup(), idna.Transitional(false), idna.StrictDomainName(false),
	idna.CheckHyphens(false), idna.CheckJoiners(true), idna.BidiRule(), idna.VerifyDNSLength(false))

const (
	forbiddenHost   = "\x00\t\n\r #/:<>?@[\\]^|"
	forbiddenDomain = forbiddenHost + "%\x7f"
)

func parseHost(raw string, special bool) (string, error) {
	if strings.HasPrefix(raw, "[") {
		if !strings.HasSuffix(raw, "]") {
			return "", ErrInvalid
		}
		addr, err := netip.ParseAddr(raw[1 : len(raw)-1])
		if err != nil || !addr.Is6() || addr.Zone() != "" {
			return "", ErrInvalid
		}
		return "[" + writeIPv6(addr.As16()) + "]", nil
	}
	if !special {
		if strings.ContainsAny(raw, forbiddenHost) {
			return "", ErrInvalid
		}
		return encode(raw, inOpaque), nil
	}
	name, simple := raw, true
	for i := range len(raw) {
		switch c := raw[i]; {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '.', c == '-', c == '_':
		default:
			simple = false
		}
	}
	if !simple || strings.Contains(name, "xn--") {
		name = Unescape(name)
		if !utf8.ValidString(name) {
			return "", ErrInvalid // U+FFFD is not allowed in a name
		}
		ascii := true
		for i := range len(name) {
			ascii = ascii && name[i] < 0x80
		}
		lower := strings.ToLower(name)
		if ascii && !strings.Contains(lower, "xn--") {
			name = lower
		} else {
			var err error
			if name, err = names.ToASCII(name); err != nil {
				return "", ErrInvalid
			}
		}
		for i := range len(name) {
			if name[i] < 0x20 || strings.IndexByte(forbiddenDomain, name[i]) >= 0 {
				return "", ErrInvalid
			}
		}
	}
	if name == "" {
		return "", ErrInvalid
	}
	if endsInNumber(name) {
		return parseIPv4(name)
	}
	return name, nil
}

func endsInNumber(name string) bool {
	parts := strings.Split(name, ".")
	if parts[len(parts)-1] == "" {
		if len(parts) == 1 {
			return false
		}
		parts = parts[:len(parts)-1]
	}
	last := parts[len(parts)-1]
	if last == "" {
		return false
	}
	if strings.Trim(last, "0123456789") == "" {
		return true
	}
	_, ok := number(last)
	return ok
}

// number reads a part of an IPv4 address, which may be octal or hexadecimal.
func number(s string) (uint64, bool) {
	base := 10
	switch {
	case s == "":
		return 0, false
	case len(s) >= 2 && (s[:2] == "0x" || s[:2] == "0X"):
		s, base = s[2:], 16
	case len(s) >= 2 && s[0] == '0':
		s, base = s[1:], 8
	}
	if s == "" {
		return 0, true
	}
	for i := range len(s) {
		if v, ok := unhex(s[i]); !ok || int(v) >= base {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(s, base, 64)
	if err != nil {
		return 1 << 63, true // far too large, which the caller refuses
	}
	return n, true
}

func parseIPv4(name string) (string, error) {
	parts := strings.Split(strings.TrimSuffix(name, "."), ".")
	if len(parts) > 4 {
		return "", ErrInvalid
	}
	var address uint64
	for i, part := range parts {
		n, ok := number(part)
		if !ok {
			return "", ErrInvalid
		}
		if i < len(parts)-1 {
			if n > 255 {
				return "", ErrInvalid
			}
			address |= n << (8 * (3 - i))
			continue
		}
		if n >= 1<<(8*(5-len(parts))) {
			return "", ErrInvalid
		}
		address |= n
	}
	return netip.AddrFrom4([4]byte{byte(address >> 24), byte(address >> 16), byte(address >> 8), byte(address)}).String(), nil
}

// writeIPv6 is netip.Addr.String, but an IPv4 address in it is written in hexadecimal, as browsers do.
func writeIPv6(b [16]byte) string {
	var parts [8]uint16
	for i := range parts {
		parts[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	start, length := -1, 1
	for i := 0; i < 8; i++ {
		j := i
		for j < 8 && parts[j] == 0 {
			j++
		}
		if j-i > length {
			start, length = i, j-i
		}
		i = max(i, j)
	}
	var out strings.Builder
	for i := 0; i < 8; i++ {
		if i == start {
			out.WriteString("::")
			i += length - 1
			continue
		}
		if i > 0 && (start < 0 || i != start+length) {
			out.WriteByte(':')
		}
		out.WriteString(strconv.FormatUint(uint64(parts[i]), 16))
	}
	return out.String()
}
