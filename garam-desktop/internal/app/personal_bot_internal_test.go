package app

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

func personalService(i *identity, bots ...place.Bot) *PersonalBotService {
	return personalServiceOver(i, localPlace(bots), OpenPersonalRemovals(""))
}

func personalServiceOver(i *identity, local localBots, removed *PersonalRemovals) *PersonalBotService {
	regs := registrationList{regs: []registeredbot.Registration{{Bot: "ann-local"}}}
	return personalServiceFor(personalBots{bots: local, typed: hubNames{}, registered: regs, account: i, log: slog.New(slog.DiscardHandler), removed: removed})
}

// madeLocal is a place whose bots come and go.
type madeLocal struct {
	mu   sync.Mutex
	bots []place.Bot
}

func (m *madeLocal) Bots(context.Context) ([]place.Bot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.bots), nil
}

func (m *madeLocal) make(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bots = append(m.bots, place.Bot{Name: name})
}

func (m *madeLocal) remove(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bots = slices.DeleteFunc(m.bots, func(b place.Bot) bool { return b.Name == name })
}

func TestPersonalBotService_DeclaresABotAsItIsMade(t *testing.T) {
	i := &identity{held: map[string]string{}}
	s := personalService(i, place.Bot{Name: "new"})

	s.made(t.Context(), "new")

	assert.Equal(t, []string{"new"}, i.declared)
	assert.Equal(t, "grn:root/iam/bot/new", i.held["new"])
}

func TestPersonalBotService_DeletesARecordGaramHoldsOfTheNameBeforeDeclaringAgainForTheNewBot(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}, serial: 1}
	s := personalService(i, place.Bot{Name: "pat"})

	s.made(t.Context(), "pat")

	assert.Equal(t, []string{"grn:root/iam/bot/p1"}, i.removed, "the old record goes first, with its grants")
	assert.Equal(t, []string{"pat"}, i.declared)
	assert.Equal(t, "grn:root/iam/bot/pat-2", i.held["pat"], "the new bot has a GRN of its own")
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

func TestPersonalBotService_DeletesEveryRecordOfTheNameThatIsThisPCsOrNobodysWithTheBot(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}, serial: 1,
		second: []account.PersonalBot{{Name: "pat", GRN: "grn:root/iam/bot/p2"}, {Name: "kim", GRN: "grn:root/iam/bot/k1"}}}
	s := personalService(i, place.Bot{Name: "pat"})

	s.made(t.Context(), "pat")

	assert.Equal(t, []string{"grn:root/iam/bot/p1", "grn:root/iam/bot/p2"}, i.removed, "neither is left for the new bot to be given")
	assert.Equal(t, "grn:root/iam/bot/pat-2", i.held["pat"])
	assert.Empty(t, s.removed.names())
}

func TestPersonalBotService_DeletesNoneOfSeveralWhereGaramDoesNotSayWhichPCEachIsOf(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1", "kim": "grn:root/iam/bot/k1"}, readsNoPC: true,
		second: []account.PersonalBot{{Name: "pat", GRN: "grn:root/iam/bot/p2"}}}
	s := personalService(i)

	s.deleted(t.Context(), "pat")
	s.deleted(t.Context(), "kim")

	assert.Equal(t, []string{"grn:root/iam/bot/k1"}, i.removed, "one of the two may be another PC's bot, and kim's is the only one")
	assert.Equal(t, []string{"pat"}, s.removed.names())

	i.readsNoPC = false
	s.Retry(t.Context())
	assert.Equal(t, []string{"grn:root/iam/bot/k1", "grn:root/iam/bot/p1", "grn:root/iam/bot/p2"}, i.removed)
	assert.Empty(t, s.removed.names())
}

func TestPersonalBotService_DeclaresNoNewBotWhileTheRecordOfTheOldOneOfTheNameIsKept(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}, serial: 1, keeps: errors.New("garam.sh did not answer")}
	s := personalService(i, place.Bot{Name: "pat"}, place.Bot{Name: "kim"})

	s.made(t.Context(), "pat")
	s.Retry(t.Context())
	require.NoError(t, s.personal.Declare(t.Context()))

	assert.Equal(t, []string{"kim"}, i.declared, "declared, pat would be given the old bot's GRN and its grants")
	i.keeps = nil
	s.Retry(t.Context())
	assert.Equal(t, []string{"grn:root/iam/bot/p1"}, i.removed)
	assert.Equal(t, "grn:root/iam/bot/pat-3", i.held["pat"])
}

func TestPersonalBotService_KeepsADeletionMadeSignedOutAndDeletesItAtTheNextSignInBeforeTheNewBotOfTheNameIsDeclared(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}, serial: 1, down: errorx.New(errorx.KindUnauthenticated, "signed out")}
	local := &madeLocal{bots: []place.Bot{{Name: "pat"}}}
	removed := OpenPersonalRemovals(filepath.Join(t.TempDir(), "removals.json"))
	s := personalServiceOver(i, local, removed)

	local.remove("pat")
	s.deleted(t.Context(), "pat")
	local.make("pat")
	s.made(t.Context(), "pat")

	assert.Empty(t, i.removed, "garam was not reached")
	assert.Empty(t, i.declared, "the new bot is not declared over the old record")
	trouble, err := s.Trouble(t.Context())
	require.NoError(t, err)
	assert.Equal(t, PersonalBotTrouble{Undeclared: []string{}, Undeleted: []string{}}, trouble, "signed out knows nothing of garam; the live name is not told as a gone bot")
	bound, err := personalBots{bots: local, typed: hubNames{}, registered: registrationList{}, account: i, log: slog.New(slog.DiscardHandler), removed: removed}.PersonalBots(t.Context())
	assert.Error(t, err)
	assert.Empty(t, bound)

	i.down = nil
	assert.Equal(t, []string{"pat"}, OpenPersonalRemovals(removedPath(removed)).names(), "a restart keeps the list")
	s.Retry(t.Context())

	assert.Equal(t, []string{"grn:root/iam/bot/p1"}, i.removed)
	assert.Equal(t, []string{"pat"}, i.declared)
	assert.Equal(t, "grn:root/iam/bot/pat-2", i.held["pat"], "the new bot got a GRN of its own, not the old one")
	assert.Empty(t, removed.names())
}

func removedPath(r *PersonalRemovals) string { return r.path }

func TestPersonalBotService_DeclaresEveryBotAgainAfterASignInSoTheRecordTakesTheSessionsName(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}}
	s := personalService(i, place.Bot{Name: "pat"}, place.Bot{Name: "ann-local"})

	s.Retry(t.Context())

	assert.Equal(t, []string{"pat"}, i.declared, "a registered bot is the organization's")
	assert.Equal(t, "grn:root/iam/bot/p1", i.held["pat"])
}

func TestPersonalBotService_ShowsADeletionThatFailedAndTheBotsNotDeclared(t *testing.T) {
	i := &identity{held: map[string]string{"gone": "grn:root/iam/bot/g1"}}
	local := &madeLocal{bots: []place.Bot{{Name: "late"}}}
	s := personalServiceOver(i, local, OpenPersonalRemovals(""))
	i.down = errors.New("garam.sh did not answer")

	s.deleted(t.Context(), "gone")
	i.down = nil
	i.failOn = "late"
	s.Retry(t.Context())

	trouble, err := s.Trouble(t.Context())
	require.NoError(t, err)
	assert.Empty(t, trouble.Undeleted, "the retry deleted it")
	assert.Equal(t, []string{"late"}, trouble.Undeclared, "garam did not take the declaration")

	i.down = errors.New("garam.sh did not answer")
	s.deleted(t.Context(), "gone")
	trouble, err = s.Trouble(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"gone"}, trouble.Undeleted)
}

func TestPersonalBotService_DeletesNoRecordAnotherLocalBotHoldsTheGRNOf(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1", "kim": "grn:root/iam/bot/p1"}}
	s := personalService(i, place.Bot{Name: "kim"})

	s.deleted(t.Context(), "pat")

	assert.Empty(t, i.removed, "kim holds the GRN too")
	assert.Equal(t, "grn:root/iam/bot/p1", i.held["kim"])
	assert.Empty(t, s.removed.names(), "the name is off the list; nothing is left to delete for it")
}

func TestPersonalBotService_DeclaresTwoBotsMadeAtOnceEachWithAGRNOfItsOwn(t *testing.T) {
	i := &identity{held: map[string]string{"a": "grn:root/iam/bot/old-a", "b": "grn:root/iam/bot/old-b"}, serial: 1}
	local := &madeLocal{bots: []place.Bot{{Name: "a"}, {Name: "b"}}}
	s := personalServiceOver(i, local, OpenPersonalRemovals(""))

	var wg sync.WaitGroup
	for _, name := range []string{"a", "b"} {
		wg.Go(func() { s.made(t.Context(), name) })
	}
	wg.Wait()

	assert.ElementsMatch(t, []string{"a", "b"}, i.declared)
	assert.NotEqual(t, i.held["a"], i.held["b"])
	assert.ElementsMatch(t, []string{"grn:root/iam/bot/old-a", "grn:root/iam/bot/old-b"}, i.removed, "each new bot's old record went, and only that")
}

func TestPersonalBotService_SwitchesOnlyAPersonalBotOfThisPC(t *testing.T) {
	i := &identity{held: map[string]string{"far": "grn:root/iam/bot/f1", "pat": "grn:root/iam/bot/p1"}}
	s := personalService(i, place.Bot{Name: "pat"})

	_, err := s.Switch(t.Context(), "far")
	assert.Error(t, err)
	_, err = s.SetOn(t.Context(), "far", false)
	assert.Error(t, err)
	assert.Empty(t, i.off, "a bot of another PC is not switched from here")
}

// The person's account was deleted, which ended the session, and they
// signed in with another (ADR-0420).
func TestPersonalBotService_KeepsTheBotsOfThisPCAndDeclaresThemAnewUnderAnotherAccount(t *testing.T) {
	was := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}}
	bots := []place.Bot{{Name: "pat"}, {Name: "ann-local"}}
	removed := OpenPersonalRemovals(filepath.Join(t.TempDir(), "removals.json"))
	s := personalServiceOver(was, localPlace(bots), removed)
	s.Retry(t.Context())
	require.Equal(t, []string{"pat"}, was.declared)

	was.down = errorx.New(errorx.KindUnauthenticated, "signed out")
	s.Retry(t.Context())
	assert.Empty(t, removed.names(), "an ended session deletes no bot")

	now := &identity{held: map[string]string{}, serial: 1}
	s = personalServiceOver(now, localPlace(bots), removed)
	s.Retry(t.Context())

	assert.Equal(t, []string{"pat"}, now.declared)
	bound, err := s.personal.PersonalBots(t.Context())
	require.NoError(t, err)
	require.Len(t, bound, 1)
	assert.Equal(t, "grn:root/iam/bot/pat-2", bound[0].GRN, "the bot has a GRN of the new account, and not the old one")
	assert.Empty(t, now.removed)
}

func TestPersonalBotService_HasNoSwitchToShowWithNobodySignedIn(t *testing.T) {
	i := &identity{held: map[string]string{}, down: errorx.New(errorx.KindUnauthenticated, "signed out")}
	s := personalService(i, place.Bot{Name: "pat"})

	read, err := s.Switch(t.Context(), "pat")
	require.NoError(t, err)
	assert.Equal(t, PersonalBotSwitch{SignedOut: true}, read)
}
