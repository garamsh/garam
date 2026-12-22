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

	mu sync.Mutex
	// watching says the page listens; asked that it was asked to write,
	// and heard that it answered; closing that it said to close.
	watching, asked, heard, closing bool
	// signalled says a signal asked for the end, which nothing holds.
	signalled bool
}

// NewClosingService asks the page with ask, quiet where it is not to ask
// the person, and ends the app with quit.
func NewClosingService(ask func(quiet bool), quit func()) *ClosingService {
	return &ClosingService{ask: ask, quit: quit}
}

// Hold answers an attempt to close: true where the app stays open for
// the page to write first. A page that does not listen, or did not
// answer the last time it was asked, holds nothing open.
//
//wails:ignore
func (s *ClosingService) Hold() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.signalled || !s.watching || s.asked && !s.heard {
		return false
	}
	s.asked, s.heard = true, false
	s.ask(false)
	return true
}

// Signal ends the app for SIGINT, SIGTERM and the like, which a logout or
// a shutdown sends: the page is given [quitWait] to write and asks
// nothing, and a second signal waits for none of it.
//
//wails:ignore
func (s *ClosingService) Signal() {
	s.mu.Lock()
	wait := s.watching && !s.signalled
	s.signalled = true
	s.mu.Unlock()
	if !wait {
		s.quit()
		return
	}
	s.ask(true)
	time.AfterFunc(quitWait, s.quit)
}

// Watch says the page listens for [AppClosing].
func (s *ClosingService) Watch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watching, s.asked = true, false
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
	s.quit()
}
