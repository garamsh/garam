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
				permission.WithIsolation(func(context.Context, string) bool { return tc.isolated }))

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

func TestCheck_Letter_IsKeptToTheSendersHourlyLimit(t *testing.T) {
	path := t.TempDir() + "/hub.db"
	h := seeded(t, path)
	require.NoError(t, h.permission.SetSettings(t.Context(),
		permission.Settings{MailsPerHour: 2, WakeDepth: 8, Wakes: 32}))
	h.history.mailed("ann", 2, now.Add(-time.Minute))
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	checker := permission.NewService(sqlite.New(db), h.participants, h.history, func() time.Time { return now },
		permission.WithIsolation(func(context.Context, string) bool { return true }))

	answer, err := checker.Check(t.Context(), "ann", permission.ActionMailSend, "bob",
		permission.About{Letter: true})

	require.NoError(t, err)
	assert.Equal(t, permission.AnswerDeny, answer)
}
