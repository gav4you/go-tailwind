package gotw

import (
	"context"
	"time"
)

// Event is one build of Watch.
type Event struct {
	// Result is the current stylesheet. When Err is set it is the last one
	// that built, empty if none has yet.
	Result
	// Err is why this build failed. Watch goes on, and builds again at the
	// next save.
	Err error
	// Changed lists the files added, edited or removed since the last event,
	// in order: content files, the config and the input CSS, as absolute
	// slash-separated paths. It is nil for the first event.
	Changed []string
	// Took is how long the build took.
	Took time.Duration
}

// Watch builds the stylesheet and calls fn, and again each time the config,
// the input CSS or a content file is saved, until ctx is done.
//
// fn is called for every build, one at a time and in order, from the
// goroutine that called Watch: also for one that failed, and for a save that
// left the stylesheet as it was. A failed build does not end Watch, even if
// it is the first: it builds again once a file is saved. Watch itself writes
// no files and prints nothing.
//
// It returns nil once ctx is done, and an error at once if o has a mistake
// that no edit can put right, such as an unknown plugin.
func Watch(ctx context.Context, o Options, fn func(Event)) error {
	return NewBuilder(o).Watch(ctx, fn)
}

// Watch is the function Watch on this Builder. Build can be called at the
// same time, for example to serve the stylesheet: the two share their work,
// and fn still hears of every change that Build was the first to see.
func (b *Builder) Watch(ctx context.Context, fn func(Event)) error {
	if err := b.o.check(); err != nil {
		return err
	}
	first, rev, lastErr := true, 0, ""
	for ctx.Err() == nil {
		start := time.Now()
		b.mu.Lock()
		b.update()
		ev := Event{Result: b.res, Err: b.err, Changed: b.changedSince(rev), Took: time.Since(start)}
		rev = b.rev
		b.mu.Unlock()
		errText := ""
		if ev.Err != nil {
			errText = ev.Err.Error()
		}
		if first || len(ev.Changed) > 0 || errText != lastErr {
			if first {
				ev.Changed = nil
			}
			fn(ev)
		}
		first, lastErr = false, errText
		select {
		case <-ctx.Done():
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}
