package workspaceaccess

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

// listed answers all of a place's workspaces.
type listed struct {
	workspace.Provider
	all []workspace.Workspace
}

func (l listed) List(context.Context) ([]workspace.Workspace, error) { return slices.Clone(l.all), nil }

// onlySpace is the one attachment of each Bot.
const onlySpace = "work"

// oneBot declares each Bot with onlySpace.
type oneBot struct{ noBots }

func (oneBot) Bot(_ context.Context, bot Bot) (Declared, bool, error) {
	return Declared{UID: "uid-" + bot.Name, First: onlySpace, Attachments: map[string]Attachment{onlySpace: {}}}, true, nil
}

// slowChange takes the rest of a pass for each Bot it settles.
type slowChange struct {
	EngineChange
	end     func()
	settled []string
}

func (c *slowChange) Settle(_ context.Context, pass enginechange.Pass) error {
	c.settled = append(c.settled, pass.Bot.Name)
	c.end()

	return nil
}

func TestSyncEngines_GoesOnWhereThePassBeforeRanOutOfTime(t *testing.T) {
	change, held := &slowChange{}, listed{}
	s := pinsService(t, pods{}, keypins.NewMemory(time.Now()), func(c *Config) {
		c.Bots = oneBot{}
	})
	for i := range 3 {
		bot := Bot{Namespace: team, Name: fmt.Sprintf("bot-%d", i)}
		held.all = append(held.all, workspace.Workspace{
			Name: workspaceName(sweepRelease, bot, "uid-"+bot.Name, onlySpace),
			Spec: workspace.Spec{Labels: labelsOf(sweepRelease, bot, "uid-"+bot.Name, onlySpace)},
		})
	}
	s.cfg.Places["computers"] = Place{Provider: held}
	s.cfg.Engines = &Engines{Change: change, Computers: "computers"}

	for range 4 {
		ctx, cancel := context.WithCancel(t.Context())
		change.end = cancel
		s.syncEngines(ctx)
	}

	require.Len(t, change.settled, 4, "one in each pass")
	assert.Len(t, slices.Compact(slices.Sorted(slices.Values(change.settled[:3]))), 3, "each had its turn")
	assert.Equal(t, change.settled[0], change.settled[3])

	change.settled, change.end = nil, func() {}
	s.syncEngines(t.Context())
	assert.Len(t, change.settled, 3, "a pass with time enough comes to all, those before its first too")
}
