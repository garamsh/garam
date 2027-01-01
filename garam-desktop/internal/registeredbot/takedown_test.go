package registeredbot_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

func (k *kept) Drop(_ context.Context, id string) error {
	delete(k.all, id)
	return nil
}

func (k *kept) DropChoices(context.Context) error {
	k.choicesDropped = true
	return nil
}

// removing is a hub whose removal of a bot fails as told.
type removing struct {
	hub
	fails map[string]error
}

func (r *removing) Remove(ctx context.Context, bot string) error {
	if err := r.fails[bot]; err != nil {
		return err
	}
	return r.hub.Remove(ctx, bot)
}

func takenDown(h registeredbot.Hub) (*kept, registeredbot.Service) {
	repository := &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Name: "Ada", State: registeredbot.StateActive, Bot: "b1", Seat: "s1"},
		"r2": {ID: "r2", Organization: "acme", Name: "Waiting", State: registeredbot.StateRequested},
		"r3": {ID: "r3", Organization: "acme", Name: "Deleted", State: registeredbot.StateActive, Bot: "b3", Seat: "s3", Gone: true},
	}}
	// The platform is nil: the organization is told nothing.
	return repository, registeredbot.NewService(repository, nil, h, noOrganizations{}, time.Now, registeredbot.PC{})
}

// takeDown takes every bot down and has nothing else to end of it.
func takeDown(t *testing.T, s registeredbot.Service, reached bool) ([]string, error) {
	t.Helper()
	return s.TakeDown(t.Context(), reached, func(context.Context, string) error { return nil })
}

func TestTakeDown_TakesEveryBotOffThisPCAndTellsTheOrganizationNothing(t *testing.T) {
	h := &hub{}
	repository, service := takenDown(h)

	_, err := takeDown(t, service, true)
	require.NoError(t, err)

	assert.Equal(t, []string{"b1"}, h.removed)
	assert.Equal(t, []string{"acme/b1"}, h.untagged)
	assert.Empty(t, h.ended)
	assert.NotContains(t, repository.all, "r1")
	assert.Contains(t, repository.all, "r2", "one with no bot is no bot of this PC")
	assert.Contains(t, repository.all, "r3", "its seat is still to be given up")
	assert.True(t, repository.choicesDropped)
	_, err = takeDown(t, service, true)
	require.NoError(t, err, "asked again")
}

func TestTakeDown_AsksNoDaemonThatIsNotReached(t *testing.T) {
	h := &hub{}
	repository, service := takenDown(h)

	_, err := takeDown(t, service, false)
	require.NoError(t, err)

	assert.Empty(t, h.removed)
	assert.NotContains(t, repository.all, "r1")
}

func TestTakeDown_KeepsTheRecordOfABotThatIsLeft(t *testing.T) {
	h := &removing{fails: map[string]error{"b1": errors.New("it goes on")}}
	repository, service := takenDown(h)

	var ended []string
	end := func(_ context.Context, bot string) error { ended = append(ended, bot); return nil }

	left, err := service.TakeDown(t.Context(), true, end)

	require.ErrorContains(t, err, "Ada")
	assert.Equal(t, []string{"b1"}, left)
	assert.Empty(t, ended, "one that still runs keeps what it has")
	assert.Contains(t, repository.all, "r1")
	h.fails["b1"] = participant.ErrUnknown
	_, err = service.TakeDown(t.Context(), true, end)
	require.NoError(t, err, "one the hub does not know is gone")
	assert.Equal(t, []string{"b1"}, ended)
	assert.NotContains(t, repository.all, "r1")
}

func (s *seated) Drop(ctx context.Context, id string) error { return s.kept.Drop(ctx, id) }

func (s *seated) DropChoices(context.Context) error {
	clear(s.choices)
	return nil
}

// A bot brought back after its disk was removed is another bot, made anew
// under a key of its own: nothing is looked for of the one before.
func TestTakeDown_LeavesASeatToBeBroughtToThisPCAnew(t *testing.T) {
	repository, h := keeping(inSeat()), &pc{}
	repository.choices["acme/s1"] = registeredbot.Kept{Organization: "acme", Seat: "s1", Version: 1, Key: "BEFORE"}
	s := &server{seats: []registeredbot.Seat{filled(&thisPC)}, answer: filled(&thisPC)}
	service := seats(repository, s, h)

	_, err := takeDown(t, service, true)
	require.NoError(t, err)
	require.NoError(t, service.Sync(t.Context()))

	assert.Empty(t, h.made, "none is made before its owner brings it")
	assert.Empty(t, s.removed, "the seat keeps its bot")

	require.NoError(t, service.Bring(t.Context(), "acme", "s1", registeredbot.Choice{Engine: "claude-code"}))

	require.Len(t, h.made, 1)
	assert.NotEqual(t, "BEFORE", h.made[0].Key)
	assert.NotEmpty(t, h.made[0].Key)
	all, err := service.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.NotEqual(t, "r1", all[0].ID)
}

// One that is not taken off leaves the others taken off, and is found by
// its record when asked again.
func TestTakeDown_GoesOnPastABotThatIsLeft(t *testing.T) {
	h := &hub{}
	repository, service := takenDown(h)
	repository.all["r4"] = registeredbot.Registration{ID: "r4", Organization: "acme", Name: "Bea", State: registeredbot.StateActive, Bot: "b4", Seat: "s4"}

	left, err := service.TakeDown(t.Context(), true, func(_ context.Context, bot string) error {
		if bot == "b1" {
			return errors.New("its chat is busy")
		}
		return nil
	})

	require.Error(t, err)
	assert.Equal(t, []string{"b1"}, left)
	assert.Contains(t, repository.all, "r1")
	assert.NotContains(t, repository.all, "r4")
}
