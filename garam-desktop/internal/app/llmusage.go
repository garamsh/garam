package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// llmUsageEvery is how often the hub reads the LLM gateway's new
// events.
const llmUsageEvery = time.Minute

// maxEventPages bounds the pages one step reads, so a long log is read
// over several steps rather than holding the start.
const maxEventPages = 64

// EventReader reads the LLM gateway's events after a cursor: mvmd's
// Machine API on this PC.
type EventReader interface {
	Read(ctx context.Context, since string) (mvmd.EventPage, error)
}

// LLMUsage keeps the model usage mvmd's LLM gateway reports in the
// secrets' ledger (ADR-0304): it reads the Machine API's event log from
// its start once the app starts, then each new event every
// llmUsageEvery. No count it keeps enters a plan limit.
type LLMUsage struct {
	events EventReader
	ledger *secret.Ledger
	log    *slog.Logger
	// cursor is where the next read starts, empty before the first.
	cursor string
}

// NewLLMUsage returns the reading of events into ledger.
func NewLLMUsage(events EventReader, ledger *secret.Ledger, log *slog.Logger) *LLMUsage {
	return &LLMUsage{events: events, ledger: ledger, log: log}
}

// Run reads now and every llmUsageEvery until ctx ends.
func (u *LLMUsage) Run(ctx context.Context) {
	for {
		if err := u.Step(ctx); err != nil && ctx.Err() == nil {
			u.log.Warn("read mvmd's LLM usage events", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(llmUsageEvery):
		}
	}
}

// Step reads the events after the cursor into the ledger, page after
// page while the log answers events. Where the log no longer keeps the
// cursor it forgets every count and reads the log again from its start,
// so no event is counted twice.
func (u *LLMUsage) Step(ctx context.Context) error {
	for range maxEventPages {
		page, err := u.events.Read(ctx, u.cursor)
		if errors.Is(err, mvmd.ErrCursorExpired) {
			u.ledger.Reset()
			u.cursor = ""
			continue
		}
		if err != nil {
			return err
		}
		u.ledger.Add(page.Events...)
		moved := page.Cursor != u.cursor
		u.cursor = page.Cursor
		if !page.More || !moved {
			return nil
		}
	}
	return nil
}
