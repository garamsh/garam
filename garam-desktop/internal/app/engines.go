package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/bot/api/egresssocket"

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
	// gateway is the egress gateway's folder, whose lists say which keys
	// it can put in; empty where the PC runs none.
	gateway string
	// model answers the model a bot's declaration names.
	model func(ctx context.Context, bot string) (string, error)
}

// modelKeys is the provider whose model API each engine that may run on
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
	given, _, err := e.key(ctx, bot)
	if err != nil || !given {
		return false, err
	}
	// A bot declared to sign in with a subscription runs on that whatever
	// keys it was given, and has none to start on.
	subscription, err := e.DeclaresSubscription(ctx, bot)
	return !subscription, err
}

// KeyWorks implements automation.Engines.
func (e engines) KeyWorks(ctx context.Context, bot string) (bool, error) {
	_, provider, err := e.key(ctx, bot)
	if err != nil || provider == "" || e.gateway == "" {
		return provider != "", err
	}
	listed, err := egresssocket.ReadModels(e.gateway, bot)
	if err != nil {
		return false, err
	}
	missing := false
	for _, m := range listed {
		if m.Provider != string(provider) {
			continue
		}
		if m.Missing == "" {
			return true, nil
		}
		missing = true
	}
	return !missing, nil
}

// key says whether bot was given a model key of its engine's provider,
// and that provider where one of those keys allows a model.
func (e engines) key(ctx context.Context, bot string) (given bool, allowed secret.Provider, err error) {
	p, err := e.participants.Resolve(ctx, bot)
	if err != nil {
		return false, "", err
	}
	provider, ok := modelKeys[cmp.Or(p.Harness, engine.Default)]
	if !ok {
		return false, "", nil
	}
	kept, err := e.keys.List(ctx)
	if err != nil {
		return false, "", err
	}
	// A bot given a key of its own runs on that, and on no cloud's.
	cloud, onCloud := false, false
	for _, k := range kept {
		if k.Kind != secret.KindModel || k.Provider.API() != provider {
			continue
		}
		bots, err := e.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return false, "", err
		}
		if !slices.Contains(bots, bot) {
			continue
		}
		names := len(k.AllowedModels) > 0
		if k.Provider != provider {
			cloud, onCloud = true, onCloud || names
			continue
		}
		given = true
		if names {
			return true, provider, nil
		}
	}
	if !given && onCloud {
		return true, provider, nil
	}
	return given || cloud, "", nil
}
