package sqlite_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func newAskRepository(t *testing.T) *sqlite.Repository {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES "+
		"('owner', 'person', 'owner', ''), ('mira', 'bot', 'mira', ''), ('noor', 'bot', 'noor', '')")
	require.NoError(t, err)
	return sqlite.New(db)
}

func anAsk(id, bot string) message.Ask {
	return message.Ask{
		ID: id, Bot: bot, Question: "ok?", Choices: []message.Choice{message.ChoiceRegister, message.ChoiceLeave},
		Offer: &message.Offer{Organization: "acme", Bot: "mira", Name: "Painter", SOUL: "Paint."},
		State: message.AskOpen, AskedAt: time.UnixMilli(1000),
	}
}

func TestRepository_ReopenAskOpensAnAnsweredAskUnlessTheBotAskedAgain(t *testing.T) {
	ctx := t.Context()
	repo := newAskRepository(t)
	require.NoError(t, repo.AddAsk(ctx, anAsk("a1", "mira")))
	answered := anAsk("a1", "mira")
	answered.Choice, answered.AnsweredAt = message.ChoiceLeave, time.UnixMilli(2000)
	closed, err := repo.AnswerAsk(ctx, answered)
	require.NoError(t, err)
	require.True(t, closed, "setup: the ask is answered")

	reopened, err := repo.ReopenAsk(ctx, "a1")
	require.NoError(t, err)
	assert.True(t, reopened)
	again, err := repo.OpenAsk(ctx, "a1")
	require.NoError(t, err)
	assert.Equal(t, message.AskOpen, again.State)
	assert.Empty(t, again.Choice)
	assert.True(t, again.AnsweredAt.IsZero())

	reopened, err = repo.ReopenAsk(ctx, "a1")
	require.NoError(t, err)
	assert.False(t, reopened, "an open ask is not opened again")

	closed, err = repo.AnswerAsk(ctx, answered)
	require.NoError(t, err)
	require.True(t, closed)
	require.NoError(t, repo.AddAsk(ctx, anAsk("a2", "mira")))
	reopened, err = repo.ReopenAsk(ctx, "a1")
	require.NoError(t, err)
	assert.False(t, reopened, "the bot has a newer open ask, so it keeps one")
}

func TestRepository_AddAskWithdrawsOnlyTheSameBotsOpenAsks(t *testing.T) {
	ctx := t.Context()
	repo := newAskRepository(t)
	require.NoError(t, repo.AddAsk(ctx, anAsk("a1", "mira")))
	require.NoError(t, repo.AddAsk(ctx, anAsk("b1", "noor")))
	require.NoError(t, repo.AddAsk(ctx, anAsk("a2", "mira")))

	open, err := repo.Asks(ctx)
	require.NoError(t, err)
	require.Len(t, open, 2)
	assert.Equal(t, []string{"b1", "a2"}, []string{open[0].ID, open[1].ID})
	_, err = repo.OpenAsk(ctx, "a1")
	assert.ErrorIs(t, err, message.ErrUnknown, "a withdrawn ask is not open")
}
