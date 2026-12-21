package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/session"
)

// noRegistrations is the registered bots of a PC with none.
type noRegistrations struct{ registeredbot.Service }

func (noRegistrations) List(context.Context) ([]registeredbot.Registration, error) { return nil, nil }

// garamBots is garam's record of the person's personal bots.
type garamBots struct {
	held map[string]string
}

func (g *garamBots) PersonalBotGRNs(context.Context) (map[string]string, error) { return g.held, nil }

func (g *garamBots) DeclarePersonalBot(_ context.Context, name string) (string, error) {
	g.held[name] = "grn:root/iam/bot/" + name + "-id"
	return g.held[name], nil
}

func (g *garamBots) PersonalBots(context.Context) ([]account.PersonalBot, error) {
	var bots []account.PersonalBot
	for name, grn := range g.held {
		bots = append(bots, account.PersonalBot{Name: name, GRN: grn})
	}
	return bots, nil
}

func (g *garamBots) DeletePersonalBot(_ context.Context, grn string) error {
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
	service := app.NewPlaceService(place.New(nil), app.NewPersonalBotService(place.New(nil), noRegistrations{}, garam))
	form := place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}

	require.NoError(t, service.CreateBot(t.Context(), "mira", form))
	assert.Equal(t, map[string]string{"mira": "grn:root/iam/bot/mira-id"}, garam.held, "garam holds the bot it was made")
	require.ErrorIs(t, service.CreateBot(t.Context(), "mira", form), place.ErrExists)
	assert.Len(t, garam.held, 1, "a bot that was refused is declared no second time")

	deleted, err := service.DeleteAfterTask(t.Context(), "mira")

	require.NoError(t, err)
	assert.True(t, deleted.Deleted)
	assert.Empty(t, garam.held, "garam holds nothing of the deleted bot")
}

func TestDisconnectDevice_DropsTheDecisionsAndAnswersThatGaramWasNotReached(t *testing.T) {
	decisions := &forgetting{}
	client := account.New(session.New(account.App, "http://127.0.0.1:1", t.TempDir()+"/session.json", nil))
	gate := app.NewNotifyGate(nil, nil)

	answer, err := app.NewAccountService(client, gate, nil, decisions).DisconnectDevice(t.Context())

	require.NoError(t, err)
	assert.False(t, answer.Revoked)
	assert.Equal(t, []string{""}, decisions.forgot)
	assert.False(t, client.SignedIn(t.Context()))
}
