package fault

import "testing"

func TestFromOwnsError(t *testing.T) {
	cached := New(RobotsUnavailable, "unavailable")
	cached.Missing = []string{"price"}
	first := From(cached, Internal)
	first.Message = "mine"
	first.Missing[0] = "mine"
	if next := From(cached, Internal); next.Message != "unavailable" || next.Missing[0] != "price" {
		t.Errorf("shared: %+v", next)
	}
}
