package permission_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

var now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

type bots struct{}

func (bots) Declare(context.Context, participant.Declaration) error { return nil }

func (bots) Holds(context.Context, participant.Declaration) (bool, error) { return false, nil }
func (bots) Remove(context.Context, string) error                         { return nil }

func (bots) SetHarness(context.Context, string, string, []string) error       { return nil }
func (bots) SetModel(context.Context, string, string) error                   { return nil }
func (bots) Kinds(context.Context) ([]participant.KindStatus, error)          { return nil, nil }
func (bots) SetKind(context.Context, string, participant.WorkspaceKind) error { return nil }

type received struct {
	sender  string
	replied bool
}

// history holds what each recipient received, by message, and when each
// sender mailed.
type history struct {
	received map[[2]string]received
	mails    map[string][]time.Time
	// letters is when each bot sent bots.
	letters map[string][]time.Time
	// refused holds the directions, sender and recipient, the owner
	// refused a mail in.
	refused map[[2]string]bool
}

func (h *history) RefusedMail(_ context.Context, sender, recipient string) (bool, error) {
	return h.refused[[2]string{sender, recipient}], nil
}

func (h *history) Received(_ context.Context, recipient, id string) (string, bool, error) {
	r := h.received[[2]string{recipient, id}]
	return r.sender, r.replied, nil
}

func (h *history) MailsSince(_ context.Context, sender string, since time.Time) (int, error) {
	n := 0
	for _, at := range h.mails[sender] {
		if at.After(since) {
			n++
		}
	}
	return n, nil
}

func (h *history) LettersSince(_ context.Context, sender string, since time.Time) (int, error) {
	n := 0
	for _, at := range h.letters[sender] {
		if at.After(since) {
			n++
		}
	}
	return n, nil
}

func (h *history) mailed(sender string, n int, at time.Time) {
	for range n {
		h.mails[sender] = append(h.mails[sender], at)
	}
}

type hub struct {
	participants participant.Service
	permission   permission.Service
	history      *history
}

// open opens the hub kept at path, with nothing added to it.
func open(t *testing.T, path string) hub {
	t.Helper()
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repository := participantsqlite.New(db)
	h := hub{
		participants: participant.NewService(repository, bots{}),
		history:      &history{received: map[[2]string]received{}, mails: map[string][]time.Time{}},
	}
	h.permission = permission.NewService(sqlite.New(db), h.participants, h.history, func() time.Time { return now })
	return h
}

// seeded is a hub with the owner, the people pat and sam, the bots ann,
// bob and cal, the group crew that ann leads and bob is in, and the group
// desk that cal leads and pat is in.
func seeded(t *testing.T, path string) hub {
	t.Helper()
	h := open(t, path)
	require.NoError(t, h.participants.EnsureOwner(t.Context(), "Ada"))
	for _, name := range []string{"ann", "bob", "cal"} {
		_, err := h.participants.CreateBot(t.Context(), participant.NewBot{Name: name})
		require.NoError(t, err)
	}
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	for _, name := range []string{"pat", "sam"} {
		require.NoError(t, participantsqlite.New(db).Add(t.Context(),
			participant.Participant{ID: name, Kind: participant.KindPerson, Name: name}))
	}
	_, err = h.participants.CreateGroup(t.Context(),
		participant.NewGroup{Name: "crew", Lead: "ann", Members: []string{"bob"}})
	require.NoError(t, err)
	_, err = h.participants.CreateGroup(t.Context(),
		participant.NewGroup{Name: "desk", Lead: "cal", Members: []string{"pat"}})
	require.NoError(t, err)
	return h
}

func check(
	t *testing.T, h hub, principal string, action permission.Action, resource string, about permission.About,
) permission.Answer {
	t.Helper()
	answer, err := h.permission.Check(t.Context(), principal, action, resource, about)
	require.NoError(t, err)
	return answer
}

func grant(t *testing.T, h hub, principal string, action permission.Action, resource string) {
	t.Helper()
	require.NoError(t, h.permission.Grant(t.Context(),
		permission.Grant{Principal: principal, Action: action, Resource: resource}))
}

// Each case is one rule of decision 12, or the order of two.
func TestCheck_Send(t *testing.T) {
	const (
		chat = permission.ActionChatSend
		mail = permission.ActionMailSend
		wake = permission.ActionWake
	)
	var (
		deep    = permission.About{Chain: permission.Chain{Depth: 8}}
		deepest = permission.About{Chain: permission.Chain{Depth: 7, Wakes: 31}}
		long    = permission.About{Chain: permission.Chain{Wakes: 32}}
		reply   = permission.About{RepliedTo: "m1"}
	)
	receivedFrom := func(sender string, replied bool) func(*testing.T, hub) {
		return func(_ *testing.T, h hub) {
			h.history.received[[2]string{"bob", "m1"}] = received{sender: sender, replied: replied}
		}
	}
	mailed := func(n int, ago time.Duration) func(*testing.T, hub) {
		return func(_ *testing.T, h hub) { h.history.mailed("bob", n, now.Add(-ago)) }
	}
	tests := []struct {
		name      string
		arrange   func(*testing.T, hub)
		principal string
		action    permission.Action
		resource  string
		about     permission.About
		want      permission.Answer
	}{
		{"1 the owner", nil, "owner", chat, "bob", long, permission.AnswerAllow},
		{"2 mails at the limit", mailed(30, time.Minute), "bob", mail, "owner", permission.About{}, permission.AnswerDeny},
		{"2 mails under the limit", mailed(29, time.Minute), "bob", mail, "owner", permission.About{}, permission.AnswerAllow},
		{"2 mails an hour old", mailed(30, time.Hour), "bob", mail, "owner", permission.About{}, permission.AnswerAllow},
		{"2 mails do not limit chat", mailed(30, time.Minute), "bob", chat, "owner", permission.About{}, permission.AnswerAllow},
		{"2 chain too deep", nil, "pat", chat, "bob", deep, permission.AnswerDeny},
		{"2 chain too long", nil, "pat", wake, "bob", long, permission.AnswerDeny},
		{"2 chain at its limits", nil, "pat", chat, "bob", deepest, permission.AnswerNeedsGrant},
		{"2 chain does not limit mail", nil, "ann", mail, "bob", long, permission.AnswerNeedsGrant},
		{"2 chain does not limit a person", nil, "bob", chat, "pat", long, permission.AnswerNeedsGrant},
		{"3 to the owner", nil, "bob", chat, "owner", permission.About{}, permission.AnswerAllow},
		{"4 a bot's chat to a bot", nil, "bob", chat, "cal", permission.About{}, permission.AnswerDeny},
		{"4 a bot's wake of a bot", nil, "bob", wake, "cal", permission.About{}, permission.AnswerDeny},
		{"4 a bot's mail to a bot", nil, "bob", mail, "cal", permission.About{}, permission.AnswerNeedsGrant},
		{"4 a granted mail to a bot", func(t *testing.T, h hub) { grant(t, h, "bob", mail, "cal") },
			"bob", mail, "cal", permission.About{}, permission.AnswerAllow},
		{"4 before 8", func(t *testing.T, h hub) { grant(t, h, "bob", chat, "cal") },
			"bob", chat, "cal", permission.About{}, permission.AnswerDeny},
		{"4 before 5", receivedFrom("cal", false), "bob", chat, "cal", reply, permission.AnswerDeny},
		{"4 before 7", nil, "ann", chat, "bob", permission.About{}, permission.AnswerDeny},
		{"4 a group's lead is a bot", nil, "bob", chat, "crew", permission.About{}, permission.AnswerDeny},
		{"4 a lead's mail to its member", nil, "ann", mail, "bob", permission.About{}, permission.AnswerNeedsGrant},
		{"4 a person is not denied", nil, "pat", chat, "bob", permission.About{}, permission.AnswerNeedsGrant},
		{"5 a reply", receivedFrom("pat", false), "bob", chat, "pat", reply, permission.AnswerAllow},
		{"5 a second reply", receivedFrom("pat", true), "bob", chat, "pat", reply, permission.AnswerNeedsGrant},
		{"5 a reply to another", receivedFrom("sam", false), "bob", chat, "pat", reply, permission.AnswerNeedsGrant},
		{"5 a message not received", nil, "bob", mail, "pat", reply, permission.AnswerNeedsGrant},
		{"7 a lead to a person in its group", nil, "cal", chat, "pat", permission.About{}, permission.AnswerAllow},
		{"7 a person to its lead", nil, "pat", mail, "cal", permission.About{}, permission.AnswerAllow},
		{"8 a grant", func(t *testing.T, h hub) { grant(t, h, "bob", chat, "pat") },
			"bob", chat, "pat", permission.About{}, permission.AnswerAllow},
		{"8 a grant of another action", func(t *testing.T, h hub) { grant(t, h, "bob", mail, "pat") },
			"bob", chat, "pat", permission.About{}, permission.AnswerNeedsGrant},
		{"8 a grant to another principal", func(t *testing.T, h hub) { grant(t, h, "ann", chat, "pat") },
			"bob", chat, "pat", permission.About{}, permission.AnswerNeedsGrant},
		{"9 otherwise", nil, "bob", chat, "pat", permission.About{}, permission.AnswerNeedsGrant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := seeded(t, filepath.Join(t.TempDir(), "hub.db"))
			if tt.arrange != nil {
				tt.arrange(t, h)
			}
			assert.Equal(t, tt.want, check(t, h, tt.principal, tt.action, tt.resource, tt.about))
		})
	}
}

func TestCheck_ToolCallAsksForTheConnectorsGrant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	h := seeded(t, path)

	assert.Equal(t, permission.AnswerNeedsGrant, check(t, h, "bob", permission.ActionToolCall, "mail-server", permission.About{}))
	assert.Equal(t, permission.AnswerNeedsGrant, check(t, h, "owner", permission.ActionToolCall, "mail-server", permission.About{}))
	grant(t, h, "bob", permission.ActionToolCall, "mail-server")
	grant(t, h, "bob", permission.ActionToolCall, "mail-server")

	restarted := open(t, path)
	assert.Equal(t, permission.AnswerAllow, check(t, restarted, "bob", permission.ActionToolCall, "mail-server", permission.About{}))
	assert.Equal(t, permission.AnswerNeedsGrant, check(t, restarted, "bob", permission.ActionToolCall, "other", permission.About{}))
	assert.Equal(t, permission.AnswerNeedsGrant, check(t, restarted, "ann", permission.ActionToolCall, "mail-server", permission.About{}))
}

func TestCheck_SecretUseAsksForTheSecretsGrant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	h := seeded(t, path)

	assert.Equal(t, permission.AnswerNeedsGrant, check(t, h, "bob", permission.ActionSecretUse, "api-key", permission.About{}))
	grant(t, h, "bob", permission.ActionSecretUse, "api-key")

	restarted := open(t, path)
	assert.Equal(t, permission.AnswerAllow, check(t, restarted, "bob", permission.ActionSecretUse, "api-key", permission.About{}))
	assert.Equal(t, permission.AnswerNeedsGrant, check(t, restarted, "bob", permission.ActionToolCall, "api-key", permission.About{}))
	assert.Equal(t, permission.AnswerNeedsGrant, check(t, restarted, "ann", permission.ActionSecretUse, "api-key", permission.About{}))
}

// broken is a store that answers nothing.
type broken struct{ permission.Repository }

var errBroken = errors.New("the store is broken")

func (broken) Settings(context.Context) (permission.Settings, error) {
	return permission.Settings{}, errBroken
}

func TestCheck_AllowsNothingWhenTheStoreFails(t *testing.T) {
	h := seeded(t, filepath.Join(t.TempDir(), "hub.db"))
	checker := permission.NewService(broken{}, h.participants, h.history, time.Now)

	answer, err := checker.Check(t.Context(), "ann", permission.ActionChatSend, "bob", permission.About{})

	require.ErrorIs(t, err, errBroken)
	assert.NotEqual(t, permission.AnswerAllow, answer)
}

func TestCheck_RefusesWhatItDoesNotKnow(t *testing.T) {
	h := seeded(t, filepath.Join(t.TempDir(), "hub.db"))

	_, err := h.permission.Check(t.Context(), "bob", "page.read", "cal", permission.About{})
	require.ErrorIs(t, err, permission.ErrAction)
	_, err = h.permission.Check(t.Context(), "bob", permission.ActionChatSend, "nobody", permission.About{})
	require.ErrorIs(t, err, participant.ErrUnknown)
}
