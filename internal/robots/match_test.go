package robots

import (
	"strings"
	"testing"
	"time"
)

// vector is one question to a robots.txt.
type vector struct {
	name, robots, agent, path string
	allowed                   bool
}

// rfcVectors are "RFC 9309 robots.txt test vectors" 1.0.0 by Synapse, used under CC BY 4.0
// (https://creativecommons.org/licenses/by/4.0/). Only the form was changed. They come from
// https://synapsereality.io/open-source/answer-crawler-check/rfc9309-test-vectors/ and were named in
// https://github.com/temoto/robotstxt/issues/53.
var rfcVectors = []vector{
	{"named-group-is-obeyed", "User-agent: *\nDisallow: /\n\nUser-agent: ExampleBot\nAllow: /\n", "ExampleBot", "/page", true},
	{"star-group-when-no-group-matches", "User-agent: *\nDisallow: /\n\nUser-agent: ExampleBot\nAllow: /\n", "OtherBot", "/page", false},
	{"named-group-takes-nothing-from-star", "User-agent: *\nDisallow: /private/\n\nUser-agent: ExampleBot\nDisallow: /x/\n", "ExampleBot", "/private/a", true},
	{"product-token-any-case", "User-agent: examplebot\nDisallow: /\n", "ExampleBot", "/", false},
	{"sitemap-keeps-names-in-one-group-first", "User-agent: ExampleBot\nSitemap: https://example.com/sitemap.xml\nUser-agent: OtherBot\nDisallow: /\n", "ExampleBot", "/a", false},
	{"sitemap-keeps-names-in-one-group-second", "User-agent: ExampleBot\nSitemap: https://example.com/sitemap.xml\nUser-agent: OtherBot\nDisallow: /\n", "OtherBot", "/a", false},
	{"groups-for-one-name-merge-disallow", "User-agent: ExampleBot\nAllow: /\n\nUser-agent: ExampleBot\nDisallow: /secret\n", "ExampleBot", "/secret/x", false},
	{"groups-for-one-name-merge-allow", "User-agent: ExampleBot\nAllow: /\n\nUser-agent: ExampleBot\nDisallow: /secret\n", "ExampleBot", "/open", true},
	{"longest-match-disallow", "User-agent: *\nDisallow: /blog/\nAllow: /blog/public/\nDisallow: /tie\nAllow: /tie\n", "ExampleBot", "/blog/secret", false},
	{"longest-match-allow", "User-agent: *\nDisallow: /blog/\nAllow: /blog/public/\nDisallow: /tie\nAllow: /tie\n", "ExampleBot", "/blog/public/post", true},
	{"allow-wins-a-tie", "User-agent: *\nDisallow: /blog/\nAllow: /blog/public/\nDisallow: /tie\nAllow: /tie\n", "ExampleBot", "/tie", true},
	{"dollar-ends-the-pattern", "User-agent: *\nDisallow: /*.pdf$\n", "ExampleBot", "/files/a.pdf", false},
	{"dollar-and-a-query", "User-agent: *\nDisallow: /*.pdf$\n", "ExampleBot", "/files/a.pdf?x=1", true},
	{"asterisk-then-prefix", "User-agent: *\nDisallow: /*.html\n", "ExampleBot", "/a/b.html?x", false},
	{"slash-matches-every-path", "User-agent: *\nDisallow: /\n", "ExampleBot", "/anything", false},
	{"dollar-blocks-a-longer-path", "User-agent: *\nDisallow: /a$\n", "ExampleBot", "/ab", true},
	{"two-asterisks-and-dollar", "User-agent: *\nDisallow: /a*b*c$\n", "ExampleBot", "/axxbyyc", false},
	{"asterisk-matches-nothing", "User-agent: ExampleBot\nDisallow: /*\n", "ExampleBot", "/", false},
	{"empty-file", "", "ExampleBot", "/a", true},
	{"group-with-no-rules", "User-agent: ExampleBot\n", "ExampleBot", "/a", true},
	{"robots-txt-is-allowed", "User-agent: *\nDisallow: /\n", "ExampleBot", "/robots.txt", true},
	{"comment-after-a-rule", "User-agent: * # everyone\r\nDisallow: /tmp # scratch\r\n", "ExampleBot", "/tmp/1", false},
	{"comment-does-not-widen-a-rule", "User-agent: * # everyone\r\nDisallow: /tmp # scratch\r\n", "ExampleBot", "/ok", true},
	{"carriage-return-line-ends", "User-agent: *\rDisallow: /tmp\r", "ExampleBot", "/tmp/1", false},
	{"non-ascii-rule-and-encoded-path", "User-agent: *\nDisallow: /über\n", "ExampleBot", "/%C3%BCber/a", false},
	{"encoded-rule-and-non-ascii-path", "User-agent: *\nDisallow: /%E2%82%AC\n", "ExampleBot", "/€", false},
	{"empty-line-inside-a-group", "User-agent: *\n\nDisallow: /admin\n", "ExampleBot", "/admin/a", false},
	{"path-case-is-kept", "User-agent: *\nDisallow: /Blog\n", "ExampleBot", "/blog", true},
	{"match-starts-at-the-first-octet", "User-agent: *\nDisallow: /private\n", "ExampleBot", "/public/private", true},
	{"rule-before-any-group", "Disallow: /\n\nUser-agent: *\nDisallow: /tmp/\n", "ExampleBot", "/page", true},
	{"user-agent-line-starts-a-new-group", "User-agent: ExampleBot\nDisallow: /a\nUser-agent: OtherBot\nDisallow: /b\n", "ExampleBot", "/b", true},
	{"no-group-and-no-star", "User-agent: OtherBot\nDisallow: /\n", "ExampleBot", "/x", true},
	{"spaces-and-tabs-around-the-key", "\tuser-agent : *\n  disallow\t: /tmp\n", "ExampleBot", "/tmp/x", false},
	{"merge-figure-2", "user-agent: ExampleBot\ndisallow: /foo\ndisallow: /bar\n\nuser-agent: ExampleBot\ndisallow: /baz\n", "ExampleBot", "/baz", false},
	{"star-figure-3-rule", "user-agent: *\ndisallow: /foo\ndisallow: /bar\n\nuser-agent: BazBot\ndisallow: /baz\n", "ExampleBot", "/foo", false},
	{"star-figure-3-other-group", "user-agent: *\ndisallow: /foo\ndisallow: /bar\n\nuser-agent: BazBot\ndisallow: /baz\n", "ExampleBot", "/baz", true},
	{"encoded-utf8-figure-4", "User-agent: *\nDisallow: /foo/bar/%E3%83%84\n", "ExampleBot", "/foo/bar/ツ", false},
	{"dollar-figure-5-exact", "User-agent: *\nDisallow: /\nAllow: /this/path/exactly$\n", "ExampleBot", "/this/path/exactly", true},
	{"dollar-figure-5-longer", "User-agent: *\nDisallow: /\nAllow: /this/path/exactly$\n", "ExampleBot", "/this/path/exactly/more", false},
	{"asterisk-figure-5", "User-agent: *\nDisallow: /\nAllow: /this/*/exactly\n", "ExampleBot", "/this/is/exactly", true},
	{"example-5-1-star-gif", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "ExampleBot", "/images/logo.gif", false},
	{"example-5-1-star-example", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "ExampleBot", "/example/x.html", false},
	{"example-5-1-star-publications", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "ExampleBot", "/publications/report.html", true},
	{"example-5-1-foobot-page", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "foobot", "/example/page.html", true},
	{"example-5-1-foobot-gif", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "foobot", "/example/allowed.gif", true},
	{"example-5-1-foobot-other", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "foobot", "/index.html", false},
	{"example-5-1-barbot-page", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "barbot", "/example/page.html", false},
	{"example-5-1-bazbot-page", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "bazbot", "/example/page.html", false},
	{"example-5-1-barbot-other", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "barbot", "/example/other.html", true},
	{"example-5-1-quxbot", "User-Agent: *\nDisallow: *.gif$\nDisallow: /example/\nAllow: /publications/\n\nUser-Agent: foobot\nDisallow:/\nAllow:/example/page.html\nAllow:/example/allowed.gif\n\nUser-Agent: barbot\nUser-Agent: bazbot\nDisallow: /example/page.html\n\nUser-Agent: quxbot\n", "quxbot", "/example/page.html", true},
	{"example-5-2-longest", "User-Agent: foobot\nAllow: /example/page/\nDisallow: /example/page/disallowed.gif\n", "foobot", "/example/page/disallowed.gif", false},
	{"other-record-keeps-names-in-one-group-second", "User-agent: ExampleBot\nCrawl-delay: 10\nUser-agent: OtherBot\nDisallow: /\n", "OtherBot", "/x", false},
	{"other-record-keeps-names-in-one-group-first", "User-agent: ExampleBot\nCrawl-delay: 10\nUser-agent: OtherBot\nDisallow: /\n", "ExampleBot", "/x", false},
	{"unreserved-escape-in-the-path", "User-agent: *\nDisallow: /private\n", "ExampleBot", "/%70rivate", false},
	{"unreserved-escape-figure-4", "User-agent: *\nDisallow: /foo/bar/baz\n", "ExampleBot", "/foo/bar/%62%61%7A", false},
}

// ourVectors begin with the cases of https://github.com/temoto/robotstxt/issues/54.
var ourVectors = []vector{
	{"only the home page", "User-agent: *\nDisallow: /$", "foo", "/", false},
	{"not the home page", "User-agent: *\nDisallow: /$", "foo", "/fish/", true},
	{"a wildcard rule starts at the start", "User-agent: *\nDisallow: /a*b", "foo", "/x/axb", true},
	{"a star alone", "User-agent: *\nDisallow: *", "foo", "/fish", false},

	{"Figure 4, reserved characters", "User-agent: *\nDisallow: /foo/bar?baz=https://foo.bar", "foo", "/foo/bar?baz=https%3A%2F%2Ffoo.bar", false},
	{"an escaped slash is no slash", "User-agent: *\nDisallow: /a%2Fb", "foo", "/a/b", true},
	{"a slash is no escaped slash", "User-agent: *\nDisallow: /a/b", "foo", "/a%2Fb", true},
	{"an escaped slash", "User-agent: *\nDisallow: /a%2fb", "foo", "/a%2Fb", false},
	{"an escaped ampersand is no ampersand", "User-agent: *\nDisallow: /*%26", "foo", "/shop?a=1&b=2", true},
	{"an escaped ampersand", "User-agent: *\nDisallow: /*%26", "foo", "/shop?a=1%26b", false},
	{"an ampersand", "User-agent: *\nDisallow: /*&sort=", "foo", "/shop?a=1&sort=2", false},
	{"an escaped plus is no plus", "User-agent: *\nDisallow: /*c%2B%2B", "foo", "/find?q=c++", true},
	{"Figure 6, a star in the address", "User-agent: *\nDisallow: /path/file-with-a-%2A.html", "foo", "/path/file-with-a-*.html", false},
	{"Figure 6, an escaped star is no wildcard", "User-agent: *\nDisallow: /path/file-with-a-%2A.html", "foo", "/path/file-with-a-b.html", true},
	{"Figure 6, a dollar in the address", "User-agent: *\nDisallow: /path/foo-%24", "foo", "/path/foo-$", false},
	{"a dollar in the middle", "User-agent: *\nDisallow: /a$b", "foo", "/a$bc", false},
	{"a question mark in a name", "User-agent: *\nDisallow: /*?", "foo", "/wiki/Who%3F", true},
	{"a query", "User-agent: *\nDisallow: /*?", "foo", "/wiki?a", false},
	{"the end is taken from the end", "User-agent: *\nDisallow: /*a$", "foo", "/abca", false},
	{"the parts may not overlap", "User-agent: *\nDisallow: /ab*ba$", "foo", "/aba", true},
	{"empty disallow", "User-agent: *\nDisallow:", "foo", "/a", true},
	{"a version in the group", "User-agent: foo/2.1\nDisallow: /", "foo", "/a", false},
	{"only the start of our name", "User-agent: fo\nDisallow: /", "foo", "/a", true},
	{"byte order mark", "\ufeffUser-agent: *\nDisallow: /", "foo", "/a", false},
	{"broken escape", "User-agent: *\nDisallow: /100%", "foo", "/100%25", false},
}

func TestMatching(t *testing.T) {
	for _, v := range append(rfcVectors, ourVectors...) {
		u := mustParse("https://a.example" + v.path)
		if got := New(v.agent+"/1.0", 2).parse(u, []byte(v.robots)).Allowed(u); got != v.allowed {
			t.Errorf("%s: %s allowed %v, want %v by\n%s", v.name, v.path, got, v.allowed, v.robots)
		}
	}
}

func TestCrawlDelay(t *testing.T) {
	for body, want := range map[string]time.Duration{
		"User-agent: *\nCrawl-delay: 1.5":                                          1500 * time.Millisecond,
		"User-agent: foo\nCrawl-delay: 2\nUser-agent: *\nDisallow: /x":             2 * time.Second,
		"User-agent: *\nCrawl-delay: 9\nDisallow: /x\n\nUser-agent: foo\nAllow: /": 0,
		"User-agent: *\nCrawl-delay: -1":                                           0,
		"User-agent: *\nCrawl-delay: soon":                                         0,
		"User-agent: *\nCrawl-delay: NaN":                                          0,
		"User-agent: *\nCrawl-delay: 1e300":                                        maxCrawlDelay,
	} {
		if got := New("foo/1", 2).parse(mustParse("https://a.example/"), []byte(body)).CrawlDelay; got != want {
			t.Errorf("%q: got %v, want %v", body, got, want)
		}
	}
}

// TestCutFile reads a file that was cut at the size limit. Half of a rule can refuse more than the whole.
func TestCutFile(t *testing.T) {
	head := "User-agent: *\nDisallow: /a\n"
	body := head + strings.Repeat("#", MaxBytes-len(head)-len("\nDisallow: /")) + "\nDisallow: /private"
	rules := New("foo/1", 2).parse(mustParse("https://a.example/"), []byte(body[:MaxBytes]))
	if !rules.Allowed(mustParse("https://a.example/b")) || rules.Allowed(mustParse("https://a.example/a")) {
		t.Error("the last line was not left out")
	}
}
