package app_test

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	secretsqlite "github.com/garamsh/garam/garam-desktop/internal/secret/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// recording is one gateway with its numbered records, each of 10 tokens
// of the binding b.
type recording struct {
	epoch  string
	first  int64
	last   int64
	unread bool
	stuck  bool
	// refused is the name each page has refused an address of.
	refused string
}

// gateways are the gateways of a PC, by source.
type gateways struct {
	order []string
	of    map[string]*recording
}

func (g *gateways) Sources() []string { return g.order }

func (g *gateways) Usage(_ context.Context, source, epoch string, after int64) (egress.UsagePage, error) {
	r := g.of[source]
	if r.unread {
		return egress.UsagePage{}, errors.New("no answer")
	}
	if epoch != r.epoch {
		after = 0
	}
	page := egress.UsagePage{Epoch: r.epoch, Through: after}
	// A page holds two.
	for seq := max(after+1, r.first); seq <= r.last && len(page.Events) < 2; seq++ {
		page.Events = append(page.Events, secret.UsageEvent{Binding: "b", Model: "m", At: usageDay, Requests: 1, InputTokens: 4, OutputTokens: 6})
		page.Through, page.More = seq, true
		if r.refused != "" {
			page.Refused = []string{r.refused}
		}
	}
	return page, nil
}

func (g *gateways) Forget(_ context.Context, source, epoch string, through int64) error {
	r := g.of[source]
	if r.stuck {
		return errors.New("no answer")
	}
	if r.epoch == epoch {
		r.first = through + 1
	}
	return nil
}

var usageDay = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

// usageOf is an app that starts over g and repository, and what its
// ledger counts.
func usageOf(g *gateways, repository *secretsqlite.Repository, hold func(context.Context) error) (*app.LLMUsage, *secret.Ledger) {
	ledger := secret.NewLedger(repository)
	return app.NewLLMUsage(g, ledger, hold, func(context.Context, []string) {}, slog.New(slog.DiscardHandler)), ledger
}

func TestLLMUsage_CountsEachRecordOfEveryGatewayOnce(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repository := secretsqlite.New(db)
	tokens := func() int64 {
		used, err := repository.UsedOn(t.Context(), "2026-12-17")
		require.NoError(t, err)
		return used["b"]
	}
	g := &gateways{order: []string{"now", "before"}, of: map[string]*recording{"now": {epoch: "e1", last: 3}, "before": {epoch: "e0", last: 1}}}
	var held []int64
	hold := func(context.Context) error { held = append(held, tokens()); return nil }
	usage, ledger := usageOf(g, repository, hold)

	require.NoError(t, usage.Step(t.Context()))
	assert.Equal(t, int64(40), tokens())
	assert.Equal(t, int64(4), ledger.Of("b")[0].Requests)
	assert.Equal(t, []int64{40}, held, "the limits are held against what was read")
	assert.Equal(t, int64(4), g.of["now"].first, "it forgets what is counted")

	g.of["now"].last, g.of["now"].stuck = 5, true
	require.NoError(t, usage.Step(t.Context()))
	require.NoError(t, usage.Step(t.Context()))
	assert.Equal(t, int64(60), tokens())
	require.Equal(t, int64(4), g.of["now"].first, "it still holds what is counted")

	g.of["now"].last = 6
	usage, _ = usageOf(g, repository, hold)
	require.NoError(t, usage.Step(t.Context()))
	assert.Equal(t, int64(70), tokens(), "an app that starts again counts the new one alone")

	g.of["now"] = &recording{epoch: "e2", last: 1}
	require.NoError(t, usage.Step(t.Context()))
	assert.Equal(t, int64(80), tokens(), "a gateway that starts again numbers its records anew")
}

func TestLLMUsage_HoldsTheLimitsWhereAGatewayCannotBeRead(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	g := &gateways{order: []string{"now", "before"}, of: map[string]*recording{"now": {epoch: "e1", last: 1, unread: true}, "before": {epoch: "e0", last: 1}}}
	held := 0
	usage, ledger := usageOf(g, secretsqlite.New(db), func(context.Context) error { held++; return nil })

	require.Error(t, usage.Step(t.Context()))
	assert.True(t, ledger.Unread())
	assert.Equal(t, 1, held)
	assert.Equal(t, int64(1), ledger.Of("b")[0].Requests, "the other gateway is read")

	g.of["now"].unread = false
	require.NoError(t, usage.Step(t.Context()))
	assert.False(t, ledger.Unread())
	assert.Equal(t, int64(2), ledger.Of("b")[0].Requests)
}

func TestLLMUsage_TellsWhichNamesWereRefusedAnAddress(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	g := &gateways{order: []string{"now", "before"}, of: map[string]*recording{
		"now": {epoch: "e1", last: 5, refused: "nas.example"}, "before": {epoch: "e0", last: 1, refused: "model.example"},
	}}
	ctx, end := context.WithCancel(t.Context())
	defer end()
	var told []string
	usage := app.NewLLMUsage(g, secret.NewLedger(secretsqlite.New(db)), func(context.Context) error { return nil },
		func(_ context.Context, hosts []string) { told = append(told, hosts...); end() }, slog.New(slog.DiscardHandler))
	// An errand's step reads the records before the reading of the app
	// does.
	require.NoError(t, usage.Step(ctx))
	usage.Run(ctx)
	assert.Equal(t, []string{"nas.example", "model.example"}, told, "each once")
}
