package app

import (
	"context"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// errandKeys is the errand.Keys over the owner's secrets. usage, nil
// where the hub runs no gateway, reads what was used until now.
type errandKeys struct {
	secrets secret.Service
	usage   *LLMUsage
}

// Follow implements errand.Keys.
func (k errandKeys) Follow(ctx context.Context) error { return k.secrets.FollowErrands(ctx) }

// Spent implements errand.Keys. A gateway that does not answer lets no
// request of a key through either, which the bot is told.
func (k errandKeys) Spent(ctx context.Context, bot string) (bool, error) {
	if k.usage != nil {
		if err := k.usage.Step(ctx); err != nil {
			slog.WarnContext(ctx, "read the egress gateway's model usage", "error", err)
		}
	}
	spent, err := k.secrets.Spent(ctx)
	return spent[bot], err
}

// DayLimits implements errand.Keys.
func (k errandKeys) DayLimits(ctx context.Context, bot string) (string, error) {
	return k.secrets.DayLimits(ctx, bot)
}

// errandBots reads the confined Bots, of errands and of requests from
// outside, by the owner's bot each works for, whose model keys they are
// given.
func errandBots(workspaces errand.Repository, requests outside.Repository) func(context.Context) (map[string][]string, error) {
	return func(ctx context.Context) (map[string][]string, error) {
		kept, err := workspaces.Workspaces(ctx)
		if err != nil {
			return nil, err
		}
		bots := map[string][]string{}
		for _, w := range kept {
			bots[w.BotName] = append(bots[w.BotName], w.Name)
		}
		records, err := requests.All(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			bots[r.Bot] = append(bots[r.Bot], r.Name)
		}
		return bots, nil
	}
}
