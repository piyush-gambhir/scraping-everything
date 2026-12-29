package page

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

// Frames are part of the page that a visitor sees, unless they come from someone else and are there for
// something else: adverts, chats, videos, maps, consent and CAPTCHAs. A browser does not even load those.

// others finds such frames by their address, or by their name if they have none.
var others = regexp.MustCompile(`(?i)doubleclick|googlesyndication|google_ads|googleads|adservice|amazon-adsystem|adnxs|criteo|taboola|outbrain|rubiconproject|pubmatic|openx\.net|teads|/ads?/` +
	`|googletagmanager|analytics|pixel|facebook\.com/(tr|plugins)|platform\.twitter|syndication\.twitter|platform\.linkedin|addthis|sharethis` +
	`|intercom|drift\.com|driftt\.com|tawk\.to|crisp\.chat|zendesk|zdassets|livechat|tidio|olark|freshchat|hubspot\.com/conversations|liveperson|gorgias|chat-?widget` +
	`|youtube|youtu\.be|vimeo|wistia|vidyard|brightcove|jwplayer|jwplatform|dailymotion|loom\.com|spotify|soundcloud` +
	`|google\.[a-z.]+/maps|maps\.google|mapbox|openstreetmap|arcgis|bing\.com/maps` +
	`|onetrust|cookielaw|cookiebot|consent|trustarc|usercentrics|didomi|privacy-mgmt|cmp\.` +
	`|recaptcha|hcaptcha|challenges\.cloudflare|captcha|arkoselabs|js\.stripe|m\.stripe|paypal|accounts\.google`)

// OwnFrame reports whether a frame belongs to the page: it is from the same site, or it is there for its
// content. name is all that the element says about itself, for a frame without an address.
func OwnFrame(at *url.URL, frame *url.URL, name string) bool {
	if frame.Host == "" {
		return !others.MatchString(name)
	}
	return SameSite(at, frame) || !others.MatchString(frame.Host+frame.Path)
}

// smallFrame reports whether the HTML itself says that a frame is too small to show something.
func smallFrame(n *html.Node) bool {
	style := styleOf(attr(n, "style"))
	for name, least := range map[string]float64{"width": 50, "height": 30} {
		for _, value := range []string{attr(n, name), style[name], style["max-"+name]} {
			if size, ok := pixels(value); ok && size < least {
				return true
			}
		}
	}
	return false
}

// SameSite reports whether two addresses are of the same site, whatever the subdomain.
func SameSite(a, b *url.URL) bool { return Site(a) == Site(b) }

// Site is the part of a host's name that somebody has registered, or all of it if there is none.
func Site(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	if site, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return site
	}
	return host
}
