package secret

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// UsageEvent is one record of the egress gateway's LLM listener (bot
// ADR 0096 decision 5): what one workspace's binding of a model key used
// of one model in one minute. Binding is the name of the gateway's
// secret the workspace binds, which is the GatewayName of the copy kept
// for one bot, so it names the secret and the bot. It holds no value and
// no prompt.
type UsageEvent struct {
	// Workspace is the gateway's id of the workspace the record is of.
	Workspace string
	At        time.Time
	Binding   string
	Model     string
	// Requests, InputTokens, OutputTokens and Refused are what the
	// binding used of the model in the record's minute: the requests sent
	// that run a model, the tokens in and out, and the requests the gateway
	// refused. UnreadRequests are those of Requests whose tokens the
	// gateway could not read, so that the tokens are at least what is said.
	Requests       int64
	InputTokens    int64
	OutputTokens   int64
	Refused        int64
	UnreadRequests int64
}

// ModelUsage is what a bot used of one model through one model key, as
// the gateway's LLM listener recorded it since the app started. It is
// information only and no part of a plan limit (ADR-0247).
type ModelUsage struct {
	Model        string `json:"model"`
	Requests     int64  `json:"requests"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
	Refused      int64  `json:"refused"`
	// UnreadRequests are those of Requests whose tokens are not among the
	// tokens, since the gateway could not read them.
	UnreadRequests int64 `json:"unreadRequests"`
	// Since is the time of the oldest event counted.
	Since time.Time `json:"since"`
}

// DayTokens are the tokens, in and out, that a binding used of its
// model key on a day by UTC, written as dayOf writes it.
type DayTokens struct {
	Binding string
	Day     string
	Tokens  int64
}

// UsageStore keeps what the owner's limits of a day are held against
// while the app does not run (ADR-0444).
type UsageStore interface {
	// CountUsed adds used, and keeps with it that the records of the
	// gateway of epoch are counted up to through. It forgets all
	// but the last days with a count, and keeps more than one of them: a
	// clock that went ahead comes back to a day before.
	CountUsed(ctx context.Context, epoch string, through int64, used []DayTokens) error
	// Counted answers up to where the records of the gateway of epoch
	// are counted, 0 for none.
	Counted(ctx context.Context, epoch string) (int64, error)
	// Forgotten says that the gateway of epoch holds no record that is
	// counted any more.
	Forgotten(ctx context.Context, epoch string) error
	// UsedOn answers the tokens each binding used on day.
	UsedOn(ctx context.Context, day string) (map[string]int64, error)
}

// dayOf is the day by UTC that at is in, which a limit of a day begins
// anew with.
func dayOf(at time.Time) string { return at.UTC().Format(time.DateOnly) }

// dayEnd is when the day by UTC that at is in ends.
func dayEnd(at time.Time) time.Time {
	y, m, d := at.UTC().Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

// Ledger counts the model usage the gateway's LLM listener recorded for
// each binding. The app reads the gateway's records into it and has the
// gateway forget them. What the owner reads of each model is in memory,
// and the tokens of the day are in the store.
type Ledger struct {
	store UsageStore

	mu sync.Mutex
	// by is each binding's usage, by model.
	by map[string]map[string]*ModelUsage
	// unread says that the gateway's records were not read last time.
	unread bool
}

// NewLedger returns a Ledger over store that counted nothing yet since
// the app started.
func NewLedger(store UsageStore) *Ledger {
	return &Ledger{store: store, by: map[string]map[string]*ModelUsage{}}
}

// Count counts events, which end the records of the gateway of epoch up
// to through. An event that names no binding or no model is skipped.
// Where it fails it counted none of them.
func (l *Ledger) Count(ctx context.Context, epoch string, through int64, events []UsageEvent) error {
	events = slices.DeleteFunc(slices.Clone(events), func(e UsageEvent) bool { return e.Binding == "" || e.Model == "" })
	var used []DayTokens
	for _, e := range events {
		if tokens := max(e.InputTokens, 0) + max(e.OutputTokens, 0); tokens > 0 {
			used = append(used, DayTokens{Binding: e.Binding, Day: dayOf(e.At), Tokens: tokens})
		}
	}
	if err := l.store.CountUsed(ctx, epoch, through, used); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range events {
		l.add(e)
	}
	return nil
}

// add adds e to what the owner reads. l.mu is held.
func (l *Ledger) add(e UsageEvent) {
	models := l.by[e.Binding]
	if models == nil {
		models = map[string]*ModelUsage{}
		l.by[e.Binding] = models
	}
	u := models[e.Model]
	if u == nil {
		u = &ModelUsage{Model: e.Model, Since: e.At}
		models[e.Model] = u
	}
	if e.At.Before(u.Since) {
		u.Since = e.At
	}
	u.Requests += max(e.Requests, 0)
	u.InputTokens += max(e.InputTokens, 0)
	u.OutputTokens += max(e.OutputTokens, 0)
	u.Refused += max(e.Refused, 0)
	u.UnreadRequests += max(e.UnreadRequests, 0)
}

// Counted answers up to where the records of the gateway of epoch are
// counted, 0 for none.
func (l *Ledger) Counted(ctx context.Context, epoch string) (int64, error) {
	return l.store.Counted(ctx, epoch)
}

// Forgotten says that the gateway of epoch forgot what is counted.
func (l *Ledger) Forgotten(ctx context.Context, epoch string) error {
	return l.store.Forgotten(ctx, epoch)
}

// Read notes whether the gateway's records were read, err being why
// not.
func (l *Ledger) Read(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.unread = err != nil
}

// Unread says that the gateway's records were not read last time, so
// that a bot may have used more than is counted.
func (l *Ledger) Unread() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.unread
}

// Of answers the usage of binding by model, in model order, and none
// where no event named it.
func (l *Ledger) Of(binding string) []ModelUsage {
	l.mu.Lock()
	defer l.mu.Unlock()
	usage := []ModelUsage{}
	for _, u := range l.by[binding] {
		usage = append(usage, *u)
	}
	slices.SortFunc(usage, func(a, b ModelUsage) int { return strings.Compare(a.Model, b.Model) })
	return usage
}

// eachDayLimit calls each for every bot of every model key that has a
// limit of tokens a day.
func (s *service) eachDayLimit(ctx context.Context, each func(k Secret, bot string)) error {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	for _, k := range kept {
		if k.Kind != KindModel || k.Limits.TokensPerDay == 0 {
			continue
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return err
		}
		for _, bot := range bots {
			each(k, bot)
		}
	}
	return nil
}

// spentUses are the uses of a model key whose bot used up the tokens
// its owner lets it use of the key today, with when the day ends.
func (s *service) spentUses(ctx context.Context) (map[use]time.Time, error) {
	spent := map[use]time.Time{}
	if s.usage == nil {
		return spent, nil
	}
	now := s.now()
	used, err := s.usage.store.UsedOn(ctx, dayOf(now))
	if err != nil || len(used) == 0 {
		return spent, err
	}
	err = s.eachDayLimit(ctx, func(k Secret, bot string) {
		if used[GatewayName(k.ID, bot)] >= int64(k.Limits.TokensPerDay) {
			spent[use{bot: bot, secret: k.ID}] = dayEnd(now)
		}
	})
	return spent, err
}

// Spent implements Service.
func (s *service) Spent(ctx context.Context) (map[string]bool, error) {
	uses, err := s.spentUses(ctx)
	if err != nil {
		return nil, err
	}
	spent := map[string]bool{}
	for u := range uses {
		spent[u.bot] = true
	}
	return spent, nil
}

// HoldLimits implements Service.
func (s *service) HoldLimits(ctx context.Context) error {
	s.step.Lock()
	defer s.step.Unlock()
	spent, err := s.spentUses(ctx)
	if err != nil {
		return err
	}
	if maps.Equal(spent, s.spent) {
		return nil
	}
	_, err = s.sync(ctx)
	return err
}

// countSpent has s.spent be what is spent now, or as it was where that
// cannot be read. s.step is held.
func (s *service) countSpent(ctx context.Context) {
	spent, err := s.spentUses(ctx)
	if err != nil {
		s.usage.Read(err)
		slog.WarnContext(ctx, "what the bots used of their model keys was not read", "error", err)
		return
	}
	s.spent = spent
}

// DayLimits implements Service.
func (s *service) DayLimits(ctx context.Context, bot string) (string, error) {
	var limits []string
	err := s.eachDayLimit(ctx, func(k Secret, of string) {
		if of == bot {
			limits = append(limits, fmt.Sprintf("%s=%d", k.ID, k.Limits.TokensPerDay))
		}
	})
	if err != nil {
		return "", err
	}
	slices.Sort(limits)
	return strings.Join(limits, " "), nil
}

// WithUsage answers, on each bot given a model key, the usage ledger
// keeps for that bot's binding of it, and holds each key's limit of a
// day against it. Without it no use carries usage and no limit holds.
func WithUsage(ledger *Ledger) Option {
	return func(s *service) { s.usage = ledger }
}
