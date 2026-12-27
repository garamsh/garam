package permission_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// registeredAt is the standing of each bot, and the participant standing
// for the members of an active one's organization.
type registeredAt map[string]struct {
	standing      permission.Standing
	correspondent string
}

func (r registeredAt) Standing(_ context.Context, bot string) (permission.Standing, string, error) {
	return r[bot].standing, r[bot].correspondent, nil
}

// TestCheck_Letter holds ADR-0453: a letter between the owner's own bots
// on this PC goes with no allow, and each thing that keeps it waiting is
// one case.
func TestCheck_Letter(t *testing.T) {
	const mail = permission.ActionMailSend
	letter := permission.About{Letter: true}
	cases := []struct {
		name     string
		isolated bool
		at       registeredAt
		refused  [2]string
		about    permission.About
		want     permission.Answer
	}{
		{name: "between the owner's bots", isolated: true, about: letter, want: permission.AnswerAllow},
		{name: "a task or a comment", isolated: true, want: permission.AnswerNeedsGrant},
		{
			name: "of work that began outside", isolated: true,
			about: permission.About{Letter: true, Chain: permission.Chain{BegunOutside: true}},
			want:  permission.AnswerNeedsGrant,
		},
		{name: "to a bot that is not isolated", about: letter, want: permission.AnswerNeedsGrant},
		{
			name: "in a direction the owner refused", isolated: true, about: letter,
			refused: [2]string{"ann", "bob"}, want: permission.AnswerNeedsGrant,
		},
		{
			name: "against a direction the owner refused", isolated: true, about: letter,
			refused: [2]string{"bob", "ann"}, want: permission.AnswerAllow,
		},
		{
			// The rule for registered bots lets an active one write to the
			// participant for its organization, which may be a bot.
			name: "from an organization's bot to a bot of this PC", isolated: true, about: letter,
			at:   registeredAt{"ann": {permission.StandingActive, "bob"}},
			want: permission.AnswerNeedsGrant,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir() + "/hub.db"
			h := seeded(t, path)
			h.history.refused = map[[2]string]bool{tc.refused: true}
			db, err := store.Open(t.Context(), path)
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			checker := permission.NewService(sqlite.New(db), h.participants, h.history,
				func() time.Time { return now },
				permission.WithRegistrations(tc.at),
				permission.WithIsolation(func(context.Context, string) (bool, bool) { return tc.isolated, true }))

			answer, err := checker.Check(t.Context(), "ann", mail, "bob", tc.about)

			require.NoError(t, err)
			assert.Equal(t, tc.want, answer)
		})
	}
}

func TestCheck_Letter_WaitsWhereNothingSaysWhetherBotsAreIsolated(t *testing.T) {
	h := seeded(t, t.TempDir()+"/hub.db")

	answer := check(t, h, "ann", permission.ActionMailSend, "bob", permission.About{Letter: true})

	assert.Equal(t, permission.AnswerNeedsGrant, answer)
}

// TestCheck_Letter_BetweenBotsHasItsOwnHour holds that what a bot sends
// the owner's other bots is counted apart from its other mail, and past
// its hour waits and is not denied.
func TestCheck_Letter_BetweenBotsHasItsOwnHour(t *testing.T) {
	const mail = permission.ActionMailSend
	letter := permission.About{Letter: true}
	cases := []struct {
		name     string
		isolated bool
		sent     int
		ago      time.Duration
		to       string
		about    permission.About
		want     permission.Answer
	}{
		{"under the hour", true, permission.LettersPerHour - 1, time.Minute, "bob", letter, permission.AnswerAllow},
		{"past the hour", true, permission.LettersPerHour, time.Minute, "bob", letter, permission.AnswerWait},
		{"what went before the hour", true, permission.LettersPerHour, time.Hour, "bob", letter, permission.AnswerAllow},
		{"one to ask the owner about, past the hour", false, permission.LettersPerHour, time.Minute, "bob", letter,
			permission.AnswerWait},
		{"one to ask the owner about", false, 0, time.Minute, "bob", letter, permission.AnswerNeedsGrant},
		{"a task or a comment", true, permission.LettersPerHour, time.Minute, "bob", permission.About{},
			permission.AnswerNeedsGrant},
		{"to the owner", true, permission.LettersPerHour, time.Minute, "owner", letter, permission.AnswerAllow},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir() + "/hub.db"
			h := seeded(t, path)
			h.history.letters = map[string][]time.Time{}
			for range tc.sent {
				h.history.letters["ann"] = append(h.history.letters["ann"], now.Add(-tc.ago))
			}
			db, err := store.Open(t.Context(), path)
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			checker := permission.NewService(sqlite.New(db), h.participants, h.history,
				func() time.Time { return now },
				permission.WithIsolation(func(context.Context, string) (bool, bool) { return tc.isolated, true }))

			answer, err := checker.Check(t.Context(), "ann", mail, tc.to, tc.about)

			require.NoError(t, err)
			assert.Equal(t, tc.want, answer)
		})
	}
}

// TestCheck_Letter_GrantedWaitsPastTheHourToo holds that the hour is
// kept where the owner's grant lets the letter go, and that the owner's
// setting of mail an hour does not stop it.
func TestCheck_Letter_GrantedWaitsPastTheHourToo(t *testing.T) {
	h := seeded(t, t.TempDir()+"/hub.db")
	require.NoError(t, h.permission.SetSettings(t.Context(),
		permission.Settings{MailsPerHour: 0, WakeDepth: 8, Wakes: 32}))
	require.NoError(t, h.permission.Grant(t.Context(),
		permission.Grant{Principal: "ann", Action: permission.ActionMailSend, Resource: "bob"}))
	letter := permission.About{Letter: true}

	assert.Equal(t, permission.AnswerAllow, check(t, h, "ann", permission.ActionMailSend, "bob", letter))
	h.history.letters = map[string][]time.Time{}
	for range permission.LettersPerHour {
		h.history.letters["ann"] = append(h.history.letters["ann"], now)
	}
	assert.Equal(t, permission.AnswerWait, check(t, h, "ann", permission.ActionMailSend, "bob", letter))
}
