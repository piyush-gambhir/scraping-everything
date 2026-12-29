package scrape

import (
	"context"

	"github.com/piyush-gambhir/scraping-everything/internal/browser"
	"github.com/piyush-gambhir/scraping-everything/internal/pace"
	"github.com/piyush-gambhir/scraping-everything/internal/places"
	"github.com/piyush-gambhir/scraping-everything/internal/worker"
)

// What a site sends decides how much memory a page takes, and a caller decides how long its results wait.
// So every page takes its share of a fixed amount before it is read, and gives it back when the caller has
// the result.
const (
	// memoryPerPlace is the amount for each of the Config.Concurrency places. A page with the default
	// options takes 86 MB of it while it is read.
	memoryPerPlace = 96 << 20
	// largeMemory is what the reads that want more than memoryPerPlace share, on top. It is enough for the
	// largest page that a request can ask for, with a screenshot. There is half as much of it for each
	// place, if that is more.
	largeMemory = 432 << 20
	// copies is how often a result is in memory while it is handed over: as it is, as JSON, and as the
	// shorter buffer that the JSON has outgrown.
	copies = 3
)

// workMemory is what the processes that work on large pages take together, for each of the Config.Concurrency
// places. An ordinary page takes 64 MB or less besides. One with some hundred thousand links takes ten times as
// much, and such pages wait for each other.
const workMemory = 192 << 20

// takeMemory waits for memory. Reads that want much have some of their own, so that they do not wait for the
// ordinary ones, nor those for them.
func (s *Scraper) takeMemory(ctx context.Context, who any, amount int64) (*places.Place, error) {
	if amount > memoryPerPlace {
		return s.large.Enter(ctx, who, amount)
	}
	return s.memory.Enter(ctx, who, amount)
}

// maxAnswer is the most that a result may weigh, without its screenshot. All the formats of an ordinary
// page together stay below it.
func (o Options) maxAnswer() int { return int(5*o.MaxBytes) + 1<<20 }

// memory is the most that a page takes while it is read. Its result takes copies of what it weighs.
func (o Options) memory() int64 {
	size := copies*int64(o.maxAnswer()) + 8<<20
	if o.wants(Screenshot) {
		size += copies * browser.MaxScreenshot
	}
	return size
}

// share is what a read has taken from the others.
type share struct {
	turn                      *pace.Turn
	undelivered, slot, memory *places.Place
}

// finish gives back what only the reading needs. The result still takes memory, and does not count as
// delivered.
func (s *share) finish(weight int) {
	leave(&s.slot)
	if s.turn != nil {
		s.turn.Done()
		s.turn = nil
	}
	if s.memory != nil {
		s.memory.Shrink(copies * int64(weight))
	}
}

// giveBack gives back everything, for a read that starts again somewhere else.
func (s *share) giveBack() {
	if s.turn != nil {
		s.turn.Done()
		s.turn = nil
	}
	s.deliver()
}

// deliver gives back the rest, when nobody here needs the result any more.
func (s *share) deliver() {
	leave(&s.slot)
	leave(&s.undelivered)
	leave(&s.memory)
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

// takePlaces waits for room among the results that the caller has not taken yet, for memory, and for a place
// among all reads. The place is last, because nobody else can use it while it is held. It takes all of them
// or none.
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
	if r.memory, err = r.s.takeMemory(ctx, r.who, r.req.memory()); err != nil {
		return err
	}
	r.slot, err = r.s.slots.Enter(ctx, r.who, 1)
	return err
}

// weight is what the finished result takes.
func (r *reading) weight() int {
	return worker.Weigh(r.result) + worker.Weigh(r.links) + worker.Weigh(r.model)
}
