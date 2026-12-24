package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// llmUsageEvery is how often the hub reads the egress gateway's new
// records.
const llmUsageEvery = time.Minute

// maxRecordPages bounds the pages one step reads, so a long backlog is
// read over several steps rather than holding the start.
const maxRecordPages = 64

// RecordReader reads the egress gateway's records after a place and
// forgets those the hub kept: the gateway the app runs on this PC.
type RecordReader interface {
	Usage(ctx context.Context, epoch string, after int64) (egress.UsagePage, error)
	Forget(ctx context.Context, epoch string, through int64) error
}

// LLMUsage keeps the model usage the egress gateway records in the
// secrets' ledger (bot ADR 0096 decision 5): it reads the gateway's
// records once the app starts, then the new ones every llmUsageEvery,
// and has the gateway forget each page it kept. No count it keeps
// enters a plan limit.
type LLMUsage struct {
	records RecordReader
	ledger  *secret.Ledger
	log     *slog.Logger
	// mu keeps one read at a time.
	mu sync.Mutex
	// epoch and after are where the next read starts: the gateway's
	// epoch and the sequence of the last record kept, empty and 0
	// before the first.
	epoch string
	after int64
}

// NewLLMUsage returns the reading of records into ledger.
func NewLLMUsage(records RecordReader, ledger *secret.Ledger, log *slog.Logger) *LLMUsage {
	return &LLMUsage{records: records, ledger: ledger, log: log}
}

// Run reads now and every llmUsageEvery until ctx ends.
func (u *LLMUsage) Run(ctx context.Context) {
	for {
		if err := u.Step(ctx); err != nil && ctx.Err() == nil {
			u.log.Warn("read the egress gateway's model usage", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(llmUsageEvery):
		}
	}
}

// Step reads the records after the place kept into the ledger, page
// after page while the gateway answers records, and has the gateway
// forget each page once it is counted. A gateway started again has
// another epoch and answers every record it holds, none of which were
// counted, so no record is counted twice; a forget that fails is asked
// again with the next page.
func (u *LLMUsage) Step(ctx context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	for range maxRecordPages {
		page, err := u.records.Usage(ctx, u.epoch, u.after)
		if err != nil {
			return err
		}
		u.ledger.Add(page.Events...)
		moved := page.Epoch != u.epoch || page.Through != u.after
		u.epoch, u.after = page.Epoch, page.Through
		if !page.More || !moved {
			return nil
		}
		if err := u.records.Forget(ctx, u.epoch, u.after); err != nil {
			return err
		}
	}
	return nil
}
