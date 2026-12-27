package participant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func TestCreateBot_DeclaresTheModelItIsGiven(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)

	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", Model: "claude-opus-5-5"})

	require.NoError(t, err)
	require.Len(t, daemon.declared, 1)
	assert.Equal(t, "claude-opus-5-5", daemon.declared[0].Model)
}

func TestCreateBot_DeclaresTheWorkerModelItIsGivenApartFromItsModel(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)

	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", Model: "claude-opus-5-5", WorkerModel: "claude-haiku-5-5"})

	require.NoError(t, err)
	require.Len(t, daemon.declared, 1)
	assert.Equal(t, "claude-opus-5-5", daemon.declared[0].Model)
	assert.Equal(t, "claude-haiku-5-5", daemon.declared[0].WorkerModel)
}

func TestCreateBot_RefusesAWorkerModelItsEngineLacks(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)

	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", WorkerModel: "gpt-9"})

	assert.ErrorIs(t, err, engine.ErrUnknownModel)
	assert.Empty(t, daemon.declared, "nothing is declared")
}

func TestCreateBot_RefusesAModelItsEngineLacks(t *testing.T) {
	for name, bot := range map[string]participant.NewBot{
		"a model no engine holds":                  {Name: "Mira", Model: "gpt-9"},
		"a model of an engine that lists none":     {Name: "Mira", Harness: "codex", Internet: []string{"api.openai.com"}, Model: "claude-opus-5-5"},
		"another engine's model for the named one": {Name: "Mira", Harness: "pi", Internet: []string{"x.test"}, Model: "claude-haiku-5-5"},
	} {
		t.Run(name, func(t *testing.T) {
			daemon := &bots{held: map[string]bool{}}
			s := serviceOver(t, daemon)

			_, err := s.CreateBot(t.Context(), bot)

			assert.ErrorIs(t, err, engine.ErrUnknownModel)
			assert.Empty(t, daemon.declared, "nothing is declared")
			all, listErr := s.List(t.Context())
			require.NoError(t, listErr)
			assert.Len(t, all, 1, "only the owner is kept")
		})
	}
}

func TestSetModel_ChangesTheBotsModelAndClearsItWithNone(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)

	got, err := s.SetModel(t.Context(), mira.ID, "claude-sonnet-5-5")
	require.NoError(t, err)
	_, err = s.SetModel(t.Context(), mira.ID, "")
	require.NoError(t, err)

	assert.Equal(t, mira, got)
	assert.Equal(t, []string{"mira:claude-sonnet-5-5", "mira:"}, daemon.models)
}

func TestSetModel_RefusesWhatIsNoBotOrNoModelOfItsEngine(t *testing.T) {
	tests := []struct {
		name, id, model string
		want            error
	}{
		{"the owner", participant.OwnerID, "claude-opus-5-5", participant.ErrNotBot},
		{"no participant", "nobody", "claude-opus-5-5", participant.ErrUnknown},
		{"a model its engine lacks", "mira", "gpt-9", engine.ErrUnknownModel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			daemon := &bots{held: map[string]bool{}}
			s := serviceOver(t, daemon)
			_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
			require.NoError(t, err)

			_, err = s.SetModel(t.Context(), tt.id, tt.model)

			assert.ErrorIs(t, err, tt.want)
			assert.Empty(t, daemon.models)
		})
	}
}

// An engine whose catalog lists no model takes the ones a kept key allows.
func TestSetModel_TakesAModelAKeptKeyAllows(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon, participant.WithKeyModels(func(_ context.Context, harness string) ([]string, error) {
		return map[string][]string{"codex": {"gpt-6"}}[harness], nil
	}))
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", Harness: "codex", Model: "gpt-6"})
	require.NoError(t, err)

	_, err = s.SetModel(t.Context(), mira.ID, "gpt-6")
	require.NoError(t, err)
	_, err = s.SetModel(t.Context(), mira.ID, "gpt-9")

	assert.ErrorIs(t, err, engine.ErrUnknownModel)
}

func TestSetModel_KeepsNothingTheDaemonDidNotTake(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	down := errors.New("down")
	daemon.fail = down

	_, err = s.SetModel(t.Context(), mira.ID, "claude-opus-5-5")

	assert.ErrorIs(t, err, down)
}
