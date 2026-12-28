package scrape

import (
	"context"

	"github.com/piyush-gambhir/scraping-everything/internal/pace"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
)

// share is what a read has taken from the others.
type share struct {
	turn              *pace.Turn
	undelivered, slot *places.Place
}

// finish gives back what only the reading needs. The result does not count as delivered.
func (s *share) finish() {
	leave(&s.slot)
	if s.turn != nil {
		s.turn.Done()
		s.turn = nil
	}
}

// deliver gives back the rest, when nobody here needs the result any more.
func (s *share) deliver() {
	leave(&s.slot)
	leave(&s.undelivered)
}

func leave(p **places.Place) {
	if *p != nil {
		(*p).Leave()
		*p = nil
	}
}

// over is a context for those who do not want to wait.
var over = func() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}()

// takePlaces waits for room among the results that the caller has not taken yet, and for a place among all
// reads. It takes both or none.
func (r *reading) takePlaces(ctx context.Context) (err error) {
	defer func() {
		if err != nil {
			r.deliver()
		}
	}()
	if r.how.undelivered != nil {
		if r.undelivered, err = r.how.undelivered.Enter(ctx, r.who, 1); err != nil {
			return err
		}
	}
	r.slot, err = r.s.slots.Enter(ctx, r.who, 1)
	return err
}
