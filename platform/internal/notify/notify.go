package notify

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/platform/internal/user"
)

// Kind is what happened: one of the kinds a member turns on or off.
type Kind string

const (
	// Chat is a bot writing to the member.
	Chat Kind = "chats"
	// HandOff is an item handed to the member.
	HandOff Kind = "handOffs"
)

// The bounds on what is mailed (ADR-0286). A member is mailed at most
// MaxMailsPerHour times an hour, whatever happened: events are held for
// Window and sent as one mail, at most MaxHeld of them, and the mail
// that would be over the hour's bound is dropped and logged.
const (
	Window          = 2 * time.Minute
	MaxHeld         = 20
	MaxMailsPerHour = 6
	// MaxRecipients bounds what is held across members, so a burst of
	// events cannot grow the queue without limit.
	MaxRecipients = 10000
)

// Event is one thing that notifies one member.
type Event struct {
	To   grn.GRN
	Kind Kind
	// Org is the slug of the organization it happened in.
	Org string
	// Line is what the mail says of it: one line, never the content of
	// a message.
	Line string
}

// Service holds events for a window and mails each member once. It
// reads the member's choices when it sends, not when the event
// happened, so turning email off stops mail already held.
type Service struct {
	users  user.Store
	sender Sender
	log    *slog.Logger
	now    func() time.Time

	mu   sync.Mutex
	held map[grn.GRN][]Event
	sent map[grn.GRN][]time.Time
}

// New returns a service that mails through sender.
func New(users user.Store, sender Sender, log *slog.Logger) *Service {
	return &Service{
		users: users, sender: sender, log: log, now: time.Now,
		held: map[grn.GRN][]Event{}, sent: map[grn.GRN][]time.Time{},
	}
}

// Notify holds e for the next send. It never blocks and never fails the
// caller: a notification is not worth an error to the one who caused it.
func (s *Service) Notify(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, held := s.held[e.To]; !held && len(s.held) >= MaxRecipients {
		return
	}
	if len(s.held[e.To]) >= MaxHeld {
		return
	}
	s.held[e.To] = append(s.held[e.To], e)
}

// Run sends what is held each Window until ctx ends, then once more.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(Window)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.Flush(context.WithoutCancel(ctx))
			return
		case <-t.C:
			s.Flush(ctx)
		}
	}
}

// Flush mails every member what is held for them.
func (s *Service) Flush(ctx context.Context) {
	s.mu.Lock()
	held := s.held
	s.held = map[grn.GRN][]Event{}
	s.mu.Unlock()

	to := make([]grn.GRN, 0, len(held))
	for g := range held {
		to = append(to, g)
	}
	sort.Slice(to, func(i, j int) bool { return to[i].String() < to[j].String() })
	for _, g := range to {
		s.mail(ctx, g, held[g])
	}
}

func (s *Service) mail(ctx context.Context, g grn.GRN, events []Event) {
	u, err := s.users.Get(ctx, g)
	if err != nil {
		s.log.Warn("notification mail skipped: member not read", slog.String("error", err.Error()))
		return
	}
	n := u.Preferences.Notifications
	if !n.Email || n.Address == "" {
		return
	}
	var lines []string
	for _, e := range events {
		if e.Kind == Chat && n.Chats || e.Kind == HandOff && n.HandOffs {
			lines = append(lines, e.Line)
		}
	}
	if len(lines) == 0 {
		return
	}
	now := s.now()
	if !s.allow(g, now) {
		s.log.Warn("notification mail dropped: the hour's bound is reached", slog.Int("events", len(lines)))
		return
	}
	subject := lines[0]
	if len(lines) > 1 {
		subject = fmt.Sprintf("garam: %d new notifications", len(lines))
	}
	body := strings.Join(lines, "\n") + "\n\nOpen garam to read them. You get this mail because you turned on email in the app settings; turn it off there.\n"
	if err := s.sender.Send(ctx, Mail{To: n.Address, Subject: subject, Body: body}); err != nil {
		s.log.Warn("notification mail not sent", slog.String("error", err.Error()))
	}
}

// allow counts a mail to g against the hour's bound.
func (s *Service) allow(g grn.GRN, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	recent := s.sent[g][:0:0]
	for _, at := range s.sent[g] {
		if now.Sub(at) < time.Hour {
			recent = append(recent, at)
		}
	}
	if len(recent) >= MaxMailsPerHour {
		s.sent[g] = recent
		return false
	}
	s.sent[g] = append(recent, now)
	return true
}
