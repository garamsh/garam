package participant_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func TestSetLook_ReplacesTheLookABotWasMadeWith(t *testing.T) {
	s := serviceOver(t, &bots{held: map[string]bool{}})
	made, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", Look: `{"color":"teal"}`})
	require.NoError(t, err)
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, `{"color":"teal"}`, all[0].Look)

	require.NoError(t, s.SetLook(t.Context(), made.ID, `{"color":"rose"}`))

	kept, err := s.Resolve(t.Context(), made.ID)
	require.NoError(t, err)
	assert.Equal(t, `{"color":"rose"}`, kept.Look)
}

func TestSetLook_Refuses(t *testing.T) {
	s := serviceOver(t, &bots{held: map[string]bool{}})
	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	long := strings.Repeat("a", participant.LookMax+1)

	assert.ErrorIs(t, s.SetLook(t.Context(), "mira", long), participant.ErrLongLook)
	assert.ErrorIs(t, s.SetLook(t.Context(), "nobody", ""), participant.ErrUnknown)
	assert.ErrorIs(t, s.SetLook(t.Context(), participant.OwnerID, ""), participant.ErrNotBot)
}

func TestCreateBot_RefusesALookTooLong(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)

	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", Look: strings.Repeat("a", participant.LookMax+1)})

	assert.ErrorIs(t, err, participant.ErrLongLook)
	assert.Empty(t, daemon.declared)
}
