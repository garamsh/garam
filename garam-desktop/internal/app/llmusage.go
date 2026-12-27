package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// llmUsageEvery is how often the hub reads the egress gateways' new
// records. A gateway gives those of a minute once it is over, so this
// is what the app adds to that before a limit of a day holds
// (ADR-0444).
const llmUsageEvery = 10 * time.Second

// maxRecordPages bounds the pages one step reads of a gateway, so a
// long backlog is read over several steps rather than holding the start.
const maxRecordPages = 64

// RecordReader reads the records of the egress gateways the app runs on
// this PC, each named by its source, after a place, and forgets those
// the hub kept.
type RecordReader interface {
	Sources() []string
	Usage(ctx context.Context, source, epoch string, after int64) (egress.UsagePage, error)
	Forget(ctx context.Context, source, epoch string, through int64) error
}

// recordPlace is where the next read of a gateway starts: its epoch and the
// sequence of the last record counted, empty and 0 before the first.
type recordPlace struct {
	epoch string
	after int64
}

// LLMUsage counts the model usage the egress gateways record in the
// secrets' ledger (bot ADR 0096 decision 5): it reads their records
// once the app starts, then the new ones every llmUsageEvery, has them
// forget each page it counted, and has the owner's limits of a day held
// against the count (ADR-0444). No count it keeps enters a plan limit.
type LLMUsage struct {
	records RecordReader
	ledger  *secret.Ledger
	// hold holds the limits against what the ledger counted.
	hold func(ctx context.Context) error
	// refused is told the names whose address a gateway refused.
	refused func(ctx context.Context, hosts []string)
	log     *slog.Logger
	// mu keeps one read at a time.
	mu sync.Mutex
	// places are where the next read of each source starts.
	places map[string]recordPlace
	// hosts are those refused is yet to be told.
	hosts []string
}

// NewLLMUsage returns the reading of records into ledger, with the
// limits held by hold after each. Run tells refused the names whose
// address a gateway refused.
func NewLLMUsage(records RecordReader, ledger *secret.Ledger, hold func(ctx context.Context) error,
	refused func(ctx context.Context, hosts []string), log *slog.Logger,
) *LLMUsage {
	return &LLMUsage{records: records, ledger: ledger, hold: hold, refused: refused, log: log, places: map[string]recordPlace{}}
}

// Run steps now and every llmUsageEvery until ctx ends. An error that
// stays is logged once.
func (u *LLMUsage) Run(ctx context.Context) {
	said := ""
	for {
		now := ""
		if err := u.Step(ctx); err != nil && ctx.Err() == nil {
			if now = err.Error(); now != said {
				u.log.Warn("hold the model keys' limits against the egress gateway's records", "error", err)
			}
		}
		said = now
		u.mu.Lock()
		hosts := u.hosts
		u.hosts = nil
		u.mu.Unlock()
		if len(hosts) > 0 {
			u.refused(ctx, hosts)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(llmUsageEvery):
		}
	}
}

// Step reads the new records of every gateway into the ledger and has
// the limits held against it. What was counted before holds a limit
// where the records cannot be read, which the ledger is told.
func (u *LLMUsage) Step(ctx context.Context) error {
	err := u.read(ctx)
	u.ledger.Read(err)
	return errors.Join(err, u.hold(ctx))
}

func (u *LLMUsage) read(ctx context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	places := map[string]recordPlace{}
	var failed []error
	for _, source := range u.records.Sources() {
		place, err := u.readSource(ctx, source, u.places[source])
		places[source] = place
		failed = append(failed, err)
	}
	u.places = places
	return errors.Join(failed...)
}

// readSource reads the records of source after at, page after page while
// it answers records, and has it forget each page once it is counted. It
// answers the place it read up to. A gateway started again has another
// epoch and answers every record it holds, less those that an app before
// this one counted and had it forget to no avail, so no record is
// counted twice.
func (u *LLMUsage) readSource(ctx context.Context, source string, at recordPlace) (recordPlace, error) {
	for range maxRecordPages {
		page, err := u.records.Usage(ctx, source, at.epoch, at.after)
		if err != nil {
			return at, err
		}
		if page.Epoch != at.epoch {
			counted, err := u.ledger.Counted(ctx, page.Epoch)
			if err != nil {
				return at, err
			}
			if counted > 0 {
				at = recordPlace{page.Epoch, counted}
				continue
			}
		}
		next := recordPlace{page.Epoch, page.Through}
		if !page.More || next == at {
			return next, nil
		}
		if err := u.ledger.Count(ctx, page.Epoch, page.Through, page.Events); err != nil {
			return at, err
		}
		at = next
		for _, host := range page.Refused {
			if !slices.Contains(u.hosts, host) {
				u.hosts = append(u.hosts, host)
			}
		}
		err = u.records.Forget(ctx, source, at.epoch, at.after)
		if err == nil {
			err = u.ledger.Forgotten(ctx, at.epoch)
		}
		if err != nil {
			// They are counted, and are asked to be forgotten again with the
			// next page.
			u.log.Warn("have the egress gateway forget the records that are counted", "error", err)
		}
	}
	return at, nil
}
