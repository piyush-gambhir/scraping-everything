package robots

import "testing"

func TestNoIndex(t *testing.T) {
	for value, want := range map[string]bool{
		"noindex": true, "NOINDEX, nofollow": true, "nofollow, none": true, "noindex nofollow": true, "None": true,
		"index, follow": false, "": false, "nofollow": false, "max-image-preview:none": false,
		"googlebot: noindex": false, "googlebot: nofollow, noindex": false, "otherbot: none": false,
		"ScrapingEverything: noindex": true, "scrapingeverything: nofollow, none": true,
		"googlebot: noindex, scrapingeverything: nofollow": false, "googlebot: nofollow, scrapingeverything: noindex": true,
		"max-snippet: 20, noindex": true, "unavailable_after: 25 Jun 2027 15:00:00 PST, noindex": true,
		"googlebot: max-snippet:-1, noindex": false,
		"googlebot: nofollow\nnoindex":       true, // a browser joins two headers like this
	} {
		if got := NoIndex([]string{"follow", value}, "ScrapingEverything"); got != want {
			t.Errorf("%q: got %v", value, got)
		}
	}
}
