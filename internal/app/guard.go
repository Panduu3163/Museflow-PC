package app

import (
	"log"
	"runtime/debug"
	"time"
)

// guard is deferred round work whose failure should cost that work and not the
// whole app: the music goes on, and the log says what broke.
func guard(what string) {
	if p := recover(); p != nil {
		log.Printf("%s failed: %v\n%s", what, p, debug.Stack())
	}
}

// run does fn apart from the screen; shutdown waits for it.
func (a *App) run(fn func()) {
	a.work.Go(func() {
		defer guard("a background task")
		fn()
	})
}

// stall notes in the log when the window could not answer for a while, which
// is what is felt as lag, so that it can be traced afterwards.
type stall struct{ noted time.Time }

const (
	lateAfter = 250 * time.Millisecond
	slowAfter = 100 * time.Millisecond
)

// watch runs fn on the screen's thread, having been asked for at posted.
func (s *stall) watch(posted time.Time, fn func()) {
	began := time.Now()
	defer func() {
		late, took := began.Sub(posted), time.Since(began)
		if (late > lateAfter || took > slowAfter) && time.Since(s.noted) > 10*time.Second {
			s.noted = time.Now()
			log.Printf("the window was busy: it answered after %v and the work took %v", late.Round(time.Millisecond), took.Round(time.Millisecond))
		}
	}()
	defer guard("the clock")
	fn()
}
