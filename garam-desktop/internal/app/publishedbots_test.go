package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// madeBots is a participant.Service that makes bots in order and
// records what the tools held when it made each.
type madeBots struct {
	participant.Service
	order *[]string
	err   error
}

func (m madeBots) CreateBot(_ context.Context, bot participant.NewBot) (participant.Participant, error) {
	*m.order = append(*m.order, "made "+bot.Name)
	if m.err != nil {
		return participant.Participant{}, m.err
	}
	return participant.Participant{ID: bot.Name, Kind: participant.KindBot, Name: bot.Name}, nil
}

type publishes struct {
	order *[]string
	err   error
}

func (p publishes) Publish(context.Context) error {
	*p.order = append(*p.order, "published")
	return p.err
}

func TestPublishedBots_PutsTheToolsAfterMakingTheBotAndBeforeAnswering(t *testing.T) {
	var order []string
	bots := publishedBots{Service: madeBots{order: &order}, tools: publishes{order: &order}}

	made, err := bots.CreateBot(context.Background(), participant.NewBot{Name: "mira"})

	require.NoError(t, err)
	assert.Equal(t, "mira", made.ID)
	assert.Equal(t, []string{"made mira", "published"}, order)
}

func TestPublishedBots_KeepsTheBotWhereTheToolsCannotBePut(t *testing.T) {
	var order []string
	bots := publishedBots{Service: madeBots{order: &order}, tools: publishes{order: &order, err: errors.New("daemon unreachable")}}

	made, err := bots.CreateBot(context.Background(), participant.NewBot{Name: "mira"})

	require.NoError(t, err, "the tools' server puts the list at its next round")
	assert.Equal(t, "mira", made.ID)
	assert.Equal(t, []string{"made mira", "published"}, order, "control: the put was tried")
}

func TestPublishedBots_PutsNoToolsWhereTheBotWasNotMade(t *testing.T) {
	var order []string
	bots := publishedBots{Service: madeBots{order: &order, err: participant.ErrNoName}, tools: publishes{order: &order}}

	_, err := bots.CreateBot(context.Background(), participant.NewBot{Name: "mira"})

	require.ErrorIs(t, err, participant.ErrNoName)
	assert.Equal(t, []string{"made mira"}, order)
}
