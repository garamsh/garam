package egress

import (
	"context"

	"github.com/garamsh/sluice/egressapi"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// UsagePage is the gateway's records after a read's place, as usage
// events: its epoch, the sequence of its last record, and whether it
// answered any record, so another page may follow.
type UsagePage struct {
	Events  []secret.UsageEvent
	Epoch   string
	Through int64
	More    bool
}

// Usage reads the gateway's records after the sequence after of epoch,
// every record it holds where epoch is not its own, as the model usage
// and limits reached of the secrets this app put. Every other record
// is skipped.
func (g *Gateway) Usage(ctx context.Context, epoch string, after int64) (UsagePage, error) {
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	r, err := g.client.Records(ctx, epoch, after)
	if err != nil {
		return UsagePage{Epoch: epoch, Through: after}, called(err)
	}
	page := UsagePage{Epoch: r.Epoch, Through: after, More: len(r.Records) > 0, Events: []secret.UsageEvent{}}
	if r.Epoch != epoch {
		page.Through = 0
	}
	for _, rec := range r.Records {
		page.Through = max(page.Through, rec.Seq)
		if e, ok := eventOf(rec); ok {
			page.Events = append(page.Events, e)
		}
	}
	return page, nil
}

// Forget has the gateway forget its records of epoch up to and
// including through, which the app has kept.
func (g *Gateway) Forget(ctx context.Context, epoch string, through int64) error {
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	return called(g.client.Forget(ctx, epoch, through))
}

// eventOf is rec as a usage event, and false for a record of another
// kind or of another caller's secret.
func eventOf(rec egressapi.Record) (secret.UsageEvent, bool) {
	switch {
	case rec.LLMUsage != nil && rec.LLMUsage.Secret.Caller == Caller:
		u := rec.LLMUsage
		return secret.UsageEvent{Workspace: u.Workspace, At: u.Minute, Binding: u.Secret.Name, Model: u.Model,
			Requests: u.Requests, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, Refused: u.Refused}, true
	case rec.LLMLimit != nil && rec.LLMLimit.Secret.Caller == Caller:
		l := rec.LLMLimit
		return secret.UsageEvent{Workspace: l.Workspace, At: l.At, Binding: l.Secret.Name, Model: l.Model, Reached: true, Limit: l.Limit}, true
	}
	return secret.UsageEvent{}, false
}
