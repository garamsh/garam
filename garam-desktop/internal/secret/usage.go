package secret

import (
	"slices"
	"strings"
	"sync"
	"time"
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

// Ledger keeps, in memory, the model usage the gateway's LLM listener
// recorded for each binding. The hub reads the gateway's records into
// it and has the gateway forget them, so it counts what the gateway
// recorded while the app ran.
type Ledger struct {
	mu sync.Mutex
	// by is each binding's usage, by model.
	by map[string]map[string]*ModelUsage
}

// NewLedger returns a Ledger that counts nothing yet.
func NewLedger() *Ledger {
	return &Ledger{by: map[string]map[string]*ModelUsage{}}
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
			if u.LimitAt == nil || !e.At.Before(*u.LimitAt) {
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

// Of answers the usage of bindings together by model, in model order,
// and none where no event named one.
func (l *Ledger) Of(bindings ...string) []ModelUsage {
	l.mu.Lock()
	defer l.mu.Unlock()
	usage := []ModelUsage{}
	for _, binding := range bindings {
		for _, u := range l.by[binding] {
			at := slices.IndexFunc(usage, func(c ModelUsage) bool { return c.Model == u.Model })
			if at < 0 {
				at = len(usage)
				usage = append(usage, ModelUsage{Model: u.Model, Since: u.Since})
			}
			usage[at].add(*u)
		}
	}
	slices.SortFunc(usage, func(a, b ModelUsage) int { return strings.Compare(a.Model, b.Model) })
	return usage
}

// add counts what u did in with c, the latest limit reached standing.
func (c *ModelUsage) add(u ModelUsage) {
	c.Requests += u.Requests
	c.InputTokens += u.InputTokens
	c.OutputTokens += u.OutputTokens
	c.Refused += u.Refused
	if u.Since.Before(c.Since) {
		c.Since = u.Since
	}
	if u.LimitAt != nil && (c.LimitAt == nil || u.LimitAt.After(*c.LimitAt)) {
		at := *u.LimitAt
		c.Limit, c.LimitAt = u.Limit, &at
	}
}

// WithUsage answers, on each bot given a model key, the usage ledger
// keeps for that bot's binding of it. Without it no use carries usage.
func WithUsage(ledger *Ledger) Option {
	return func(s *service) { s.usage = ledger }
}
