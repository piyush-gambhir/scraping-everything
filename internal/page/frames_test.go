package page

import (
	"net/url"
	"testing"
)

func TestWhichFramesCount(t *testing.T) {
	at := &url.URL{Scheme: "https", Host: "www.bakery.co.uk", Path: "/"}
	for frame, want := range map[string]bool{
		"https://booking.bakery.co.uk/ads/x":                   true,
		"https://widget.resdiary.example/book":                 true,
		"https://www.youtube.com/embed/x":                      false,
		"https://www.google.com/maps/embed?pb=1":               false,
		"https://td.doubleclick.net/td/rul/1":                  false,
		"https://widget.intercom.io/x":                         false,
		"https://www.google.com/recaptcha/api2/anchor":         false,
		"https://other.co.uk/menu":                             true,
		"https://cdn.privacy-mgmt.com/index.html?message_id=1": false,
		"about:srcdoc": true,
	} {
		u, _ := url.Parse(frame)
		if got := OwnFrame(at, u, ""); got != want {
			t.Errorf("%s: got %v", frame, got)
		}
	}
	if OwnFrame(at, &url.URL{Scheme: "about", Opaque: "srcdoc"}, "google_ads_iframe_1") {
		t.Error("an advert without an address counts")
	}
}
