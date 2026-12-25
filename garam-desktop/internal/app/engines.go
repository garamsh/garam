package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// engines says what the engines of the PC's bots run on, for what
// starts with nobody having pressed anything (ADR-0377).
type engines struct {
	*place.Client
	participants participant.Service
	keys         secret.Repository
	grants       permission.Service
}

// modelKeys is the provider whose model key each engine that may run on
// a login of the PC runs on instead.
var modelKeys = map[string]secret.Provider{
	"claude-code": secret.ProviderAnthropic,
	"codex":       secret.ProviderOpenAI,
}

// RunsUnattended implements message.Engines and automation.Engines.
func (e engines) RunsUnattended(ctx context.Context, bot string) (bool, error) {
	runs, err := e.Client.RunsUnattended(ctx, bot)
	if errors.Is(err, place.ErrUnreachable) || errors.Is(err, place.ErrNotAdmitted) || errors.Is(err, place.ErrUnsupported) {
		err = fmt.Errorf("%w: %w", message.ErrUnreachable, err)
	}
	return runs, err
}

// GivenKey implements message.Engines and automation.Engines.
func (e engines) GivenKey(ctx context.Context, bot string) (bool, error) {
	p, err := e.participants.Resolve(ctx, bot)
	if err != nil {
		return false, err
	}
	provider, ok := modelKeys[cmp.Or(p.Harness, engine.Default)]
	if !ok {
		return false, nil
	}
	kept, err := e.keys.List(ctx)
	if err != nil {
		return false, err
	}
	for _, k := range kept {
		if k.Kind != secret.KindModel || k.Provider != provider {
			continue
		}
		bots, err := e.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil || slices.Contains(bots, bot) {
			return err == nil, err
		}
	}
	return false, nil
}
