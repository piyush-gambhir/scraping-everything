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

// TestWhatItIs has short pages, for which a server names one encoding while they are in it, or while they are in UTF-8.
func TestWhatItIs(t *testing.T) {
	const page = "<!doctype html><title>%</title><h1>%</h1><p>Hello there</p>"
	for name, list := range map[string][]string{
		"gbk":          {"模式", "首页", "联系我们", "南京路", "您好", "公司简介", "啤酒 beer", "VIP模式", "价格", "地图 map"},
		"big5":         {"首頁", "聯絡我們", "價格", "地圖 map", "模式"},
		"shift_jis":    {"日本", "ホーム", "ﾒﾆｭｰ", "ｶﾞｲﾄﾞ", "会社案内", "ﾈｯﾄ", "地図 map", "価格"},
		"euc-jp":       {"日本", "ホーム", "会社案内", "地図 map", "価格"},
		"euc-kr":       {"한국", "홈", "회사 소개", "지도 map", "가격"},
		"iso-2022-jp":  {"日本", "ホーム", "地図 map"},
		"utf-16le":     {"日本", "Grüße", "Hello"},
		"windows-874":  {"รถ", "ลบ", "อบ สด", "ราคา", "แผนที่ map"},
		"windows-1251": {"Цена", "Пётр", "Ёлка", "Карта map"},
		"koi8-r":       {"Цена", "Пётр", "Карта map"},
		"windows-1252": {"Café", "«Été»", "CAFÉ", "Preis: 5 €", "Über uns"},
	} {
		enc, _ := charset.Lookup(name)
		for _, words := range list {
			want := strings.ReplaceAll(page, "%", words)
			wire, err := enc.NewEncoder().String(want)
			if err != nil {
				t.Fatal(err)
			}
			if got := body.Text([]byte(wire), "text/html; charset="+name); got != want {
				t.Errorf("%s: got %q, want %q", name, got, want)
			}
		}
		// The same name for pages that are in UTF-8.
		for _, words := range []string{"Café", "Café – menu", "© 2026", "España", "Zürich", "Łódź", "Smörgåsbord", "naïve « oui »", "à la carte", "5 €", "日本", "한국", "Привет", "Αθήνα", "שלום", "مرحبا", "10 µm", "π", "👍", "plain"} {
			if name == "windows-874" && words == "à la carte" {
				continue // "à" and a space is a Thai letter and a space
			}
			want := strings.ReplaceAll(page, "%", words)
			if got := body.Text([]byte(want), "text/html; charset="+name); got != want {
				t.Errorf("UTF-8 called %s: got %q, want %q", name, got, want)
			}
		}
	}
	for source, want := range map[string]string{
		"<title>Café – menu</title><p>Hello \xe9 there":   "<title>Café – menu</title><p>Hello \ufffd there",
		"<title>Grüße aus Köln</title><p>a \x96 b":        "<title>Grüße aus Köln</title><p>a \ufffd b",
		"<title>\x93CAF\xc9\x94</title><p>caf\xe9 \x96 5": "<title>“CAFÉ”</title><p>café – 5",
		"<title>na\xefve caf\xe9</title>":                 "<title>naïve café</title>",
	} {
		for _, contentType := range []string{"text/html", "text/html; charset=iso-8859-1"} {
			if got := body.Text([]byte(source), contentType); got != want {
				t.Errorf("%s: got %q, want %q", contentType, got, want)
			}
		}
	}
}
