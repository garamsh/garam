package participant_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func TestWorkspaceDefault_IsTheHostSandboxUntilItIsSet(t *testing.T) {
	s := serviceOver(t, &bots{held: map[string]bool{}})

	got, err := s.WorkspaceDefault(t.Context())

	require.NoError(t, err)
	assert.Equal(t, participant.KindHostSandbox, got)
}

func TestSetWorkspaceDefault_MovesTheBotsThatFollowItAndNotThoseThatChose(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	_, err = s.CreateBot(t.Context(), participant.NewBot{Name: "Kai"})
	require.NoError(t, err)
	_, err = s.CreateBot(t.Context(), participant.NewBot{Name: "Zed", WorkspaceKind: participant.KindHostSandbox})
	require.NoError(t, err)

	preview, err := s.PreviewWorkspaceDefault(t.Context(), participant.KindContainer)
	require.NoError(t, err)
	assert.Equal(t, participant.DefaultChange{Kind: participant.KindContainer, Restarts: []string{"kai", "mira"}}, preview)
	assert.Empty(t, daemon.moved, "a preview moves nothing")
	kept, err := s.WorkspaceDefault(t.Context())
	require.NoError(t, err)
	assert.Equal(t, participant.KindHostSandbox, kept, "a preview keeps nothing")

	change, err := s.SetWorkspaceDefault(t.Context(), participant.KindContainer)

	require.NoError(t, err)
	assert.Equal(t, preview, change)
	assert.ElementsMatch(t, []kindSet{{"kai", participant.KindContainer}, {"mira", participant.KindContainer}}, daemon.moved)
	now, err := s.WorkspaceDefault(t.Context())
	require.NoError(t, err)
	assert.Equal(t, participant.KindContainer, now)
}

func TestSetWorkspaceDefault_RefusesAKindThisPCCannotRunAndChangesNothing(t *testing.T) {
	daemon := &bots{held: map[string]bool{}, unready: map[participant.WorkspaceKind]bool{participant.KindContainer: true}}
	s := serviceOver(t, daemon)
	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)

	_, err = s.SetWorkspaceDefault(t.Context(), participant.KindContainer)
	require.ErrorIs(t, err, participant.ErrKindNotReady)
	_, err = s.SetWorkspaceDefault(t.Context(), "bare-metal")
	require.ErrorIs(t, err, participant.ErrNoKind)
	_, err = s.PreviewWorkspaceDefault(t.Context(), "bare-metal")
	require.ErrorIs(t, err, participant.ErrNoKind)

	assert.Empty(t, daemon.moved)
	now, err := s.WorkspaceDefault(t.Context())
	require.NoError(t, err)
	assert.Equal(t, participant.KindHostSandbox, now)
}

func TestSetWorkspaceDefault_KeepsTheDefaultWhereABotFailsAndAskingAgainMovesIt(t *testing.T) {
	down := errors.New("down")
	daemon := &bots{held: map[string]bool{}, failed: map[string]error{"kai": down}}
	s := serviceOver(t, daemon)
	_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	_, err = s.CreateBot(t.Context(), participant.NewBot{Name: "Kai"})
	require.NoError(t, err)

	_, err = s.SetWorkspaceDefault(t.Context(), participant.KindContainer)

	require.ErrorIs(t, err, down)
	assert.Contains(t, err.Error(), "kai")
	now, err := s.WorkspaceDefault(t.Context())
	require.NoError(t, err)
	assert.Equal(t, participant.KindContainer, now)
	delete(daemon.failed, "kai")

	_, err = s.SetWorkspaceDefault(t.Context(), participant.KindContainer)

	require.NoError(t, err)
	assert.Contains(t, daemon.moved, kindSet{"kai", participant.KindContainer})
}

func TestSetWorkspaceKind_ChoosesAKindAndClearsItToFollowTheDefault(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	_, err = s.SetWorkspaceDefault(t.Context(), participant.KindContainer)
	require.NoError(t, err)
	daemon.moved = nil

	chosen, err := s.SetWorkspaceKind(t.Context(), mira.ID, participant.KindHostSandbox)
	require.NoError(t, err)
	assert.Equal(t, participant.KindHostSandbox, chosen.WorkspaceKind)
	cleared, err := s.SetWorkspaceKind(t.Context(), mira.ID, "")
	require.NoError(t, err)
	assert.Equal(t, participant.WorkspaceKind(""), cleared.WorkspaceKind)

	assert.Equal(t, []kindSet{{"mira", participant.KindHostSandbox}, {"mira", participant.KindContainer}}, daemon.moved,
		"clearing it moves the bot to the default")
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, participant.WorkspaceKind(""), all[0].WorkspaceKind)
}

func TestSetWorkspaceKind_RefusesWhatThePCCannotRunAPersonAndAnUnknownBot(t *testing.T) {
	daemon := &bots{held: map[string]bool{}, unready: map[participant.WorkspaceKind]bool{participant.KindContainer: true}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)

	_, err = s.SetWorkspaceKind(t.Context(), mira.ID, participant.KindContainer)
	require.ErrorIs(t, err, participant.ErrKindNotReady)
	_, err = s.SetWorkspaceKind(t.Context(), mira.ID, "bare-metal")
	require.ErrorIs(t, err, participant.ErrNoKind)
	_, err = s.SetWorkspaceKind(t.Context(), participant.OwnerID, participant.KindHostSandbox)
	require.ErrorIs(t, err, participant.ErrNotBot)
	_, err = s.SetWorkspaceKind(t.Context(), "nobody", participant.KindHostSandbox)
	require.ErrorIs(t, err, participant.ErrUnknown)

	assert.Empty(t, daemon.moved)
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, participant.WorkspaceKind(""), all[0].WorkspaceKind)
}

func TestSetWorkspaceKind_KeepsNoChoiceTheDaemonDidNotTake(t *testing.T) {
	down := errors.New("down")
	daemon := &bots{held: map[string]bool{}, failed: map[string]error{"mira": down}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)

	_, err = s.SetWorkspaceKind(t.Context(), mira.ID, participant.KindContainer)

	require.ErrorIs(t, err, down)
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, participant.WorkspaceKind(""), all[0].WorkspaceKind)
}

func TestCreateBot_DeclaresTheKindItAsksForOrTheDefaultsAndRefusesOneThePCCannotRun(t *testing.T) {
	daemon := &bots{held: map[string]bool{}, unready: map[participant.WorkspaceKind]bool{}}
	s := serviceOver(t, daemon)
	_, err := s.SetWorkspaceDefault(t.Context(), participant.KindContainer)
	require.NoError(t, err)

	own, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", WorkspaceKind: participant.KindHostSandbox})
	require.NoError(t, err)
	following, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Kai"})
	require.NoError(t, err)
	daemon.unready[participant.KindContainer] = true
	_, err = s.CreateBot(t.Context(), participant.NewBot{Name: "Zed", WorkspaceKind: participant.KindContainer})

	require.ErrorIs(t, err, participant.ErrKindNotReady)
	assert.Equal(t, participant.KindHostSandbox, own.WorkspaceKind)
	assert.Equal(t, participant.WorkspaceKind(""), following.WorkspaceKind, "a bot that names none follows the default")
	require.Len(t, daemon.declared, 2, "the bot the PC cannot run was not declared")
	assert.Equal(t, participant.KindHostSandbox, daemon.declared[0].Kind)
	assert.Equal(t, participant.KindContainer, daemon.declared[1].Kind)
	all, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, all, 3, "no participant is left for it")
}
