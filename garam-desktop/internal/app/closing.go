package app

import (
	"sync"
	"time"
)

// AppClosing is emitted when the app is asked to close while the page
// may hold something unwritten.
const AppClosing = "app-closing"

// quitWait is how long a signalled quit waits for the page to write.
const quitWait = 5 * time.Second

// ClosingService holds the app open until the page has written what it
// holds: destroying the window runs nothing of the page's own, so the
// core asks before it does (ADR-0370).
type ClosingService struct {
	ask  func(quiet bool)
	quit func()
	// run is told of the page's first sign and of the end.
	run closingRun

	mu sync.Mutex
	// watching says the page listens; asked that it was asked to write,
	// and heard that it answered; closing that it said to close.
	watching, asked, heard, closing bool
	// signalled says a signal asked for the end, which nothing holds.
	signalled bool
	// changing says that another app is being started in this one's
	// place, for which the window stays, and changed that this is over.
	changing, changed bool
	// cleanQuit has an attempt to close held by nothing where the page
	// last said it holds nothing unwritten; told says the page said
	// either since it began to listen, and seq orders what it says.
	cleanQuit, told, unwritten bool
	seq                        int64
}

// NewClosingService asks the page with ask, quiet where it is not to ask
// the person, and ends the app with quit.
func NewClosingService(ask func(quiet bool), quit func(), options ...ClosingOption) *ClosingService {
	s := &ClosingService{ask: ask, quit: quit, run: noRun{}}
	for _, o := range options {
		o(s)
	}
	return s
}

// closingRun is what the launcher learns of the app from
// (launched.Run).
type closingRun interface {
	Shown()
	Ends()
}

type noRun struct{}

func (noRun) Shown() {}
func (noRun) Ends()  {}

// ClosingOption sets one part of the service.
type ClosingOption func(*ClosingService)

// WithRun tells run that the page is shown, which its listening says,
// and that the app was told to end.
func WithRun(run closingRun) ClosingOption {
	return func(s *ClosingService) { s.run = run }
}

// WithCleanQuit lets an attempt to close through at once where the page
// last said it holds nothing unwritten (Unwritten). macOS takes a held
// quit for a refused one, which stops a logout.
func WithCleanQuit() ClosingOption {
	return func(s *ClosingService) { s.cleanQuit = true }
}

// Hold answers an attempt to close: true where the app stays open for
// the page to write first. A page that does not listen, or did not
// answer the last time it was asked, holds nothing open, and nor, with
// [WithCleanQuit], does one that says it holds nothing unwritten.
//
//wails:ignore
func (s *ClosingService) Hold() bool {
	s.mu.Lock()
	changing, changed := s.changing && !s.signalled, s.changed
	s.mu.Unlock()
	if changing || changed {
		// The run was told of the end already.
		return changing
	}
	if s.held() {
		s.ask(false)
		return true
	}
	s.run.Ends()
	return false
}

func (s *ClosingService) held() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	clean := s.cleanQuit && s.told && !s.unwritten
	if s.closing || s.signalled || !s.watching || s.asked && !s.heard || clean {
		return false
	}
	s.asked, s.heard = true, false
	return true
}

// Signal ends the app for SIGINT, SIGTERM and the like, which a logout or
// a shutdown sends: the page is given [quitWait] to write and asks
// nothing, and a second signal waits for none of it.
//
//wails:ignore
func (s *ClosingService) Signal() {
	s.mu.Lock()
	wait := s.watching && !s.signalled && !s.changing && !s.changed
	s.signalled = true
	s.mu.Unlock()
	s.run.Ends()
	if !wait {
		s.quit()
		return
	}
	s.ask(true)
	time.AfterFunc(quitWait, s.quit)
}

// Changes holds the window until another app shows itself in its place:
// the page wrote what it holds, and is asked no more. The app was told
// to end.
//
//wails:ignore
func (s *ClosingService) Changes() {
	s.mu.Lock()
	s.changing = true
	s.mu.Unlock()
	s.run.Ends()
}

// Follows lets the window go, since another app took its place, or
// since none did and this one holds its data no more.
//
//wails:ignore
func (s *ClosingService) Follows() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changing, s.changed = false, true
}

// Watch says the page listens for [AppClosing].
func (s *ClosingService) Watch() {
	s.mu.Lock()
	s.watching, s.asked, s.told = true, false, false
	s.mu.Unlock()
	s.run.Shown()
}

// Unwritten is the page saying whether it holds writing not yet kept,
// or a person's hand is where it may write. Calls are answered in no
// order, so one whose seq an earlier call passed says nothing.
func (s *ClosingService) Unwritten(seq int64, holds bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq <= s.seq {
		return
	}
	s.seq, s.told, s.unwritten = seq, true, holds
}

// Heard says the page is writing what it holds.
func (s *ClosingService) Heard() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heard = true
}

// Stay says the person keeps the app open.
func (s *ClosingService) Stay() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = false
}

// Close ends the app: all is written, or the person gives up the rest.
func (s *ClosingService) Close() {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	s.run.Ends()
	s.quit()
}
