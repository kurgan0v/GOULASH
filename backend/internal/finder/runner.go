package finder

import (
	"context"
	"sync"
	"time"

	"goulash/internal/storage"
)

// SearchDeadline is the longest a search may run, waiting for its turn included.
const SearchDeadline = 5 * time.Minute

// Runner runs searches in the background, at most a fixed number at once, so that a burst of
// searches queues instead of overloading the paid services. Searches waiting for their turn show
// the stage they were created with.
type Runner struct {
	finder *Finder
	ctx    context.Context
	slots  chan struct{}
	wg     sync.WaitGroup
}

// NewRunner returns a runner whose searches end when ctx ends.
func NewRunner(ctx context.Context, f *Finder, parallel int) *Runner {
	return &Runner{finder: f, ctx: ctx, slots: make(chan struct{}, parallel)}
}

// Start runs the search in the background.
func (r *Runner) Start(s storage.Search) {
	r.wg.Go(func() {
		ctx, cancel := context.WithTimeout(r.ctx, SearchDeadline)
		defer cancel()
		select {
		case r.slots <- struct{}{}:
			defer func() { <-r.slots }()
		case <-ctx.Done():
		}
		r.finder.Run(ctx, s)
	})
}

// Wait waits for every started search to finish; cancel the context of the runner first to make
// them stop.
func (r *Runner) Wait() {
	r.wg.Wait()
}
