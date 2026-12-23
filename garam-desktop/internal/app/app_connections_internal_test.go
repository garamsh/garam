package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// accountApps answers the mail connection's token and refuses any other
// with 403.
type accountApps struct{}

func (accountApps) ConnectionToken(_ context.Context, _ registeredbot.Acting, connection string) (account.ConnectionToken, error) {
	if connection != "mail" {
		return account.ConnectionToken{}, &account.TokenRefusal{Status: 403}
	}
	return account.ConnectionToken{AccessToken: "t", ExpiresAt: time.Unix(0, 0), Hosts: []string{"a.example"},
		HeaderName: "Authorization", HeaderScheme: "Bearer"}, nil
}

func (accountApps) AppConnections(context.Context, string) ([]account.AppConnection, error) {
	return []account.AppConnection{{Name: "mail", Bots: []string{"grn:acme/iam/bot/ann"}, Hosts: []string{"a.example"}}}, nil
}

func TestBrokerPlatform_CarriesTheTokenAndARefusalsStatusAcrossThePaths(t *testing.T) {
	p := brokerPlatform{account: accountApps{}}

	token, err := p.ConnectionToken(t.Context(), registeredbot.Acting{}, "mail")
	require.NoError(t, err)
	assert.Equal(t, tokenbroker.Token{AccessToken: "t", ExpiresAt: time.Unix(0, 0), Hosts: []string{"a.example"},
		Header: tokenbroker.Header{Name: "Authorization", Scheme: "Bearer"}}, token)
	_, err = p.ConnectionToken(t.Context(), registeredbot.Acting{}, "drive")
	refused, ok := errors.AsType[*tokenbroker.Refusal](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, 403, refused.Status, "the broker answers garam's refusal by its status")
	conns, err := p.Connections(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, []tokenbroker.Connection{{Name: "mail", Bots: []string{"grn:acme/iam/bot/ann"}, Hosts: []string{"a.example"}}}, conns)
}

// localPlace answers the bots of a place.
type localPlace []place.Bot

func (l localPlace) Bots(context.Context) ([]place.Bot, error) { return l, nil }

// registrationList answers List and no other call.
type registrationList struct {
	registeredbot.Service
	regs []registeredbot.Registration
}

func (r registrationList) List(context.Context) ([]registeredbot.Registration, error) {
	return r.regs, nil
}

// unreadNames is a hub whose participants are not read.
type unreadNames struct{}

func (unreadNames) List(context.Context) ([]participant.Participant, error) {
	return nil, errors.New("the database is locked")
}

// hubNames is the names the person gave the bots, by the ID of each.
type hubNames map[string]string

func (n hubNames) List(context.Context) ([]participant.Participant, error) {
	var all []participant.Participant
	for id, name := range n {
		all = append(all, participant.Participant{ID: id, Kind: participant.KindBot, Name: name})
	}
	return all, nil
}

// identity is garam's record of the personal bots, by name.
type identity struct {
	held     map[string]string
	declared []string
	// off holds the GRNs switched off and removed the GRNs deleted.
	off     map[string]bool
	removed []string
	// unnamed are the names whose record names no PC, as one of before.
	unnamed map[string]bool
	failOn  string
	// keeps is why garam deletes no record though it is reached.
	keeps error
	// second are the records garam holds beside held, and readsNoPC is a
	// garam that says whose PC no record is of.
	second    []account.PersonalBot
	readsNoPC bool
	// down is why garam is not reached or the person is signed out: every
	// call to garam answers it. serial gives each declaration a GRN of
	// its own, as garam does.
	down     error
	serial   int
	exchange func() (account.BotToken, error)
	// shown is the display name each record has, and typed the one each
	// declaration carried.
	shown map[string]string
	typed map[string]string
	// looks is the look each record has, the one its name picks where
	// it is absent, and drawn the one each declaration carried.
	looks map[string]account.Look
	drawn map[string]account.Look
}

func (i *identity) DeclarePersonalBot(_ context.Context, name string, shown account.Shown) (string, error) {
	if i.down != nil {
		return "", i.down
	}
	if name == i.failOn {
		return "", errors.New("garam.sh did not answer")
	}
	i.declared = append(i.declared, name)
	if i.typed == nil {
		i.typed, i.drawn = map[string]string{}, map[string]account.Look{}
	}
	i.typed[name], i.drawn[name] = shown.Typed, shown.Look
	delete(i.unnamed, name)
	if held, ok := i.held[name]; ok {
		return held, nil
	}
	i.held[name] = "grn:root/iam/bot/" + name
	if i.serial > 0 {
		i.serial++
		i.held[name] += "-" + strconv.Itoa(i.serial)
	}
	return i.held[name], nil
}

func (i *identity) PersonalBots(context.Context) ([]account.PersonalBot, error) {
	if i.down != nil {
		return nil, i.down
	}
	var bots []account.PersonalBot
	for _, name := range slices.Sorted(maps.Keys(i.held)) {
		b := account.PersonalBot{Name: name, GRN: i.held[name], Off: i.off[i.held[name]], PC: "this-pc", DisplayName: i.shown[name]}
		if i.unnamed[name] {
			b.PC = ""
		}
		if look, ok := i.looks[name]; ok {
			b.Look = look
		} else {
			b.Look = account.Look(participant.DrawnAs(name, ""))
		}
		bots = append(bots, b)
	}
	return bots, nil
}

func (i *identity) PersonalBotRecords(ctx context.Context) ([]account.PersonalBot, error) {
	bots, err := i.PersonalBots(ctx)
	return append(bots, i.second...), err
}

func (i *identity) ReadsNoPC() bool { return i.readsNoPC }

func (i *identity) DeletePersonalBot(_ context.Context, grn string) error {
	if err := cmp.Or(i.down, i.keeps); err != nil {
		return err
	}
	i.removed = append(i.removed, grn)
	i.second = slices.DeleteFunc(i.second, func(b account.PersonalBot) bool { return b.GRN == grn })
	for name, held := range i.held {
		if held == grn {
			delete(i.held, name)
		}
	}
	return nil
}

func (i *identity) SwitchPersonalBot(_ context.Context, grn string, on bool) (account.PersonalBot, error) {
	if i.off == nil {
		i.off = map[string]bool{}
	}
	i.off[grn] = !on
	for name, held := range i.held {
		if held == grn {
			return account.PersonalBot{Name: name, GRN: grn, Off: !on}, nil
		}
	}
	return account.PersonalBot{}, errors.New("garam holds no such bot")
}

func (i *identity) ExchangeForBot(context.Context, string, json.RawMessage, string, []string) (account.BotToken, error) {
	return i.exchange()
}

func personalOf(i *identity, bots ...place.Bot) personalBots {
	regs := registrationList{regs: []registeredbot.Registration{{Bot: "ann-local"}}}
	return personalBots{bots: localPlace(bots), typed: hubNames{}, sent: &sync.Map{}, registered: regs, account: i, log: slog.New(slog.DiscardHandler), removed: OpenPersonalRemovals("")}
}

func TestPersonalBots_ReadsTheBotsNoRegistrationOrGaramAppliedMadeAndDeclaresNothing(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}}
	p := personalOf(i, place.Bot{Name: "pat"}, place.Bot{Name: "ann-local"}, place.Bot{Name: "applied", Garam: &place.GaramBot{}},
		place.Bot{Name: "new"})

	got, err := p.PersonalBots(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []tokenbroker.PersonalBot{{Bot: "pat", GRN: "grn:root/iam/bot/p1"}}, got,
		"a registered bot, an applied one and one garam holds none for are no personal bot yet")
	assert.Empty(t, i.declared, "a read declares nothing")
}

func TestPersonalBots_DeclareHoldsEachOneGaramHoldsNoneForAndOneFailingLeavesTheOthers(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}, failOn: "bad"}
	p := personalOf(i, place.Bot{Name: "pat"}, place.Bot{Name: "bad"}, place.Bot{Name: "good"})

	err := p.Declare(t.Context())

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"bad"`)
	assert.Equal(t, []string{"good"}, i.declared, "pat is held already, bad failed and good is declared")
}

func TestPersonalBots_DeclareCarriesTheNameThePersonGaveEachBot(t *testing.T) {
	i := &identity{held: map[string]string{}}
	p := personalOf(i, place.Bot{Name: "bot"}, place.Bot{Name: "bot-2"})
	p.typed = hubNames{"bot-2": "검토 봇"}

	require.NoError(t, p.Declare(t.Context()))

	assert.Equal(t, map[string]string{"bot": "", "bot-2": "검토 봇"}, i.typed)
}

func TestPersonalBots_DeclareAgainARecordThatDoesNotShowTheTypedName(t *testing.T) {
	i := &identity{
		held:  map[string]string{"bot": "grn:root/iam/bot/bot", "bot-2": "grn:root/iam/bot/bot-2"},
		shown: map[string]string{"bot-2": "검토 봇"},
	}
	p := personalOf(i, place.Bot{Name: "bot"}, place.Bot{Name: "bot-2"})
	p.typed = hubNames{"bot": "  배포 봇 ", "bot-2": "검토 봇"}

	require.NoError(t, p.Declare(t.Context()))

	assert.Equal(t, []string{"bot"}, i.declared, "a record that shows the name is not sent again")

	// The record still shows none, as at a garam that keeps no name.
	require.NoError(t, p.Declare(t.Context()))
	assert.Equal(t, []string{"bot"}, i.declared, "a name is sent once")
}

func TestPersonalBots_DeclareSendsAgainANameThatDidNotArrive(t *testing.T) {
	i := &identity{held: map[string]string{"bot": "grn:root/iam/bot/bot"}, failOn: "bot"}
	p := personalOf(i, place.Bot{Name: "bot"})
	p.typed = hubNames{"bot": "검토 봇"}
	require.Error(t, p.Declare(t.Context()))
	i.failOn = ""

	require.NoError(t, p.Declare(t.Context()))

	assert.Equal(t, []string{"bot"}, i.declared)
}

// daemonBots is a daemon that takes every Bot.
type daemonBots struct{ participant.Bots }

func (daemonBots) Declare(context.Context, participant.Declaration) error { return nil }

func TestCreateBot_DeclaresTheNewBotWithTheNameThePersonTyped(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })
	hub := participant.NewService(participantsqlite.New(db), daemonBots{})
	i := &identity{held: map[string]string{}}
	personal := NewPersonalBotService(localPlace([]place.Bot{{Name: "bot"}}), hub, registrationList{}, i, nil)

	made, err := NewParticipantService(hub, personal).CreateBot(t.Context(), participant.NewBot{Name: "검토 봇"})

	require.NoError(t, err)
	assert.Equal(t, "bot", made.ID)
	assert.Equal(t, map[string]string{"bot": "검토 봇"}, i.typed)
}

func TestPersonalBots_DeclareAgainARecordThatDoesNotShowTheLook(t *testing.T) {
	i := &identity{
		held:  map[string]string{"bot": "grn:root/iam/bot/bot", "bot-2": "grn:root/iam/bot/bot-2"},
		looks: map[string]account.Look{"bot": {}},
	}
	p := personalOf(i, place.Bot{Name: "bot"}, place.Bot{Name: "bot-2"})

	require.NoError(t, p.Declare(t.Context()))

	assert.Equal(t, []string{"bot"}, i.declared, "a record that shows the look is not sent again")
	assert.Equal(t, account.Look(participant.DrawnAs("bot", "")), i.drawn["bot"], "a bot nobody decorated is sent as it is drawn here")

	// The record still shows none, as at a garam that keeps no look.
	require.NoError(t, p.Declare(t.Context()))
	assert.Equal(t, []string{"bot"}, i.declared, "a look is sent once")
}

func TestSetLook_HasGaramHoldTheNewLookBesideTheName(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })
	hub := participant.NewService(participantsqlite.New(db), daemonBots{})
	i := &identity{held: map[string]string{}}
	participants := NewParticipantService(hub, NewPersonalBotService(localPlace([]place.Bot{{Name: "bot"}}), hub, registrationList{}, i, nil))
	_, err = participants.CreateBot(t.Context(), participant.NewBot{Name: "검토 봇"})
	require.NoError(t, err)

	require.NoError(t, participants.SetLook(t.Context(), "bot", `{"color":"rose","head":null,"face":"glasses","tool":null}`))
	assert.Equal(t, account.Look{Color: "rose", Face: "glasses"}, i.drawn["bot"])
	assert.Equal(t, "검토 봇", i.typed["bot"], "the name stays")

	i.down = errors.New("garam.sh did not answer")
	require.NoError(t, participants.SetLook(t.Context(), "bot", ""), "the look is kept here all the same")
	i.down = nil
	require.Error(t, participants.SetLook(t.Context(), "nobody", ""))
	assert.Len(t, i.declared, 2, "a look that was not kept is not sent")
}

func TestSetLook_SendsNoLookOfARegisteredBot(t *testing.T) {
	i := &identity{held: map[string]string{}}
	personal := &PersonalBotService{personal: personalOf(i, place.Bot{Name: "ann-local"}), removed: OpenPersonalRemovals("")}

	personal.redrawn(t.Context(), "ann-local")

	assert.Empty(t, i.declared)
}

func TestRetry_GivesTheTypedNameToABotDeclaredBefore(t *testing.T) {
	i := &identity{held: map[string]string{"bot": "grn:root/iam/bot/bot"}}
	personal := NewPersonalBotService(localPlace([]place.Bot{{Name: "bot"}}), hubNames{"bot": "검토 봇"}, registrationList{}, i, nil)

	personal.Retry(t.Context())

	assert.Equal(t, map[string]string{"bot": "검토 봇"}, i.typed)
}

func TestPersonalBots_DeclareNothingWhereTheNamesAreNotRead(t *testing.T) {
	i := &identity{held: map[string]string{}}
	p := personalOf(i, place.Bot{Name: "bot"})
	p.typed = unreadNames{}

	require.Error(t, p.Declare(t.Context()))

	assert.Empty(t, i.declared, "a declaration without the name would remove the one garam holds")
}

func TestPersonalBots_DeclareNamesThisPCOnARecordThatNamesNoneAndLeavesTheOthers(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1", "kim": "grn:root/iam/bot/k1"}, unnamed: map[string]bool{"pat": true}}
	p := personalOf(i, place.Bot{Name: "pat"}, place.Bot{Name: "kim"})

	require.NoError(t, p.Declare(t.Context()))
	require.NoError(t, p.Declare(t.Context()))

	assert.Equal(t, []string{"pat"}, i.declared, "once, and never the one that names this PC")
	assert.Equal(t, "grn:root/iam/bot/p1", i.held["pat"], "the bot keeps its GRN")
}

func TestPersonalBots_DeclareAsksAGaramThatReadsNoPCForNoBotItHolds(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1"}, unnamed: map[string]bool{"pat": true}, readsNoPC: true}
	p := personalOf(i, place.Bot{Name: "pat"}, place.Bot{Name: "new"})

	require.NoError(t, p.Declare(t.Context()))

	assert.Equal(t, []string{"new"}, i.declared, "the one it holds none for alone")
}

func TestPersonalBots_LeavesOutTwoBotsOfOneGRNAndKeepsTheOthersApart(t *testing.T) {
	i := &identity{held: map[string]string{"pat": "grn:root/iam/bot/p1", "quin": "grn:root/iam/bot/p1", "rae": "grn:root/iam/bot/p3"}}
	var logs strings.Builder
	p := personalOf(i, place.Bot{Name: "pat"}, place.Bot{Name: "quin"}, place.Bot{Name: "rae"})
	p.log = slog.New(slog.NewTextHandler(&logs, nil))

	got, err := p.PersonalBots(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []tokenbroker.PersonalBot{{Bot: "rae", GRN: "grn:root/iam/bot/p3"}}, got)
	assert.Contains(t, logs.String(), "same GRN")
}

func TestDelegation_CarriesTheTokenAndGaramsRefusalWithItsStatusAndCode(t *testing.T) {
	i := &identity{}
	d := delegation{account: i}

	i.exchange = func() (account.BotToken, error) {
		return account.BotToken{AccessToken: "t", TokenType: "DPoP", ExpiresIn: time.Minute}, nil
	}
	got, err := d.Exchange(t.Context(), "grn:root/iam/bot/p1", json.RawMessage(`{}`), "codehub", []string{"a"})
	require.NoError(t, err)
	assert.Equal(t, tokenbroker.Delegated{AccessToken: "t", TokenType: "DPoP", ExpiresIn: time.Minute}, got)

	i.exchange = func() (account.BotToken, error) {
		return account.BotToken{}, &account.ExchangeRefusal{Status: 403, Code: "access_denied"}
	}
	_, err = d.Exchange(t.Context(), "grn:root/iam/bot/p1", json.RawMessage(`{}`), "codehub", []string{"a"})
	refused, ok := errors.AsType[*tokenbroker.Refusal](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, &tokenbroker.Refusal{Status: 403, Code: "access_denied"}, refused)

	failure := errors.New("no network")
	i.exchange = func() (account.BotToken, error) { return account.BotToken{}, failure }
	_, err = d.Exchange(t.Context(), "grn:root/iam/bot/p1", json.RawMessage(`{}`), "codehub", []string{"a"})
	require.ErrorIs(t, err, failure)
	_, isRefusal := errors.AsType[*tokenbroker.Refusal](err)
	assert.False(t, isRefusal, "an error that is no refusal stays one")
}
