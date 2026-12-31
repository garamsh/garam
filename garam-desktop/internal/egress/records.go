package egress

import (
	"context"
	"path/filepath"

	"github.com/garamsh/sluice/egressapi"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// UsagePage is a gateway's records after a read's place, as usage
// events: its epoch, the sequence of its last record, and whether it
// answered any record, so another page may follow. Refused are the
// names it refused a bot, as none of their addresses was public or
// confirmed.
type UsagePage struct {
	Events  []secret.UsageEvent
	Refused []string
	Epoch   string
	Through int64
	More    bool
}

// Sources are the folders of the gateways that a bot may use a model key
// through: this one's, and those of before with a connection still open.
func (g *Gateway) Sources() []string {
	sources := []string{g.dir}
	if !generationName.MatchString(filepath.Base(g.dir)) {
		return sources
	}
	for _, other := range generations(filepath.Dir(g.dir)) {
		if other != g.dir {
			sources = append(sources, other)
		}
	}
	return sources
}

// Usage reads the records of the gateway in source after the sequence
// after of epoch, every record it holds where epoch is not its own, as
// the model usage of the secrets this app put, and the names it refused
// an address of. Every other record is skipped. A gateway that does not
// run holds none.
func (g *Gateway) Usage(ctx context.Context, source, epoch string, after int64) (UsagePage, error) {
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	r, err := g.of(source).Records(ctx, epoch, after)
	if err != nil {
		if g.notRunning(err) {
			err = nil
		}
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
		if rec.RefusedAddress != nil {
			page.Refused = append(page.Refused, rec.RefusedAddress.Host)
		}
	}
	return page, nil
}

// Forget has the gateway in source forget its records of epoch up to
// and including through, which the app has kept.
func (g *Gateway) Forget(ctx context.Context, source, epoch string, through int64) error {
	ctx, cancel := context.WithTimeout(ctx, g.limit)
	defer cancel()
	return called(g.of(source).Forget(ctx, epoch, through))
}

// of is the client of the gateway in source.
func (g *Gateway) of(source string) *egressapi.Client {
	if source == g.dir {
		return g.client
	}
	return egressapi.NewClient(egresssocket.Control(source))
}

// eventOf is rec as a usage event, and false for a record of another
// kind or of another caller's secret.
func eventOf(rec egressapi.Record) (secret.UsageEvent, bool) {
	if rec.LLMUsage == nil || rec.LLMUsage.Secret.Caller != Caller {
		return secret.UsageEvent{}, false
	}
	u := rec.LLMUsage
	return secret.UsageEvent{Workspace: u.Workspace, At: u.Minute, Binding: u.Secret.Name, Model: u.Model,
		Requests: u.Requests, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, Refused: u.Refused, UnreadRequests: u.UnreadRequests}, true
}
