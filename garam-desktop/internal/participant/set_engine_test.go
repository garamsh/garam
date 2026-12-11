package participant_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func TestSetEngine_MovesTheBotAndKeepsTheChoice(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{
		Name: "Mira", SOUL: "You lead.", Harness: "codex", Internet: []string{"api.openai.com"},
	})
	require.NoError(t, err)

	moved, err := s.SetEngine(t.Context(), mira.ID, "claude-code")
	require.NoError(t, err)

	want := mira
	want.Harness = "claude-code"
	assert.Equal(t, want, moved, "the SOUL stays and the engine is the new one")
	assert.Equal(t, []harnessSet{{name: "mira", harness: "claude-code", hosts: []string{"api.anthropic.com"}}},
		daemon.set, "the Bot is moved, and may reach the new engine's hosts")
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "claude-code", all[0].Harness, "the hub keeps the choice")

	again, err := s.SetEngine(t.Context(), mira.ID, "claude-code")
	require.NoError(t, err)
	assert.Equal(t, want, again)
	assert.Len(t, daemon.set, 1, "the engine a bot runs on already moves nothing")
}

func TestSetEngine_KeepsNoChoiceTheDaemonDidNotTake(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	down := errors.New("down")
	daemon.fail = down

	_, err = s.SetEngine(t.Context(), mira.ID, "pi")

	assert.ErrorIs(t, err, down)
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "claude-code", all[0].Harness)
}

func TestSetEngine_RefusesWhatIsNoBotOrNoEngine(t *testing.T) {
	tests := []struct {
		name, id, harness string
		want              error
	}{
		{"the owner", participant.OwnerID, "codex", participant.ErrNotBot},
		{"no participant", "nobody", "codex", participant.ErrUnknown},
		{"no engine of the catalog", "mira", "gravity", engine.ErrUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			daemon := &bots{held: map[string]bool{}}
			s := serviceOver(t, daemon)
			_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
			require.NoError(t, err)

			_, err = s.SetEngine(t.Context(), tt.id, tt.harness)

			assert.ErrorIs(t, err, tt.want)
			assert.Empty(t, daemon.set)
		})
	}
}
