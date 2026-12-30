package htmlpage

import "testing"

// TestPurposeOfDetails has fields that no longer belong to a parsed page.
func TestPurposeOfDetails(t *testing.T) {
	p, err := Parse(`<form><label>Card number <input name="a"></label><label>Your email <input name="b"></label><label>Business card design <input name="c"></label></form>`, "https://a.example/")
	if err != nil {
		t.Fatal(err)
	}
	fields := p.Details().Forms[0].Fields
	for i, want := range []Ask{AskPrivate, AskEmail, ""} {
		if got := fields[i].Purpose(); got != want || fields[i].Asks != want {
			t.Errorf("%s: got %q and %q, want %q", fields[i].Label, got, fields[i].Asks, want)
		}
	}
}
