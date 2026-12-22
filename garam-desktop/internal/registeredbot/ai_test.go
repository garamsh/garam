package registeredbot_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

var opus = registeredbot.AI{Engine: "claude-code", Company: "Anthropic", Model: "claude-opus-5-5"}

// running is a Hub whose bot runs on ai.
type running struct {
	*steps
	ai  registeredbot.AI
	err error
}

func (r *running) AI(context.Context, string) (registeredbot.AI, error) { return r.ai, r.err }

// listening is an organization that notes each AI it was told.
type listening struct {
	organization
	told      []registeredbot.AI
	at        time.Time
	err       error
	isolation error
}

func (l *listening) SetAI(_ context.Context, _, _ string, ai registeredbot.AI) (time.Time, error) {
	l.told = append(l.told, ai)
	return l.at, l.err
}

func (l *listening) SetIsolation(context.Context, string, string, string) error { return l.isolation }

func active() *kept {
	repository := accepted()
	r := repository.all["r1"]
	r.State, r.Bot = registeredbot.StateActive, "b1"
	repository.all["r1"] = r
	return repository
}

func listen() *listening {
	return &listening{
		organization: organization{state: registeredbot.StateActive},
		at:           time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
	}
}

func TestSync_AServerThatTakesNoAIIsToldOnceItDoes(t *testing.T) {
	repository, org := active(), listen()
	org.err = registeredbot.ErrUntold
	service := registeredbot.NewService(repository, org, &running{steps: &steps{}, ai: opus}, nil, time.Now)

	require.NoError(t, service.Sync(t.Context()), "an older server is no failure of the bot's")
	assert.Zero(t, repository.all["r1"].AI, "and nothing is kept as told")
	assert.Zero(t, repository.all["r1"].AIToldAt)

	org.err = nil
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, opus, repository.all["r1"].AI)
	assert.Equal(t, org.at, repository.all["r1"].AIToldAt)
}

func TestSync_AFailedTellingOfTheAIIsReportedAndRepeated(t *testing.T) {
	repository, org := active(), listen()
	org.err = errors.New("the server is away")
	service := registeredbot.NewService(repository, org, &running{steps: &steps{}, ai: opus}, nil, time.Now)

	require.ErrorIs(t, service.Sync(t.Context()), org.err)
	assert.Zero(t, repository.all["r1"].AI)

	org.err = nil
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, []registeredbot.AI{opus, opus}, org.told)
}

func TestSync_AnIsolationThatCannotBeToldDoesNotKeepTheAIBack(t *testing.T) {
	repository, org := active(), listen()
	r := repository.all["r1"]
	r.Isolation = "on_this_pc"
	repository.all["r1"] = r
	org.isolation = errors.New("the server is away")
	service := registeredbot.NewService(repository, org, &running{steps: &steps{}, ai: opus}, nil, time.Now)

	require.ErrorIs(t, service.Sync(t.Context()), org.isolation)

	assert.Equal(t, opus, repository.all["r1"].AI)
	assert.Equal(t, "on_this_pc", repository.all["r1"].Isolation, "and the isolation is told on the next Sync")
}

func TestSync_ABotWhoseAIThisPCDoesNotKnowIsNotToldOf(t *testing.T) {
	repository, org := active(), listen()
	service := registeredbot.NewService(repository, org, &running{steps: &steps{}}, nil, time.Now)

	require.NoError(t, service.Sync(t.Context()))

	assert.Empty(t, org.told)
}
