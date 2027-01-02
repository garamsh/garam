package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
)

// noRegistrations is the registered bots of a PC with none.
type noRegistrations struct{ registeredbot.Service }

func (noRegistrations) List(context.Context) ([]registeredbot.Registration, error) { return nil, nil }

// noNames is a hub that keeps no name of a bot.
type noNames struct{}

func (noNames) List(context.Context) ([]participant.Participant, error) { return nil, nil }

// garamBots is garam's record of the person's personal bots.
type garamBots struct {
	otherPCs []account.PersonalBot
	held     map[string]string
	// down is why garam is not reached; every call answers it.
	down   error
	serial int
	// unplaced are the names whose record names no PC.
	unplaced map[string]bool
}

func (g *garamBots) DeclarePersonalBot(_ context.Context, name string, _ account.Shown) (string, error) {
	if g.down != nil {
		return "", g.down
	}
	if held, ok := g.held[name]; ok {
		return held, nil
	}
	g.serial++
	g.held[name] = fmt.Sprintf("grn:root/iam/bot/%s-%d", name, g.serial)
	return g.held[name], nil
}

func (g *garamBots) PersonalBots(context.Context) ([]account.PersonalBot, error) {
	if g.down != nil {
		return nil, g.down
	}
	var bots []account.PersonalBot
	for name, grn := range g.held {
		pc := "this-pc"
		if g.unplaced[name] {
			pc = ""
		}
		bots = append(bots, account.PersonalBot{Name: name, GRN: grn, PC: pc})
	}
	return bots, nil
}

func (g *garamBots) PersonalBotRecords(ctx context.Context) ([]account.PersonalBot, error) {
	return g.PersonalBots(ctx)
}

func (g *garamBots) OtherPCBots(context.Context) ([]account.PersonalBot, error) {
	return g.otherPCs, g.down
}

func (g *garamBots) DeleteOtherPCBot(context.Context, string) error { return g.down }

func (g *garamBots) ReadsNoPC() bool { return false }

func (g *garamBots) DeletePersonalBot(_ context.Context, grn string) error {
	if g.down != nil {
		return g.down
	}
	for name, held := range g.held {
		if held == grn {
			delete(g.held, name)
		}
	}
	return nil
}

func (g *garamBots) SwitchPersonalBot(context.Context, string, bool) (account.PersonalBot, error) {
	return account.PersonalBot{}, errors.New("not asked")
}

func (g *garamBots) ExchangeForBot(context.Context, string, json.RawMessage, string, []string) (account.BotToken, error) {
	return account.BotToken{}, errors.New("not asked")
}

func TestBotForms_DeclareTheBotToGaramAsItIsMadeAndDeleteTheDeclarationWithIt(t *testing.T) {
	serveReference(t)
	garam := &garamBots{held: map[string]string{}}
	var gone []string
	service := app.NewPlaceService(place.New(nil), app.NewPersonalBotService(place.New(nil), noNames{}, noRegistrations{}, garam, nil,
		func(bot string) { gone = append(gone, bot) }), nil, nil)
	form := place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}

	require.NoError(t, service.CreateBot(t.Context(), "mira", form))
	assert.Equal(t, map[string]string{"mira": "grn:root/iam/bot/mira-1"}, garam.held, "garam holds the bot it was made")
	require.ErrorIs(t, service.CreateBot(t.Context(), "mira", form), place.ErrExists)
	assert.Len(t, garam.held, 1, "a bot that was refused is declared no second time")

	deleted, err := service.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{})

	require.NoError(t, err)
	assert.True(t, deleted.Deleted)
	assert.Empty(t, garam.held, "garam holds nothing of the deleted bot")
	assert.Equal(t, []string{"mira"}, gone, "what goes on for the bot is told by its name")
}

func TestSignOut_DropsTheDecisionsAndUnbindsTheBots(t *testing.T) {
	decisions := &forgetting{}
	client := account.New(session.New(account.App, "http://127.0.0.1:1", t.TempDir()+"/session.json", nil))
	gate := app.NewNotifyGate(nil, nil)

	var unbound int
	answer, err := app.NewAccountServiceWith(client, gate, nil, decisions,
		app.AccountHooks{Unbind: func(context.Context) error { unbound++; return nil }}).SignOut(t.Context())

	require.NoError(t, err)
	assert.Equal(t, 1, unbound, "what the broker bound for the bots is dropped")
	assert.True(t, answer.Revoked, "no session is left for garam to end")
	assert.Equal(t, []string{""}, decisions.forgot)
	assert.False(t, client.SignedIn(t.Context()))
}

func TestBotForms_ADeleteWhileSignedOutIsKeptAndANewBotOfTheNameGetsAGRNOfItsOwn(t *testing.T) {
	serveReference(t)
	garam := &garamBots{held: map[string]string{}}
	removals := app.OpenPersonalRemovals(filepath.Join(t.TempDir(), "removals.json"))
	personal := app.NewPersonalBotService(place.New(nil), noNames{}, noRegistrations{}, garam, removals)
	service := app.NewPlaceService(place.New(nil), personal, nil, nil)
	form := place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}
	require.NoError(t, service.CreateBot(t.Context(), "mira", form))
	first := garam.held["mira"]

	garam.down = errorx.New(errorx.KindUnavailable, "garam.sh did not answer")
	deleted, err := service.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{})
	require.NoError(t, err)
	assert.True(t, deleted.Deleted, "the bot is deleted here whatever garam answers")
	trouble, err := personal.Trouble(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"mira"}, trouble.Undeleted, "the person is told garam still holds it")

	require.NoError(t, service.CreateBot(t.Context(), "mira", form))
	garam.down = nil
	personal.Retry(t.Context())

	assert.Len(t, garam.held, 1)
	assert.NotEqual(t, first, garam.held["mira"], "the new bot has no GRN, and no grants, of the old one")
	trouble, err = personal.Trouble(t.Context())
	require.NoError(t, err)
	assert.Empty(t, trouble.Undeleted)
	assert.Empty(t, trouble.Undeclared)
}

func TestPersonalBots_RecordAnswersTheBotsRecordAndDeclaresOneWhereThereIsNone(t *testing.T) {
	serveReference(t)
	garam := &garamBots{held: map[string]string{"noor": "grn:root/iam/bot/noor-9"}}
	personal := app.NewPersonalBotService(place.New(nil), noNames{}, noRegistrations{}, garam, nil)

	held, err := app.RecordsOf(personal).Record(t.Context(), "noor")
	require.NoError(t, err)
	assert.Equal(t, "grn:root/iam/bot/noor-9", held)
	assert.Zero(t, garam.serial)

	declared, err := app.RecordsOf(personal).Record(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, garam.held["mira"], declared)
	assert.NotEmpty(t, declared)
}
