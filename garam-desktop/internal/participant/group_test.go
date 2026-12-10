package participant_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func TestCreateGroup_ResolvesToItsLead(t *testing.T) {
	s := serviceOver(t, &bots{held: map[string]bool{}})
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)

	g, err := s.CreateGroup(t.Context(), participant.NewGroup{
		Name: "Mira", Lead: mira.ID, Members: []string{participant.OwnerID, mira.ID},
	})
	require.NoError(t, err)
	assert.Equal(t, participant.Group{
		ID: "mira-2", Name: "Mira", Lead: "mira", Members: []string{"mira", "owner"},
	}, g)
	assert.Equal(t, "grn:local/iam/group/mira-2", g.GRN().String())

	lead, err := s.Resolve(t.Context(), g.ID)
	require.NoError(t, err)
	assert.Equal(t, mira, lead)
	leads, err := s.Leads(t.Context(), mira.ID, participant.OwnerID)
	require.NoError(t, err)
	assert.True(t, leads)
	leads, err = s.Leads(t.Context(), participant.OwnerID, mira.ID)
	require.NoError(t, err)
	assert.False(t, leads)
}

func TestCreateBot_TakesNoGroupsIdentifier(t *testing.T) {
	s := serviceOver(t, &bots{held: map[string]bool{}})
	_, err := s.CreateGroup(t.Context(), participant.NewGroup{Name: "Crew", Lead: participant.OwnerID})
	require.NoError(t, err)

	bot, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Crew"})
	require.NoError(t, err)
	assert.Equal(t, "crew-2", bot.ID)
}

func TestCreateGroup_TakesOnlyParticipants(t *testing.T) {
	s := serviceOver(t, &bots{held: map[string]bool{}})

	_, err := s.CreateGroup(t.Context(), participant.NewGroup{Name: " ", Lead: participant.OwnerID})
	require.ErrorIs(t, err, participant.ErrNoGroupName)
	_, err = s.CreateGroup(t.Context(), participant.NewGroup{Name: "Crew"})
	require.ErrorIs(t, err, participant.ErrUnknown)
	_, err = s.CreateGroup(t.Context(), participant.NewGroup{
		Name: "Crew", Lead: participant.OwnerID, Members: []string{"nobody"},
	})
	require.ErrorIs(t, err, participant.ErrUnknown)
}
