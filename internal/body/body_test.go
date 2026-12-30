package body_test

import (
	"strings"
	"testing"

	"golang.org/x/net/html/charset"

	"github.com/piyush-gambhir/scraping-everything/internal/body"
)

// TestText has the same words in many encodings, named in each of the ways that a page can.
func TestText(t *testing.T) {
	for name, words := range map[string]string{
		"windows-1252": "Crème brûlée – 5 €", "iso-8859-1": "Grüße aus Köln", "iso-8859-2": "Zażółć gęślą jaźń", "iso-8859-7": "Καλημέρα κόσμε",
		"windows-1251": "Привет, мир", "koi8-r": "Привет, мир", "windows-1255": "שלום עולם", "windows-1256": "مرحبا بالعالم",
		"shift_jis": "日本語のページ、カタカナ", "euc-jp": "日本語のページ、カタカナ", "iso-2022-jp": "日本語のページ", "gbk": "简体中文网页", "gb2312": "简体中文网页",
		"gb18030": "简体中文网页", "big5": "繁體中文網頁", "euc-kr": "한국어 페이지",
	} {
		enc, _ := charset.Lookup(name)
		page := func(meta string) (whole, wire string) {
			whole = "<title>a</title>" + meta + "<p>" + words
			wire, err := enc.NewEncoder().String(whole)
			if err != nil {
				t.Fatal(err)
			}
			return whole, wire
		}
		for way, tc := range map[string]struct{ meta, contentType string }{
			"header":          {"", "text/html; charset=" + strings.ToUpper(name)},
			"meta":            {`<meta charset="` + name + `">`, "text/html"},
			"old meta":        {`<meta http-equiv=Content-Type content="text/html; charset=` + name + `">`, ""},
			"late meta":       {"<script>" + strings.Repeat("var a = 1; ", 200) + `</script><meta charset=` + name + `>`, "text/html"},
			"header and meta": {`<meta charset="utf-8">`, "text/html; charset=" + name},
		} {
			if whole, wire := page(tc.meta); body.Text([]byte(wire), tc.contentType) != whole {
				t.Errorf("%s, %s: got %q", name, way, body.Text([]byte(wire), tc.contentType))
			}
		}
	}
	for name, tc := range map[string]struct{ body, contentType, want string }{
		"mark before the header":    {"\xef\xbb\xbfGrüße", "text/html; charset=iso-8859-1", "Grüße"},
		"mark of UTF-16":            {"\xff\xfeG\x00r\x00\xfc\x00", "text/html; charset=utf-8", "Grü"},
		"mark of UTF-16, big":       {"\xfe\xff\x00G\x00r\x00\xfc", "", "Grü"},
		"UTF-16 in the header":      {"G\x00r\x00\xfc\x00", "text/html; charset=utf-16le", "Grü"},
		"UTF-8 with another header": {"Grüße", "text/html; charset=iso-8859-1", "Grüße"},
		"UTF-8 with another meta":   {`<meta charset="shift_jis">日本語のページ`, "text/html", `<meta charset="shift_jis">日本語のページ`},
		"one that browsers refuse":  {"abc", "text/html; charset=hz-gb-2312", "abc"},
		"four bytes in GBK":         {"\x81\x30\x84\x36", "text/html; charset=gbk", "¥"},
		"two letters in GBK":        {"\xc4\xa3\xca\xbd", "text/html; charset=gbk", "模式"}, // UTF-8 for ģʽ
	} {
		if got := body.Text([]byte(tc.body), tc.contentType); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}
