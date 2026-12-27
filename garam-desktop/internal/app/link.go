package app

import (
	"context"
	"regexp"
	"sync"
)

// LinkOpened is the event that says an address was opened; the page
// takes it with LinkService.Take. frontend/src/core/place.ts spells it
// too.
const LinkOpened = "link:opened"

// SeatLink is what a garam://inbox/seat/ address names (ADR-0426). Any
// web page can open one, so the two are only matched against what the
// Inbox read from garam, and never put in a request, a command or a
// log.
type SeatLink struct {
	Organization string `json:"organization"`
	Request      string `json:"request"`
}

func (s SeatLink) address() string {
	return "garam://inbox/seat/" + s.Organization + "/" + s.Request
}

// seatLink is the whole of an address the app takes: an organization's
// identifier and a request's, each at most 63 and 64 characters.
var seatLink = regexp.MustCompile(`^garam://inbox/seat/` +
	`([a-z0-9](?:[-a-z0-9]{0,61}[a-z0-9])?)/` +
	`([a-z0-9](?:[-a-z0-9]{0,62}[a-z0-9])?)$`)

// Links holds the address last opened until the page takes it, so one
// opened before the page listens is not lost.
type Links struct {
	mu      sync.Mutex
	pending *SeatLink
	raise   func()
	told    func()
	// forward takes a launch in the window's place once it is set.
	forward func(args []string)
}

// Forward has every later launch told to to, which is another app that
// takes this one's place, and with it the address the page did not
// take.
func (l *Links) Forward(to func(args []string)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forward = to
	if l.pending != nil {
		to([]string{"garam-desktop", l.pending.address()})
	}
}

// Attach gives Links the window: raise brings it to the front and told
// tells its page. What was opened before is taken by the page as it
// loads.
func (l *Links) Attach(raise, told func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.raise, l.told = raise, told
}

// Launched takes the command line of a launch of the app, this one's or
// a later one's, which another process of the session may have made up.
// A launch with no argument raises the window; one with a single
// address the app takes raises it and is held for the page; any other
// does nothing.
func (l *Links) Launched(args []string) {
	var opened *SeatLink
	switch len(args) {
	case 1:
	case 2:
		parts := seatLink.FindStringSubmatch(args[1])
		if parts == nil {
			return
		}
		opened = &SeatLink{Organization: parts[1], Request: parts[2]}
	default:
		return
	}
	l.mu.Lock()
	if opened != nil {
		l.pending = opened
	}
	raise, told := l.raise, l.told
	forward := l.forward
	l.mu.Unlock()
	if forward != nil {
		forward(args)
		return
	}
	if raise == nil {
		return
	}
	raise()
	if opened != nil {
		told()
	}
}

func (l *Links) take() *SeatLink {
	l.mu.Lock()
	defer l.mu.Unlock()
	taken := l.pending
	l.pending = nil
	return taken
}

// LinkService is the page's side of Links.
type LinkService struct{ links *Links }

// NewLinkService answers the service over links.
func NewLinkService(links *Links) *LinkService { return &LinkService{links: links} }

// Take answers the address opened and not yet taken, or nil.
func (s *LinkService) Take(context.Context) *SeatLink { return s.links.take() }
