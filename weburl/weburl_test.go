package weburl

import (
	"strings"
	"testing"
)

const base = "https://example.com:8443/a/b?c=1#d"

func TestParse(t *testing.T) {
	for _, c := range [][3]string{ // the reference, its base, and what a browser makes of it
		{"https://EXAMPLE.com", "", "https://example.com/"},
		{"  https://example.com/a b\t\n?q=\"é' #f<g ", "", "https://example.com/a%20b?q=%22%C3%A9%27%20#f%3Cg"},
		{"http://example.com:80/", "", "http://example.com/"},
		{"http://example.com:0080/:x", "", "http://example.com/:x"},
		{"https:\\\\example.com\\a\\..\\b", "", "https://example.com/b"},
		{"https:///example.com//x", "", "https://example.com//x"},
		{"https://u:p@ss@example.com/", "", "https://u:p%40ss@example.com/"},
		{"https://bücher.example/ü", "", "https://xn--bcher-kva.example/%C3%BC"},
		{"https://ex%61mple.com/%7e%zz", "", "https://example.com/%7e%zz"},
		{"https://127.1/", "", "https://127.0.0.1/"},
		{"https://0x7f.0.0.0x1/", "", "https://127.0.0.1/"},
		{"https://017700000001/", "", "https://127.0.0.1/"},
		{"https://１２７。0。0。1/", "", "https://127.0.0.1/"},
		{"https://[::FFFF:127.0.0.1]/", "", "https://[::ffff:7f00:1]/"},
		{"https://[1:0:0:2:0:0:0:3]/", "", "https://[1:0:0:2::3]/"},
		{"https://example.com./", "", "https://example.com./"},
		{"mailto:A@b.c?subject=x y", "", "mailto:A@b.c?subject=x%20y"},
		{"javascript:void(0)", base, "javascript:void(0)"},
		{"custom://Host/a/../b", "", "custom://Host/b"},
		{"file:///C|/x/../y", "", "file:///C:/y"},
		{"", base, "https://example.com:8443/a/b?c=1"},
		{"x", base, "https://example.com:8443/a/x"},
		{"/x/./y/../z/.", base, "https://example.com:8443/x/z/"},
		{"../../../x/%2E%2e/y", base, "https://example.com:8443/y"},
		{"?q", base, "https://example.com:8443/a/b?q"},
		{"#q", base, "https://example.com:8443/a/b?c=1#q"},
		{"//other.example/x", base, "https://other.example/x"},
		{"https:x", base, "https://example.com:8443/a/x"},
		{"http:x", base, "http://x/"},
		{"a:b", base, "a:b"},
		{"#x", "mailto:a@b.c", "mailto:a@b.c#x"},
		// Not addresses.
		{"x", "", ""}, {"", "", ""}, {"https://", "", ""}, {"https://a b/", "", ""}, {"https://a:b/", "", ""}, {"https://a:65536/", "", ""},
		{"https://[::1/", "", ""}, {"https://[fe80::1%25eth0]/", "", ""}, {"https://1.2.3.4.5/", "", ""}, {"https://1.2.3.256/", "", ""},
		{"https://a%00b/", "", ""}, {"https://xn--/", "", ""}, {"https://u@/", "", ""}, {"x", "mailto:a@b.c", ""}, {"https://\xff.example/", "", ""},
	} {
		var u *URL
		var err error
		if c[1] == "" {
			u, err = Parse(c[0])
		} else if from, e := Parse(c[1]); e != nil {
			t.Fatal(e)
		} else {
			u, err = from.Parse(c[0])
		}
		got := ""
		if err == nil {
			got = u.String()
			if again, err := Parse(got); err != nil || again.String() != got {
				t.Errorf("%q is not stable: %v, %v", got, again, err)
			}
		}
		if got != c[2] {
			t.Errorf("%q from %q: got %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestParams(t *testing.T) {
	u, err := Parse("https://example.com/?b=2&a=%C3%A9+x&&=y&a=1&%ff&😀=1&\uff01=2")
	if err != nil {
		t.Fatal(err)
	}
	p := u.Params()
	if len(p) != 7 || p[1] != (Param{"a", "é x"}) || p[2] != (Param{"", "y"}) || p[4] != (Param{"\uFFFD", ""}) {
		t.Fatalf("%q", p)
	}
	SortParams(p)
	u.SetParams(p)
	if want := "=y&a=%C3%A9+x&a=1&b=2&%F0%9F%98%80=1&%EF%BC%81=2&%EF%BF%BD="; u.Query != want {
		t.Errorf("got  %s\nwant %s", u.Query, want)
	}
	if u.SetParams(nil); u.String() != "https://example.com/" {
		t.Error(u)
	}
}

func TestValidUTF8(t *testing.T) {
	for in, want := range map[string]string{
		"a\xff\xffb": "a\uFFFD\uFFFDb", "\xe2\x82": "\uFFFD", "\xe2\x82x": "\uFFFDx", "\xf0\x9f\x98\xf0\x9f\x98\x80": "\uFFFD😀",
		"\xed\xa0\x80": "\uFFFD\uFFFD\uFFFD", "\xc0\x80": "\uFFFD\uFFFD", "\xf4\x90": "\uFFFD\uFFFD", "é\xef\xbb\xbf": "é\ufeff",
	} {
		if got := ValidUTF8([]byte(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"https://a.b/c?d#e", "//x", "a:b", "https://[::1]:1/", "\\", "file:c|/"} {
		f.Add(s)
	}
	from, _ := Parse(base)
	f.Fuzz(func(t *testing.T, s string) {
		u, err := from.Parse(s)
		if err != nil {
			return
		}
		again, err := Parse(u.String())
		if err != nil || again.String() != u.String() {
			t.Fatalf("%q became %q and then %v, %v", s, u, again, err)
		}
		if i := strings.IndexFunc(u.String(), func(r rune) bool { return r < ' ' || r > '~' }); i >= 0 {
			t.Fatalf("%q became %q", s, u)
		}
	})
}
