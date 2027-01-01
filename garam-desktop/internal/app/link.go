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

// Link is what a garam:// address names. Any web page can open one, so
// its values are only matched against what the app read from garam, and
// never put in a request, a command or a log.
type Link struct {
	// Screen is the screen it moves to.
	Screen LinkScreen `json:"screen"`
	// Organization is the organization whose screen it is.
	Organization string `json:"organization"`
	// Request is the seat request of a [LinkSeat], empty of another.
	Request string `json:"request"`
}

// LinkScreen is a screen an address moves to.
type LinkScreen string

const (
	// LinkSeat is the Inbox at a seat request (ADR-0426).
	LinkSeat LinkScreen = "seat"
	// LinkSlack is Settings at the person's own Slack account
	// (ADR-0489).
	LinkSlack LinkScreen = "slack"
)

func (l Link) address() string {
	if l.Screen == LinkSlack {
		return "garam://settings/slack/" + l.Organization
	}
	return "garam://inbox/seat/" + l.Organization + "/" + l.Request
}

// organizationPart is an organization's identifier in an address, of at
// most 63 characters.
const organizationPart = `([a-z0-9](?:[-a-z0-9]{0,61}[a-z0-9])?)`

// seatLink and slackLink are each the whole of an address the app
// takes. A request's identifier is at most 64 characters.
var (
	seatLink = regexp.MustCompile(`^garam://inbox/seat/` + organizationPart +
		`/([a-z0-9](?:[-a-z0-9]{0,62}[a-z0-9])?)$`)
	slackLink = regexp.MustCompile(`^garam://settings/slack/` + organizationPart + `$`)
)

// linkOf reads address, and answers nil for one the app does not take.
func linkOf(address string) *Link {
	if parts := seatLink.FindStringSubmatch(address); parts != nil {
		return &Link{Screen: LinkSeat, Organization: parts[1], Request: parts[2]}
	}
	if parts := slackLink.FindStringSubmatch(address); parts != nil {
		return &Link{Screen: LinkSlack, Organization: parts[1]}
	}
	return nil
}

// Links holds the address last opened until the page takes it, so one
// opened before the page listens is not lost.
type Links struct {
	mu      sync.Mutex
	pending *Link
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
	var opened *Link
	switch len(args) {
	case 1:
	case 2:
		if opened = linkOf(args[1]); opened == nil {
			return
		}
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

func (l *Links) take() *Link {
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
func (s *LinkService) Take(context.Context) *Link { return s.links.take() }
