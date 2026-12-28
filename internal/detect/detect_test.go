package detect

import (
	"cmp"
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

func TestUnfinished(t *testing.T) {
	const script = `<script src="/app.js"></script>`
	for name, tc := range map[string]struct {
		source string
		want   bool
	}{
		"a short page":          {script + strings.Repeat(`<a href="/x">x</a> `, 20) + `<h1>Salon</h1><p>Open from nine to five.</p>`, false},
		"a short text":          {script + `<p>` + long[:300], false},
		"nothing yet":           {script + `<div id="root"></div>`, true},
		"next to nothing":       {script + `<p>Loading</p>`, true},
		"boxes are still empty": {script + `<p>` + long + strings.Repeat(`<div class="skeleton"></div>`, 5), true},
	} {
		if got := Unfinished(shape(t, tc.source)); got != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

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
		"old example.com":             {`<title>Example Domain</title><div><h1>Example Domain</h1><p>This domain is for use in illustrative examples in documents.</p><p><a href="https://www.iana.org/domains/example">More information...</a></p></div>`, false},
		"new example.com":             {`<title>Example Domain</title><p>This domain is for use in documentation examples without needing permission.</p><script src=/s.js></script>`, true},
		"short page without scripts":  {`<h1>Closed</h1><p>We are closed today.</p>`, false},
		"empty page without scripts":  {``, false},
		"data is not a script":        {`<script type="application/ld+json">{}</script><p>Short.</p>`, false},
		"server-rendered app":         {script + `<div id="__next"><p>` + long + `</p></div>`, false},
		"short page with menu":        {script + links + `<p>Welcome to the shop. We are open from nine to five, and closed on Sundays.</p>`, true},
		"menu and enough text":        {script + links + `<p>` + long[:600] + `</p>`, false},
		"placeholders":                {script + links + long + strings.Repeat(`<div class="styles_ndsPlaceholder__6h"><div></div></div>`, 5), true},
		"placeholders of pictures":    {script + links + long + strings.Repeat(`<div class="placeholder"><img src="/a.jpg"></div>`, 5) + strings.Repeat(`<input class="with-placeholder">`, 5), false},
		"a page in a frame":           {`<p>` + long + `</p><iframe src="https://booking.example/x" width="600" height="400"></iframe>`, true},
		"a page of frames":            {`<frameset><frame src="/a"><frame src="/b"></frameset>`, true},
		"other frames":                {`<p>` + long + `</p><iframe src="https://www.youtube.com/embed/x"></iframe><iframe src="/x" width="1" height="1"></iframe><iframe src="/y" style="display:none"></iframe><iframe src="about:blank"></iframe>`, false},
		"made of components":          {script + links + long + `<a-a>1</a-a><a-b>2</a-b><a-c></a-c><a-d></a-d><a-e></a-e><a-f></a-f><a-g></a-g><a-h></a-h><a-i></a-i><a-j></a-j><a-k></a-k><a-l></a-l><a-m></a-m><a-n></a-n><a-o></a-o>`, true},
		"many of one component":       {script + links + long + strings.Repeat(`<shop-card>Rye</shop-card>`, 40), false},
		"article with noscript":       {script + `<noscript>Enable JavaScript for comments.</noscript><p>` + long, false},
		"page that hides itself":      {script + links + `<p>Coffee</p><div style="display:none">` + long + `</div>`, true},
		"page with a closed menu":     {script + links + `<div hidden>` + long + `</div><p>` + long + long + `</p>`, false},
		"nothing but links":           {script + strings.Repeat(links, 5) + `<div class="list"></div>`, true},
		"links, without scripts":      {strings.Repeat(links, 5), false},
		"many scripts, little text":   {strings.Repeat(script, 20) + links + long[:900], true},
		"many scripts, much text":     {strings.Repeat(script, 20) + links + long, false},
		"grey boxes":                  {script + links + long + strings.Repeat(`<div class="ProductSkeleton_box"></div>`, 5), true},
		"one grey box":                {script + links + long + `<div class="skeleton"></div>`, false},
		"boxes that have been filled": {script + links + long + strings.Repeat(`<div class="skeleton">Lamp</div>`, 5), false},
	} {
		if got := Shell(shape(t, tc.source)); got != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

// Pages that answer 200 and are not what was asked for.
func TestNotThePage(t *testing.T) {
	const form = `<form action="/session"><input name="user"><input type="password"></form>`
	menu := `<nav>` + strings.Repeat(`<a href="/shop">Lamps and shades for every room</a> `, 60) + `</nav>`
	for name, tc := range map[string]struct {
		source, asked, final string
		want                 fault.Code
	}{
		"title":                        {source: `<title>Page not found - Lumen</title>` + menu, want: fault.NotFoundPage},
		"title with a number":          {source: `<title>404 | Lumen</title><h1>Oh dear</h1>`, want: fault.NotFoundPage},
		"heading":                      {source: `<title>Lumen</title>` + menu + `<h1>Sorry, we can’t find that page</h1><p>Try our search.</p>`, want: fault.NotFoundPage},
		"heading, no longer there":     {source: `<title>Lumen</title><h1>This page no longer exists</h1>`, want: fault.NotFoundPage},
		"product":                      {source: `<title>Product not found</title><p>It may have sold out.</p>`, want: fault.NotFoundPage},
		"German":                       {source: `<title>Seite nicht gefunden – Lumen</title>`, want: fault.NotFoundPage},
		"French":                       {source: `<h1>Page introuvable</h1>`, want: fault.NotFoundPage},
		"Spanish":                      {source: `<title>Página no encontrada</title>`, want: fault.NotFoundPage},
		"deep address to home":         {source: `<title>Lumen</title>` + long, asked: "/lamps/oak", final: "/", want: fault.NotFoundPage},
		"article about 404 pages":      {source: `<title>Page not found: how to write a good 404 page</title><h1>How to write a good 404 page</h1><p>` + long + long},
		"short article about them":     {source: `<title>Ten great 404 pages | Blog</title><h1>Ten great 404 pages</h1><p>We picked ten that we like.</p>`},
		"product with the number":      {source: `<title>Lamp 404 oak | Lumen</title><h1>Lamp 404 oak</h1><p>In stock.</p>`},
		"number in a longer one":       {source: `<title>Part 40412</title><h1>Part 40412</h1>`},
		"a band":                       {source: `<title>Lost and found</title><h1>Lost and found</h1><p>Umbrellas and gloves.</p>`},
		"help page":                    {source: `<title>Help</title><h1>Can’t find what you are looking for?</h1><p>Call us.</p>`},
		"home, by its other name":      {source: long, asked: "/index.html", final: "/"},
		"home, by its language":        {source: long, asked: "/en-gb/", final: "/"},
		"home, from a campaign":        {source: long, asked: "/radio", final: "/?utm_source=radio"},
		"part of the home page":        {source: long, asked: "/prices", final: "/#prices"},
		"login by title":               {source: `<title>Sign in | Lumen</title>` + form, want: fault.LoginRequired},
		"login by heading":             {source: `<title>Lumen</title><h1>Log in to your account</h1>` + form, want: fault.LoginRequired},
		"login by form address":        {source: `<title>Lumen</title><form action="/account/login"><input type="password"></form>`, want: fault.LoginRequired},
		"login in German":              {source: `<title>Anmelden</title>` + form, want: fault.LoginRequired},
		"change of password":           {source: `<title>Change your password</title><h1>Change your password</h1>` + strings.Repeat(form, 2)},
		"new account":                  {source: `<title>Create an account</title><h1>Create an account</h1>` + form + `<p>Or sign in.</p>`},
		"shop with sign-in at the top": {source: `<title>Lumen</title><header><form action="/login"><input type="password"></form></header><h1>Lamps</h1><p>` + long},
		"shop with a hidden sign-in":   {source: `<title>Lumen</title><div hidden><h2>Sign in</h2><form action="/login"><input type="password"></form></div><h1>Lamps</h1><p>Three lamps.</p>`},
		"article on signing in":        {source: `<title>How to sign in to your router</title><h1>How to sign in to your router</h1><p>` + long},
	} {
		t.Run(name, func(t *testing.T) {
			asked, _ := url.Parse("https://site.example" + cmp.Or(tc.asked, "/page"))
			final, _ := url.Parse("https://site.example" + cmp.Or(tc.final, tc.asked, "/page"))
			s := shape(t, tc.source)
			got := Refusal(asked, final, 200, nil, &s)
			switch {
			case got == nil && tc.want != "":
				t.Errorf("got nothing, want %s", tc.want)
			case got != nil && got.Code != tc.want:
				t.Errorf("got %s, want %q", got.Code, tc.want)
			}
		})
	}
	// A short address may lead to the home page of another site.
	s := shape(t, long)
	short, _ := url.Parse("https://lnk.example/x7")
	home, _ := url.Parse("https://www.site.example/")
	if got := Refusal(short, home, 200, nil, &s); got != nil {
		t.Errorf("short address: got %v", got)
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
		"a job advert":         {source: `<title>Baker</title><h1>Baker</h1><p>Please quote reference no. 4471 when you apply.</p>`, status: 200},
		"a spare part":         {source: `<title>Hinge</title><h1>Hinge</h1><p>Reference #A-77. In stock.</p>`, status: 200},
		"a note":               {source: `<h1>List</h1><p>For reference not everything is listed here.</p>`, status: 200},
		"a guide to rays":      {source: `<title>Manta ray ID guide</title><h1>Manta ray ID guide</h1><p>Look at the spots.</p>`, status: 200},
		"a pool rule":          {source: `<title>Pool</title><h1>Pool</h1><p>Children under ten are not allowed to enter alone.</p>`, status: 200},
		"forbidden, in words":  {source: `<title>Forbidden</title><p>You are not allowed to view this page.</p>`, status: 200, want: fault.Blocked},
		"denied, with a ray":   {source: `<title>Access denied | shop.example</title><p>Sorry. Ray ID: 8f1a2b3c</p>`, status: 200, want: fault.Blocked},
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
