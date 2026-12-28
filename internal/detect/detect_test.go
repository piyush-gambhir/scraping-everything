package detect

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

func shape(t *testing.T, source string) page.Shape {
	t.Helper()
	p, err := page.Parse(source, &url.URL{Scheme: "https", Host: "site.example"})
	if err != nil {
		t.Fatal(err)
	}
	return p.Shape()
}

var long = strings.Repeat("Plenty of ordinary words that a person would read. ", 40)

func TestShell(t *testing.T) {
	const script = `<script src="/app.js"></script>`
	links := strings.Repeat(`<a href="/x">x</a> `, 20)
	for name, tc := range map[string]struct {
		source string
		want   bool
	}{
		"empty root":             {script + `<div id="root"></div>`, true},
		"loading text":           {script + `<div id="app">Loading...</div>`, true},
		"root next to a footer":  {script + `<div id="root"></div><footer>` + long[:500] + `</footer>`, true},
		"told to enable scripts": {script + `<noscript>Please enable JavaScript to continue.</noscript><p>` + long[:300], true},
		"no words, unknown root": {script + `<div class="x"></div>`, true},
		"list still to come":     {script + `<h1>Quotes</h1><a href="/login">Login</a> <a href="/2">Next</a> <a href="/a">A</a> <a href="/b">B</a> <a href="/c">C</a>`, true},
		// example.com as it used to be, and with the script that now adds translations and a link.
		"old example.com":            {`<title>Example Domain</title><div><h1>Example Domain</h1><p>This domain is for use in illustrative examples in documents.</p><p><a href="https://www.iana.org/domains/example">More information...</a></p></div>`, false},
		"new example.com":            {`<title>Example Domain</title><p>This domain is for use in documentation examples without needing permission.</p><script src=/s.js></script>`, true},
		"short page without scripts": {`<h1>Closed</h1><p>We are closed today.</p>`, false},
		"empty page without scripts": {``, false},
		"data is not a script":       {`<script type="application/ld+json">{}</script><p>Short.</p>`, false},
		"server-rendered app":        {script + `<div id="__next"><p>` + long + `</p></div>`, false},
		"short page with menu":       {script + links + `<p>Welcome.</p>`, false},
		"article with noscript":      {script + `<noscript>Enable JavaScript for comments.</noscript><p>` + long, false},
	} {
		if got := Shell(shape(t, tc.source)); got != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestRefusal(t *testing.T) {
	const site = "https://site.example"
	for name, tc := range map[string]struct {
		source string
		status int
		header http.Header
		final  string
		want   fault.Code
	}{
		"ordinary page":        {source: `<title>Shop</title>` + long, status: 200},
		"article on captchas":  {source: `<title>Are you a robot? How CAPTCHA works</title><h1>CAPTCHA</h1><p>Sites ask you to verify you are human.</p>` + long + `<script src="https://www.google.com/recaptcha/api.js"></script>`, status: 200},
		"contact form":         {source: `<title>Contact</title><form action="/send"><input name="m"></form><script src="https://www.google.com/recaptcha/api.js"></script>`, status: 200},
		"article on denials":   {source: `<title>Access denied: a history</title>` + long, status: 200},
		"cloudflare header":    {source: `<title>Just a moment...</title>`, status: 403, header: http.Header{"Cf-Mitigated": {"challenge"}}, want: fault.Captcha},
		"cloudflare page":      {source: `<title>Just a moment...</title><script src="/cdn-cgi/challenge-platform/h/b/orchestrate/chl_page/v1"></script>`, status: 200, want: fault.Captcha},
		"datadome":             {source: `<title>shop.example</title><script src="https://ct.captcha-delivery.com/c.js"></script><p>Please enable JS`, status: 403, want: fault.Captcha},
		"recaptcha wall":       {source: `<title>Robot check</title><p>I'm not a robot</p><script src="https://www.google.com/recaptcha/api.js"></script>`, status: 200, want: fault.Captcha},
		"plain 403":            {source: `<h1>403 Forbidden</h1>`, status: 403, want: fault.Blocked},
		"403 without a page":   {status: 403, want: fault.Blocked},
		"denied with 200":      {source: `<title>Access Denied</title><h1>Access Denied</h1><p>You don't have permission to access this server. Reference #18.</p>`, status: 200, want: fault.Blocked},
		"denied, no reason":    {source: `<title>Access Denied</title><h1>Access Denied</h1>`, status: 200, want: fault.Blocked},
		"forbidden with 200":   {source: `<title>403 Forbidden</title><center><h1>403 Forbidden</h1></center><hr><center>nginx</center>`, status: 200, want: fault.Blocked},
		"a shop called so":     {source: `<title>Forbidden Planet | Comics</title><h1>Forbidden Planet</h1><p>Comics and toys.</p>`, status: 200},
		"a film called so":     {source: `<title>Access Denied - a film</title><h1>Access Denied</h1><p>Thriller, 98 minutes. In cinemas from Friday.</p>`, status: 200},
		"moved to nowhere":     {source: `<title>Moved</title><p>Found</p>`, status: 302, want: fault.HTTPError},
		"moved, no page":       {status: 301, want: fault.HTTPError},
		"401":                  {status: 401, want: fault.LoginRequired},
		"429":                  {status: 429, want: fault.RateLimited},
		"404":                  {source: `<h1>Not found</h1>`, status: 404, want: fault.HTTPError},
		"500":                  {status: 500, want: fault.HTTPError},
		"sent to login":        {source: `<form><input type="password"></form>`, status: 200, final: "/account/login?next=/orders", want: fault.LoginRequired},
		"asked for login page": {source: `<form><input type="password"></form>`, status: 200},
		"shop with login box":  {source: `<form><input type="password"></form>` + long, status: 200, final: "/welcome"},
	} {
		t.Run(name, func(t *testing.T) {
			requested, _ := url.Parse(site + "/page")
			final := requested
			if tc.final != "" {
				final, _ = url.Parse(site + tc.final)
			}
			var s *page.Shape
			if tc.source != "" {
				got := shape(t, tc.source)
				s = &got
			}
			got := Refusal(requested, final, tc.status, tc.header, s)
			switch {
			case got == nil && tc.want != "":
				t.Errorf("got nothing, want %s", tc.want)
			case got != nil && got.Code != tc.want:
				t.Errorf("got %s, want %q", got.Code, tc.want)
			}
		})
	}
}
