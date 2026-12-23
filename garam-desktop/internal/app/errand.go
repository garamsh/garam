package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// errandKeys is the errand.Keys over the owner's secrets.
type errandKeys struct{ secrets secret.Service }

// Follow implements errand.Keys.
func (k errandKeys) Follow(ctx context.Context) error { return k.secrets.FollowErrands(ctx) }

// errandBots reads the errands' Bots by the owner's bot each does them
// for, whose model keys they are given.
func errandBots(workspaces errand.Repository) func(context.Context) (map[string][]string, error) {
	return func(ctx context.Context) (map[string][]string, error) {
		kept, err := workspaces.Workspaces(ctx)
		if err != nil {
			return nil, err
		}
		bots := map[string][]string{}
		for _, w := range kept {
			bots[w.BotName] = append(bots[w.BotName], w.Name)
		}
		return bots, nil
	}
}
