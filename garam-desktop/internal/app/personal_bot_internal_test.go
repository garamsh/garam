package app

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

func personalService(i *identity, bots ...place.Bot) *PersonalBotService {
	regs := registrationList{regs: []registeredbot.Registration{{Bot: "ann-local"}}}
	return &PersonalBotService{personal: personalBots{bots: localPlace(bots), registered: regs, account: i, log: slog.New(slog.DiscardHandler)}}
}

func TestPersonalBotService_DeclaresABotAsItIsMadeAndFollowsTheGRNGaramHoldsForItsName(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}}
	s := personalService(i, place.Bot{Name: "pat"}, place.Bot{Name: "new"})

	s.made(t.Context(), "new")
	s.made(t.Context(), "pat")

	assert.Equal(t, []string{"new"}, i.declared, "a name garam holds is not declared again: the bot takes its GRN")
	assert.Equal(t, "grn:root/iam/bot/p1", i.held["pat"])
}

func TestPersonalBotService_DeclaresNothingForABotThatIsAnOrganizationsOrApplied(t *testing.T) {
	i := &identity{held: map[string]string{}}
	s := personalService(i, place.Bot{Name: "ann-local"}, place.Bot{Name: "applied", Garam: &place.GaramBot{}}, place.Bot{Name: "mine"})

	s.made(t.Context(), "ann-local")
	s.made(t.Context(), "applied")
	s.made(t.Context(), "mine")

	assert.Equal(t, []string{"mine"}, i.declared, "the control: the personal one is declared")
}

func TestPersonalBotService_DeletesTheDeclarationOfABotDeletedAndNoOtherBots(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1", "kim": "grn:root/iam/bot/k1"}}
	s := personalService(i, place.Bot{Name: "pat"}, place.Bot{Name: "kim"})

	s.deleted(t.Context(), "pat")

	assert.Equal(t, []string{"grn:root/iam/bot/p1"}, i.removed)
	assert.Equal(t, map[string]string{"kim": "grn:root/iam/bot/k1"}, i.held, "the other bot is still declared")
}

func TestPersonalBotService_SwitchesABotOffAndOnAndReadsIt(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}}
	s := personalService(i, place.Bot{Name: "pat"})

	read, err := s.Switch(t.Context(), "pat")
	require.NoError(t, err)
	assert.Equal(t, PersonalBotSwitch{Declared: true, On: true}, read)

	off, err := s.SetOn(t.Context(), "pat", false)
	require.NoError(t, err)
	assert.Equal(t, PersonalBotSwitch{Declared: true, On: false}, off)
	read, err = s.Switch(t.Context(), "pat")
	require.NoError(t, err)
	assert.False(t, read.On, "garam keeps it off")

	on, err := s.SetOn(t.Context(), "pat", true)
	require.NoError(t, err)
	assert.True(t, on.On)
}

func TestPersonalBotService_DeclaresABotGaramHoldsNoneForBeforeSwitchingItAndRefusesAnotherOrganizations(t *testing.T) {
	i := &identity{held: map[string]string{}}
	s := personalService(i, place.Bot{Name: "late"}, place.Bot{Name: "ann-local"})

	read, err := s.Switch(t.Context(), "late")
	require.NoError(t, err)
	assert.Equal(t, PersonalBotSwitch{}, read, "not declared yet")

	off, err := s.SetOn(t.Context(), "late", false)
	require.NoError(t, err)
	assert.Equal(t, PersonalBotSwitch{Declared: true}, off)
	assert.Equal(t, []string{"late"}, i.declared)

	_, err = s.SetOn(t.Context(), "ann-local", false)
	assert.Error(t, err, "a registered bot is the organization's to switch")
	assert.Equal(t, []string{"late"}, i.declared)
}

func TestPersonalBotService_SwitchesNeitherOfTwoBotsHeldUnderOneName(t *testing.T) {
	i := &twin{identity: identity{held: map[string]string{}}}
	s := personalService(&i.identity, place.Bot{Name: "pat"})
	s.personal.account = i

	_, err := s.SetOn(t.Context(), "pat", false)

	assert.ErrorIs(t, err, errAmbiguous)
	assert.Empty(t, i.off)
	s.deleted(t.Context(), "pat")
	assert.Empty(t, i.removed, "neither is deleted with the one that was")
}

// twin is garam holding two bots called pat.
type twin struct{ identity }

func (twin) PersonalBots(context.Context) ([]account.PersonalBot, error) {
	return []account.PersonalBot{{Name: "pat", GRN: "grn:root/iam/bot/p1"}, {Name: "pat", GRN: "grn:root/iam/bot/p2"}}, nil
}
