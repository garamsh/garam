package notify

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/platform/internal/user"
)

type fakeUsers struct {
	user.Store
	prefs map[grn.GRN]user.Preferences
	reads int
}

func (f *fakeUsers) Get(_ context.Context, g grn.GRN) (*user.User, error) {
	f.reads++
	p, ok := f.prefs[g]
	if !ok {
		return nil, errors.New("no user")
	}
	return &user.User{GRN: g, Preferences: p}, nil
}

type fakeSender struct {
	sent []Mail
	err  error
}

func (s *fakeSender) Send(_ context.Context, m Mail) error {
	if s.err != nil {
		return s.err
	}
	s.sent = append(s.sent, m)
	return nil
}

var ada = grn.New(grn.RootOwner, user.ServiceType, "ada")

func wants(mutate func(*user.Notifications)) user.Preferences {
	p := user.DefaultPreferences()
	p.Notifications.Email = true
	p.Notifications.Address = "ada@example.com"
	if mutate != nil {
		mutate(&p.Notifications)
	}
	return p
}

func setup(p user.Preferences) (*Service, *fakeUsers, *fakeSender) {
	users := &fakeUsers{prefs: map[grn.GRN]user.Preferences{ada: p}}
	sender := &fakeSender{}
	return New(users, sender, slog.New(slog.NewTextHandler(io.Discard, nil))), users, sender
}

func event(kind Kind, line string) Event { return Event{To: ada, Kind: kind, Org: "acme", Line: line} }

func TestService_MailsWhatHappenedOnceAndNamesNoContent(t *testing.T) {
	s, _, sender := setup(wants(nil))
	s.Notify(event(Chat, "A bot wrote to you in acme."))
	s.Notify(event(HandOff, "An item was handed to you in acme: Review"))
	s.Flush(context.Background())

	require.Len(t, sender.sent, 1, "events in one window are one mail")
	assert.Equal(t, "ada@example.com", sender.sent[0].To)
	assert.Equal(t, "garam: 2 new notifications", sender.sent[0].Subject)
	assert.Contains(t, sender.sent[0].Body, "A bot wrote to you in acme.")
	assert.Contains(t, sender.sent[0].Body, "Review")

	s.Flush(context.Background())
	assert.Len(t, sender.sent, 1, "what was sent is not sent again")
}

func TestService_AloneEventIsItsOwnSubject(t *testing.T) {
	s, _, sender := setup(wants(nil))
	s.Notify(event(Chat, "A bot wrote to you in acme."))
	s.Flush(context.Background())
	require.Len(t, sender.sent, 1)
	assert.Equal(t, "A bot wrote to you in acme.", sender.sent[0].Subject)
}

func TestService_MailsOnlyWhatTheMemberAskedFor(t *testing.T) {
	for name, tt := range map[string]struct {
		prefs user.Preferences
		kind  Kind
	}{
		"email off":           {wants(func(n *user.Notifications) { n.Email = false }), Chat},
		"no address":          {wants(func(n *user.Notifications) { n.Address = "" }), Chat},
		"the kind turned off": {wants(func(n *user.Notifications) { n.Chats = false }), Chat},
		"hand-offs off":       {wants(func(n *user.Notifications) { n.HandOffs = false }), HandOff},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, sender := setup(tt.prefs)
			s.Notify(event(tt.kind, "x"))
			s.Flush(context.Background())
			assert.Empty(t, sender.sent)
		})
	}

	s, _, sender := setup(wants(func(n *user.Notifications) { n.HandOffs = false }))
	s.Notify(event(HandOff, "dropped"))
	s.Notify(event(Chat, "kept"))
	s.Flush(context.Background())
	require.Len(t, sender.sent, 1)
	assert.Equal(t, "kept", sender.sent[0].Subject, "a kind that is off is left out of the mail of the one that is on")
}

func TestService_ReadsTheChoicesWhenItSendsSoTurningEmailOffStopsHeldMail(t *testing.T) {
	s, users, sender := setup(wants(nil))
	s.Notify(event(Chat, "x"))
	off := wants(func(n *user.Notifications) { n.Email = false })
	users.prefs[ada] = off
	s.Flush(context.Background())
	assert.Empty(t, sender.sent)
}

func TestService_BoundsWhatIsHeldAndHowOftenAMemberIsMailed(t *testing.T) {
	s, _, sender := setup(wants(nil))
	for range MaxHeld + 5 {
		s.Notify(event(Chat, "x"))
	}
	s.Flush(context.Background())
	require.Len(t, sender.sent, 1)
	assert.Equal(t, MaxHeld, strings.Count(sender.sent[0].Body, "x\n"), "more than the bound is not held")

	now := time.Now()
	s.now = func() time.Time { return now }
	for range MaxMailsPerHour + 3 {
		s.Notify(event(Chat, "y"))
		s.Flush(context.Background())
	}
	assert.Len(t, sender.sent, MaxMailsPerHour, "an hour's mail is bounded, the first one counted")

	now = now.Add(time.Hour + time.Second)
	s.Notify(event(Chat, "z"))
	s.Flush(context.Background())
	assert.Len(t, sender.sent, MaxMailsPerHour+1, "and the bound lifts when the hour has passed")
}

func TestService_AFailedSendOrAMissingMemberIsNotAnErrorToAnyone(t *testing.T) {
	s, _, sender := setup(wants(nil))
	sender.err = errors.New("server down")
	s.Notify(event(Chat, "x"))
	s.Notify(Event{To: grn.New(grn.RootOwner, user.ServiceType, "ghost"), Kind: Chat, Line: "y"})
	assert.NotPanics(t, func() { s.Flush(context.Background()) })
}

func TestService_RunSendsWhatIsHeldWhenItStops(t *testing.T) {
	s, _, sender := setup(wants(nil))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	s.Notify(event(Chat, "x"))
	cancel()
	<-done
	assert.Len(t, sender.sent, 1)
}
