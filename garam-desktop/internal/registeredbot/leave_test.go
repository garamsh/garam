package registeredbot_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// kept is a Repository that holds registrations in memory.
type kept struct {
	registeredbot.Repository
	all map[string]registeredbot.Registration
	// moved holds the pages of memory kept as written.
	moved          map[string]int
	choicesDropped bool
}

func (k *kept) MovedMemory(context.Context, string) (map[string]int, error) {
	out := map[string]int{}
	maps.Copy(out, k.moved)
	return out, nil
}

func (k *kept) KeepMoved(_ context.Context, _ string, m registeredbot.MovedPage) error {
	if k.moved == nil {
		k.moved = map[string]int{}
	}
	k.moved[m.ID] = m.Version
	return nil
}

func (k *kept) List(context.Context) ([]registeredbot.Registration, error) {
	var all []registeredbot.Registration
	for _, r := range k.all {
		all = append(all, r)
	}
	return all, nil
}

func (k *kept) Save(_ context.Context, r registeredbot.Registration) error {
	k.all[r.ID] = r
	return nil
}

// hub notes what the hub was told of the bots.
type hub struct {
	registeredbot.Hub
	halted, untagged, released, removed, ended []string
}

func (h *hub) Untag(_ context.Context, organization, bot string) error {
	h.untagged = append(h.untagged, organization+"/"+bot)
	return nil
}

func (h *hub) Halt(_ context.Context, bot string) error {
	h.halted = append(h.halted, bot)
	return nil
}

func (h *hub) Release(_ context.Context, bot string) error {
	h.released = append(h.released, bot)
	return nil
}

func (h *hub) Remove(_ context.Context, bot string) error {
	h.removed = append(h.removed, bot)
	return nil
}

func (h *hub) Ended(_ context.Context, organization, name string) {
	h.ended = append(h.ended, organization+"/"+name)
}

func TestLeave_EndsEveryRegistrationWithTheOrganizationThroughTheEndedPath(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	repository := &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Name: "Ada", State: registeredbot.StateActive, Bot: "b1"},
		"r2": {ID: "r2", Organization: "acme", Name: "Waiting", State: registeredbot.StateRequested},
		"r3": {ID: "r3", Organization: "beta", Name: "Other", State: registeredbot.StateActive, Bot: "b3"},
		"r4": {ID: "r4", Organization: "acme", Name: "Done", State: registeredbot.StateEnded, Disconnected: true},
	}}
	h := &hub{}
	// The platform is nil: this PC has left the organization, which is
	// not asked.
	service := registeredbot.NewService(repository, nil, h, noOrganizations{}, func() time.Time { return now }, registeredbot.PC{})

	require.NoError(t, service.Leave(t.Context(), "acme"))

	ada := repository.all["r1"]
	assert.Equal(t, registeredbot.StateEnded, ada.State)
	assert.True(t, ada.Disconnected)
	assert.Equal(t, now, ada.EndedAt)
	assert.Equal(t, registeredbot.StateEnded, repository.all["r2"].State)
	assert.Equal(t, registeredbot.StateActive, repository.all["r3"].State, "another organization's registration stays")
	assert.Equal(t, []string{"acme/b1"}, h.untagged)
	assert.Equal(t, []string{"b1"}, h.halted, "the bot is stopped")
	assert.Equal(t, []string{"b1"}, h.released)
	assert.Empty(t, h.removed, "leaving deletes no bot")
	assert.ElementsMatch(t, []string{"acme/Ada", "acme/Waiting"}, h.ended, "the owner is told of each, and not again of the one that ended before")
}

func (h *hub) Given(context.Context, string) ([]registeredbot.Given, error) { return nil, nil }

func (h *hub) Hold(context.Context, string) (func(context.Context) error, error) {
	return func(context.Context) error { return nil }, nil
}

func (h *hub) KeepsMemory() bool { return false }

// reads answers a registration read as it is told to.
type reads struct {
	organization
	err  error
	soul string
}

func (r *reads) Get(context.Context, string, string) (registeredbot.Remote, error) {
	return registeredbot.Remote{Slug: "reg-1", Name: "Scout", State: r.state, SoulVersion: 1, SOUL: r.soul}, r.err
}

func leftBehind(t *testing.T, seat string) (*kept, *reads, *steps, registeredbot.Service) {
	t.Helper()
	repository := &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Slug: "reg-1", Name: "Scout", State: registeredbot.StateActive, Bot: "b1", Isolation: "isolated", Seat: seat},
	}}
	platform := &reads{organization: organization{state: registeredbot.StateActive}, soul: "You help."}
	h := &steps{}
	service := registeredbot.NewService(repository, platform, h, noOrganizations{}, time.Now, registeredbot.PC{})
	require.NoError(t, service.Leave(t.Context(), "acme"))
	return repository, platform, h, service
}

func TestSync_ConnectsAgainARegistrationSetAsideOnceItsOwnerReadsItActive(t *testing.T) {
	repository, platform, h, service := leftBehind(t, "")

	platform.err = errors.New("not found")
	require.NoError(t, service.Sync(t.Context()), "an account that cannot read it reports nothing")
	platform.err, platform.soul = nil, ""
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, registeredbot.StateEnded, repository.all["r1"].State, "and a member who does not own it connects nothing")
	assert.Zero(t, h.count("contain"))

	platform.soul = "You help."
	require.NoError(t, service.Sync(t.Context()))

	back := repository.all["r1"]
	assert.Equal(t, registeredbot.StateActive, back.State)
	assert.Equal(t, "b1", back.Bot)
	assert.False(t, back.Disconnected)
	assert.Equal(t, 1, h.count("tag"))
	assert.Zero(t, h.count("create"))
}

func TestSync_LeavesEndedWhatTheOrganizationEndedTheBotDeletedAndASeatHeld(t *testing.T) {
	for name, c := range map[string]struct {
		seat  string
		after func(*testing.T, *reads, registeredbot.Service)
	}{
		"ended by the organization": {after: func(t *testing.T, p *reads, s registeredbot.Service) {
			p.state = registeredbot.StateEnded
			require.NoError(t, s.Sync(t.Context()))
			p.state = registeredbot.StateActive
		}},
		"the bot deleted": {after: func(t *testing.T, _ *reads, s registeredbot.Service) {
			require.NoError(t, s.BotDeleted(t.Context(), "b1"))
		}},
		"a seat's": {seat: "s1", after: func(*testing.T, *reads, registeredbot.Service) {}},
	} {
		t.Run(name, func(t *testing.T) {
			repository, platform, h, service := leftBehind(t, c.seat)
			c.after(t, platform, service)

			require.NoError(t, service.Sync(t.Context()))

			assert.Equal(t, registeredbot.StateEnded, repository.all["r1"].State)
			assert.Zero(t, h.count("contain"))
		})
	}
}
