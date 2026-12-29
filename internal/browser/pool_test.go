package browser

import (
	"testing"

	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

func TestIdleBrowserForgetsCaller(t *testing.T) {
	p := Pool{slots: places.New(1)}
	b := &process{pipe: &pipe{done: make(chan struct{})}, slot: p.slots.Ask("caller", 1)}
	p.release(b, true)
	defer b.idle.Stop()
	if b.slot != nil || p.slots.Used() != 0 {
		t.Error("idle browser retained caller")
	}
}
