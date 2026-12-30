// Package detect tells a real page from an empty shell that needs a browser, and from a refusal.
package detect

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/page"
)

var needsScripts = regexp.MustCompile(`(?i)(enable|requires?|activate|turn on|without|need)\b.{0,40}\b(javascript|js)\b|javascript.{0,40}\b(disabled|required|enabled)`)

// Shell reports whether the page has scripts but next to nothing to read, so that a browser is
// likely to show more. A short page without scripts is just a short page.
func Shell(s page.Shape) bool {
	if s.Frames > 0 {
		return true // there is more to read, and only a browser gets it
	}
	if s.Scripts == 0 {
		return false
	}
	length := utf8.RuneCountInString(s.Text)
	switch {
	case s.EmptyRoot && length < 1000 && s.Links < 15:
		return true
	case length < 200 && s.Links < 15:
		return true
	case s.Running < 500, s.Running < maxNotice && s.Hidden > 2*length, s.Skeletons >= 5, s.OwnKinds >= 15:
		// Hardly anything but links, a page that hides itself, boxes that wait for something, or a page made of
		// components, which can keep their text where only a browser finds it.
		return true
	case length < 1300 && s.Scripts >= 20:
		return true
	case length < 600 && s.Links < 5 && (needsScripts.MatchString(s.NoScript) || needsScripts.MatchString(s.Text)):
		return true
	}
	return false
}

// Lacks reports whether the page has empty places that a script probably fills. Unlike a shell, there is something to read.
func Lacks(s page.Shape) bool { return s.Gaps.Sure > 0 && s.Scripts >= 3 }

// SendsOn reports whether a page with a meta refresh to another address is only there to send the reader on.
// Such a page often says so in a line, with a link for browsers that do not follow.
func SendsOn(s page.Shape) bool { return utf8.RuneCountInString(s.Text) < 300 && s.Links < 5 }

// Unfinished is Shell for a page from a browser. Its scripts have run, so a short page is a short page, and
// many pages keep a few empty boxes for good. Another browser is only worth its time when there is next to
// nothing.
func Unfinished(s page.Shape) bool {
	length := utf8.RuneCountInString(s.Text)
	return s.Scripts > 0 && s.Links < 15 && (length < 200 || s.EmptyRoot && length < 1000)
}

// A challenge page is short. The same words in a long article mean nothing.
const maxRefusalText = 1500

var (
	challengeSources = regexp.MustCompile(`captcha-delivery\.com|/cdn-cgi/challenge-platform/.*(orchestrate|h/[bg]/)|challenges\.cloudflare\.com|geo\.captcha|px-cloud\.net|px-captcha|awswaf\.com|token\.awswaf|_incapsula_resource|hcaptcha\.com|/recaptcha/|arkoselabs\.com|funcaptcha|perfdrive\.com|/sorry/index|friendlycaptcha`)
	challengeTitle   = regexp.MustCompile(`(?i)^(just a moment|attention required|security check|are you (a )?(human|robot)|robot check|verify(ing)? (you are|that you|your|you're)|human verification|captcha|bot verification|checking your browser|one more step|please wait\.\.\.|ddos-guard|vercel security checkpoint|pardon our interruption)`)
	challengeText    = regexp.MustCompile(`(?i)(verify|confirm|prove|make sure|check(ing)?)( that)? (you are|you're|you’re|if you are|your browser)\b.{0,40}\b(human|robot|bot|secure|before accessing)|complete the (captcha|security check)|enter the characters you see|unusual traffic from your|press (&|and) hold|i(’|'| a)m not a robot`)
	// wall is a robot check that names itself, so it needs no second sign.
	wall         = regexp.MustCompile(`(?i)protected and accelerated by imperva|verify that an actual human is the source of the traffic`)
	refusalTitle = regexp.MustCompile(`(?i)^(access (to this page has been )?denied|access restricted|403\b|forbidden\W*$|request (rejected|blocked)|blocked$|you have been blocked|error 10(05|06|09|10|15|20))|been blocked`)
	refusalText  = regexp.MustCompile(`(?i)(access (to this (page|site|website) )?(is|has been|was) (denied|blocked|restricted)|you don(’|')t have permission to access|you have been blocked|your (ip|request|access) (address )?(has been|was|is) (blocked|denied)|request unsuccessful\. incapsula|the requested url was rejected|automated (access|requests|traffic)[^.]{0,60}(not allowed|prohibited|blocked|denied))`)
	// These say nothing by themselves. Job adverts and spare parts have reference numbers too.
	refusalSign = regexp.MustCompile(`(?i)\bray id\b|\breference (#|id|no)|not (allowed|permitted|authori[sz]ed) to (view|access|visit|see)`)
	// bareRefusal is a page with nothing but the refusal, and maybe the name of the server.
	bareRefusal = regexp.MustCompile(`(?i)^((error )?403( forbidden)?|forbidden|access (denied|restricted)|request (rejected|blocked)|(you have been )?blocked)(\W+\w+){0,2}\W*$`)
	loginPath   = regexp.MustCompile(`(?i)(^|[/._-])(log-?in|sign-?in|signon|sso|auth|authorize|authenticate|account/login)([/._?-]|$)`)
)

// Refusal returns why a site did not give us the page, or nil if it did. s is nil when the body is
// not HTML.
func Refusal(status int, header http.Header, s *page.Shape) *fault.Error {
	if header.Get("Cf-Mitigated") == "challenge" || header.Get("X-Amzn-Waf-Action") != "" || header.Get("X-Vercel-Mitigated") == "challenge" {
		return captcha()
	}
	if s != nil && isChallenge(*s, status) {
		return captcha()
	}
	switch {
	case status == http.StatusUnauthorized:
		return fault.New(fault.LoginRequired, "the page needs an account")
	case status == http.StatusTooManyRequests:
		return fault.New(fault.RateLimited, "the site asks us to slow down")
	case status == http.StatusForbidden || status == http.StatusUnavailableForLegalReasons || status == 999:
		return fault.New(fault.Blocked, "the site refused us with status %d", status)
	}
	if status >= 300 && status < 400 {
		// Every redirect that leads somewhere has been followed.
		return fault.New(fault.HTTPError, "the site answered %d without a usable address", status)
	}
	if s != nil && isRefusal(*s) {
		return fault.New(fault.Blocked, "the site refused us")
	}
	if status >= 400 {
		e := fault.New(fault.HTTPError, "the site answered %d", status)
		e.Retryable = status >= 500 || status == http.StatusRequestTimeout
		return e
	}
	return nil
}

// NotThePage returns why a page that came with status 200 is probably not the one that was asked for, or nil.
// It goes by a few words, so it can be wrong, and the caller gets the content as well.
func NotThePage(requested, final *url.URL, status int, s *page.Shape) *fault.Error {
	switch {
	case s.Password && final.Path != requested.Path && loginPath.MatchString(final.Path):
		return fault.New(fault.LoginRequired, "the site sent us to a login page")
	case isLogin(*s):
		return fault.New(fault.LoginRequired, "the page is a login form")
	case s.Running < maxNotice && (saysNotFound(s.Title) || saysNotFound(s.Heading)):
		return fault.New(fault.NotFoundPage, "the site answered %d, but the page says that it was not found", status)
	case sentHome(requested, final):
		return fault.New(fault.NotFoundPage, "the site sent us to its home page instead")
	}
	return nil
}

// maxNotice is how much text the page may have besides links and menus to be a login form or a notice.
// An article about them has more.
const maxNotice = 1500

var signIn = regexp.MustCompile(`(?i)\b(log|sign)[ -]?(in|on)\b|\b(anmelden|anmeldung|einloggen|se connecter|connexion|identifiez-vous|iniciar sesi|acceder|accedi|inloggen|aanmelden|entrar)|ログイン|登录`)

func isLogin(s page.Shape) bool {
	if !s.SignIn || s.Running >= maxNotice {
		return false
	}
	return signIn.MatchString(s.Title) || signIn.MatchString(s.Heading) || s.Beside < 100 && loginPath.MatchString(s.SignInForm)
}

var (
	missing = regexp.MustCompile(`(?i)\b(page|site|content|product|item|article|file|document|url|resource|listing|post)\b.{0,30}\b(not found|(does not|doesn't|no longer|didn't) exist|(could not|couldn't|cannot|can't) be found)` +
		`|\b(cannot|can't|can not|couldn't|could not|didn't|unable to) (seem to )?find (the|that|this|your) (page|site|content|product|item|article|file)\b` +
		`|\bwe (cannot|can't|couldn't|could not) (seem to )?find what\b` +
		`|\b(seite|artikel|produkt)\b.{0,20} nicht (gefunden|vorhanden)|page (introuvable|non trouv)|page n'existe (pas|plus)` +
		`|página no (encontrada|existe)|página não (encontrada|existe)|pagina non trovata|pagina niet gevonden|ページが見つかりません`)
	// notFound is all that a part of the title says.
	notFound   = regexp.MustCompile(`(?i)^\W*((error|fehler|erreur|http)\W*)?404(\W+(error|fehler|page|not found))*\W*$|^\W*(not found|nicht gefunden)\W*$`)
	bareNumber = regexp.MustCompile(`^\W*404\W*$`)
	parts      = regexp.MustCompile(`\s[-–—|·•»]\s|[:|]`)
	names      = regexp.MustCompile(`\s[-–—|·•»]\s|\|`) // the parts of a title, with what follows a colon
	// explains is for pages about the error.
	explains = regexp.MustCompile(`(?i)\b(errors|explain(s|ed)?|how (to|do|we|i)|fix(ing|ed)?|why|what (is|are|does)|guide|meaning|examples?|tips)\b`)
	// home matches the addresses that stand for the home page.
	home = regexp.MustCompile(`(?i)^/*(([a-z]{2}([-_][a-z]{2})?|(index|default|home|main|start|welcome|app|web|global|world|international|intl)(\.\w+)?)(/+|$)){0,3}$`)
	// landing matches those where a site sends readers whose page is gone. The other names in home can be pages of their own.
	landing = regexp.MustCompile(`(?i)^/*(([a-z]{2}([-_][a-z]{2})?|(index|default|home)(\.\w+)?)(/+|$)){0,3}$`)
)

func saysNotFound(title string) bool {
	title = strings.ReplaceAll(title, "’", "'")
	for _, part := range names.Split(title, -1) {
		at := missing.FindStringIndex(part)
		if at == nil || explains.MatchString(part) {
			continue
		}
		// A question is for the reader: "Your item cannot be found?"
		if end := strings.IndexAny(part[at[1]:], ".!?"); end < 0 || part[at[1]+end] != '?' {
			return true
		}
	}
	list := parts.Split(title, -1)
	for i, part := range list {
		// Between two others, the number alone is more likely a name, as of a car.
		if notFound.MatchString(part) && (i == 0 || i == len(list)-1 || !bareNumber.MatchString(part)) {
			return true
		}
	}
	return false
}

// sentHome reports whether a site answered the address of a page with its home page, as many do for pages
// that are gone. A short address of another site or a campaign may well lead there.
func sentHome(requested, final *url.URL) bool {
	host := func(u *url.URL) string { return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") }
	return host(requested) == host(final) && !home.MatchString(requested.Path) &&
		landing.MatchString(final.Path) && final.RawQuery == "" && final.Fragment == ""
}

func captcha() *fault.Error {
	return fault.New(fault.Captcha, "the site wants proof that a person is asking")
}

func isShort(s page.Shape) bool { return len(s.Text) < maxRefusalText && s.Links < 15 }

func isChallenge(s page.Shape, status int) bool {
	if !isShort(s) {
		return false
	}
	if wall.MatchString(s.Text) {
		return true
	}
	signs := 0
	if challengeTitle.MatchString(s.Title) {
		signs++
	}
	if challengeText.MatchString(s.Text) || challengeText.MatchString(s.NoScript) {
		signs++
	}
	for _, source := range s.Sources {
		if challengeSources.MatchString(source) {
			signs++
			break
		}
	}
	// Plenty of ordinary short pages have one sign, such as a contact form with a CAPTCHA.
	refused := status == 403 || status == 429 || status == 503 || status == 405 || status == 202
	return signs >= 2 || (signs == 1 && refused)
}

func isRefusal(s page.Shape) bool {
	if !isShort(s) || len(s.Text) > 800 {
		return false
	}
	return refusalTitle.MatchString(s.Title) && (bareRefusal.MatchString(s.Text) || refusalText.MatchString(s.Text) || refusalSign.MatchString(s.Text)) ||
		len(s.Text) < 500 && refusalText.MatchString(s.Text) && s.Links < 5
}
