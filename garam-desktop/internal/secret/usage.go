package secret

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// UsageEvent is one record of the egress gateway's LLM listener (bot
// ADR 0096 decision 5): what one workspace's binding of a model key used
// of one model in one minute, or that it reached one of its limits.
// Binding is the name of the gateway's secret the workspace binds,
// which is the GatewayName of the copy kept for one bot, so it names the
// secret and the bot. It holds no value and no prompt.
type UsageEvent struct {
	// Workspace is the gateway's id of the workspace the record is of.
	Workspace string
	At        time.Time
	Binding   string
	Model     string
	// Requests, InputTokens, OutputTokens and Refused are what the
	// binding used of the model in the record's minute: the requests
	// sent, the tokens in and out, and the requests the gateway refused.
	Requests     int64
	InputTokens  int64
	OutputTokens int64
	Refused      int64
	// Reached marks a limit's record: the binding reached Limit, the
	// limit as the gateway names it.
	Reached bool
	Limit   string
}

// ModelUsage is what a bot used of one model through one model key, as
// the gateway's LLM listener recorded it. It is information only and no
// part of a plan limit (ADR-0247).
type ModelUsage struct {
	Model        string `json:"model"`
	Requests     int64  `json:"requests"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
	Refused      int64  `json:"refused"`
	// Since is the time of the oldest event counted.
	Since time.Time `json:"since"`
	// LimitAt is when the gateway last said the bot reached a limit with
	// the model, and Limit which, as the gateway names it; LimitAt is nil
	// where it never said so.
	Limit   string     `json:"limit"`
	LimitAt *time.Time `json:"limitAt"`
}

// LimitTokensPerDay is the gateway's name of the limit on a key's tokens
// for the day, which begins anew at midnight UTC.
const LimitTokensPerDay = "tokensPerDay"

// Ledger keeps, in memory, the model usage the gateway's LLM listener
// recorded for each binding. The hub reads the gateway's records into
// it and has the gateway forget them, so it counts what the gateway
// recorded while the app ran.
type Ledger struct {
	mu sync.Mutex
	// by is each binding's usage, by model.
	by map[string]map[string]*ModelUsage
	// lifted is when each binding was last given other limits.
	lifted map[string]time.Time
}

// NewLedger returns a Ledger that counts nothing yet.
func NewLedger() *Ledger {
	return &Ledger{by: map[string]map[string]*ModelUsage{}, lifted: map[string]time.Time{}}
}

// Add counts events, each once. An event that names no binding or no
// model is skipped.
func (l *Ledger) Add(events ...UsageEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range events {
		if e.Binding == "" || e.Model == "" {
			continue
		}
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
		if e.Reached {
			if e.At.After(l.lifted[e.Binding]) && (u.LimitAt == nil || !e.At.Before(*u.LimitAt)) {
				at := e.At
				u.Limit, u.LimitAt = e.Limit, &at
			}
			continue
		}
		u.Requests += max(e.Requests, 0)
		u.InputTokens += max(e.InputTokens, 0)
		u.OutputTokens += max(e.OutputTokens, 0)
		u.Refused += max(e.Refused, 0)
	}
}

// Of answers the usage of binding by model, in model order, and none
// where no event named it.
func (l *Ledger) Of(binding string) []ModelUsage {
	l.mu.Lock()
	defer l.mu.Unlock()
	usage := []ModelUsage{}
	for _, u := range l.by[binding] {
		c := *u
		if u.LimitAt != nil {
			at := *u.LimitAt
			c.LimitAt = &at
		}
		usage = append(usage, c)
	}
	slices.SortFunc(usage, func(a, b ModelUsage) int { return strings.Compare(a.Model, b.Model) })
	return usage
}

// lift forgets the limit binding reached before now, when it was given
// another.
func (l *Ledger) lift(binding string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lifted[binding] = now
	for _, u := range l.by[binding] {
		u.Limit, u.LimitAt = "", nil
	}
}

// spent says whether binding reached its limit of the day now is in.
func (l *Ledger) spent(binding string, now time.Time) bool {
	day := now.UTC().Truncate(24 * time.Hour)
	return slices.ContainsFunc(l.Of(binding), func(u ModelUsage) bool {
		return u.Limit == LimitTokensPerDay && u.LimitAt != nil && !u.LimitAt.Before(day)
	})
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

// Spent implements Service.
func (s *service) Spent(ctx context.Context) (map[string]bool, error) {
	spent := map[string]bool{}
	if s.usage == nil {
		return spent, nil
	}
	err := s.eachDayLimit(ctx, func(k Secret, bot string) {
		if s.usage.spent(GatewayName(k.ID, bot), s.now()) {
			spent[bot] = true
		}
	})
	if err != nil {
		return nil, err
	}
	return spent, nil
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
// keeps for that bot's binding of it. Without it no use carries usage.
func WithUsage(ledger *Ledger) Option {
	return func(s *service) { s.usage = ledger }
}
