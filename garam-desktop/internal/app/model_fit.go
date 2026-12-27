package app

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// keyProviders are the providers whose keys a bot on harness reaches its
// model with, leaving a cloud's out: a cloud's bot runs its first
// deployment where its own model is none of them (bot ADR 0137).
func keyProviders(harness string) []secret.Provider {
	if provider, ok := modelKeys[harness]; ok {
		return []secret.Provider{provider}
	}
	if runsOn, err := engine.Lookup(harness); err == nil && runsOn.SignIn.Kind == engine.SignInKey {
		return []secret.Provider{secret.ProviderAnthropic, secret.ProviderOpenAI}
	}
	return nil
}

// modelNames are the models k allows as a bot on harness names them.
func modelNames(harness string, k secret.Secret) []string {
	if _, ok := modelKeys[harness]; ok {
		return k.AllowedModels
	}
	named := make([]string, len(k.AllowedModels))
	for i, model := range k.AllowedModels {
		named[i] = string(k.Provider) + "/" + model
	}
	return named
}

// LacksModel implements automation.Engines. The first key listed of each
// provider is the bot's (bot ADR-0096). A free model needs no key.
func (e engines) LacksModel(ctx context.Context, bot string) (bool, error) {
	p, err := e.participants.Resolve(ctx, bot)
	if err != nil {
		return false, err
	}
	harness := cmp.Or(p.Harness, engine.Default)
	providers := keyProviders(harness)
	if providers == nil {
		return false, nil
	}
	kept, err := e.keys.List(ctx)
	if err != nil {
		return false, err
	}
	var allowed []string
	taken := map[secret.Provider]bool{}
	for _, k := range kept {
		if k.Kind != secret.KindModel || !slices.Contains(providers, k.Provider) || taken[k.Provider] {
			continue
		}
		bots, err := e.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return false, err
		}
		if slices.Contains(bots, bot) {
			taken[k.Provider] = true
			allowed = append(allowed, modelNames(harness, k)...)
		}
	}
	if len(allowed) == 0 {
		return false, nil
	}
	model, err := e.model(ctx, bot)
	if err != nil {
		return false, err
	}
	return !strings.HasPrefix(model, engine.KeylessProvider+"/") && !slices.Contains(allowed, model), nil
}

// fit puts bot on the model of the key id where the key allows that one
// alone.
func (e engines) fit(ctx context.Context, id, bot string) error {
	k, err := e.keys.Get(ctx, id)
	if err != nil || k.Kind != secret.KindModel || len(k.AllowedModels) != 1 {
		return err
	}
	p, err := e.participants.Resolve(ctx, bot)
	if err != nil {
		return err
	}
	harness := cmp.Or(p.Harness, engine.Default)
	if !slices.Contains(keyProviders(harness), k.Provider) {
		return nil
	}
	only := modelNames(harness, k)[0]
	if model, err := e.model(ctx, bot); err != nil || model == only {
		return err
	}
	_, err = e.participants.SetModel(ctx, bot, only)
	return err
}

// fittedSecrets are the secrets as the owner's screens give them.
type fittedSecrets struct {
	secret.Service
	runs engines
}

// GiveWhole implements secret.Service. A model that could not be set
// fails no giving: the chat asks for one before it sends.
func (s fittedSecrets) GiveWhole(ctx context.Context, id, bot string) error {
	if err := s.Service.GiveWhole(ctx, id, bot); err != nil {
		return err
	}
	if err := s.runs.fit(context.WithoutCancel(ctx), id, bot); err != nil && !errors.Is(err, secret.ErrNotFound) {
		slog.WarnContext(ctx, "the bot was not put on the model of its key", "bot", bot,
			"error", errorx.Wrap(err, "set the model"))
	}
	return nil
}

// keyModels are the models the kept keys of a provider allow a bot on
// harness, which its engine's catalog may not hold.
func keyModels(keys secret.Repository) func(ctx context.Context, harness string) ([]string, error) {
	return func(ctx context.Context, harness string) ([]string, error) {
		provider, ok := modelKeys[harness]
		if !ok {
			return nil, nil
		}
		kept, err := keys.List(ctx)
		if err != nil {
			return nil, err
		}
		var models []string
		for _, k := range kept {
			if k.Kind == secret.KindModel && k.Provider == provider {
				models = append(models, k.AllowedModels...)
			}
		}
		return models, nil
	}
}
