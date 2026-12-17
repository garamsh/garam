package app_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// records is a gateway's records: each page answered once after its
// place, in order, and the forgets asked.
type records struct {
	pages   []egress.UsagePage
	reads   []string
	forgets []string
}

func (r *records) Usage(_ context.Context, epoch string, after int64) (egress.UsagePage, error) {
	r.reads = append(r.reads, epoch+"@"+itoa(after))
	if len(r.pages) == 0 {
		return egress.UsagePage{Epoch: epoch, Through: after, Events: []secret.UsageEvent{}}, nil
	}
	p := r.pages[0]
	r.pages = r.pages[1:]
	return p, nil
}

func (r *records) Forget(_ context.Context, epoch string, through int64) error {
	r.forgets = append(r.forgets, epoch+"@"+itoa(through))
	return nil
}

func itoa(n int64) string { return time.Duration(n).String() }

func TestLLMUsage_CountsEachPageOnceAndForgetsIt(t *testing.T) {
	noon := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	r := &records{pages: []egress.UsagePage{
		{Epoch: "e1", Through: 2, More: true, Events: []secret.UsageEvent{{Binding: "b", Model: "m", At: noon, Requests: 2}}},
		{Epoch: "e1", Through: 3, More: true, Events: []secret.UsageEvent{{Binding: "b", Model: "m", At: noon, Requests: 1}}},
	}}
	ledger := secret.NewLedger()
	u := app.NewLLMUsage(r, ledger, slog.New(slog.NewTextHandler(io.Discard, nil)))

	require.NoError(t, u.Step(t.Context()))
	assert.Equal(t, int64(3), ledger.Of("b")[0].Requests)
	assert.Equal(t, []string{"@0s", "e1@2ns", "e1@3ns"}, r.reads)
	assert.Equal(t, []string{"e1@2ns", "e1@3ns"}, r.forgets)

	// The gateway started again: its new epoch's records are counted too.
	r.pages = []egress.UsagePage{{Epoch: "e2", Through: 1, More: true, Events: []secret.UsageEvent{{Binding: "b", Model: "m", At: noon, Requests: 4}}}}
	require.NoError(t, u.Step(t.Context()))
	assert.Equal(t, int64(7), ledger.Of("b")[0].Requests)
	assert.Equal(t, "e2@1ns", r.forgets[len(r.forgets)-1])
}
