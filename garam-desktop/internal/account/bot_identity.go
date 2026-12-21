package account

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// BotToken is garam's token for a bot, as its exchange answered it.
type BotToken struct {
	AccessToken string
	TokenType   string
	ExpiresIn   time.Duration
}

// ExchangeRefusal is garam's refusal of an exchange: its HTTP status
// and OAuth error alone, never what garam said.
type ExchangeRefusal struct {
	Status int
	Code   string
}

func (r *ExchangeRefusal) Error() string { return "garam refused the bot's token exchange" }

// ExchangeForBot exchanges the signed-in session for a token of the
// bot, a GRN, bound to proofJWK: the session's key signs the bot's
// assertion, which carries that key (garam-server ADR-0372). A session
// signed out, or bound to no key, is unauthenticated. A refusal garam
// answered is an *ExchangeRefusal.
func (p RegisteredBots) ExchangeForBot(ctx context.Context, bot string, proofJWK json.RawMessage, audience string, scope []string) (BotToken, error) {
	token, err := p.Client.session.ExchangeForBot(ctx, bot, proofJWK, audience, scope)
	if refused, ok := errors.AsType[*session.ExchangeRefusal](err); ok {
		return BotToken{}, &ExchangeRefusal{Status: refused.Status, Code: refused.Code}
	}
	if err != nil {
		return BotToken{}, err
	}
	return BotToken{AccessToken: token.AccessToken, TokenType: token.TokenType, ExpiresIn: token.ExpiresIn}, nil
}

// PersonalBotGRN answers the GRN garam holds the person's personal bot
// of the name by under root, declaring the bot where garam holds none.
// garam keeps the record, so this PC keeps none of its own.
func (p RegisteredBots) PersonalBotGRN(ctx context.Context, name string) (string, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	listed, err := api.ListPersonalBotsWithResponse(ctx)
	if err != nil {
		return "", errorx.Wrap(err, "list the personal bots", errorx.KindUnavailable)
	}
	if listed.JSON200 == nil {
		return "", refusal(listed.HTTPResponse, listed.Body)
	}
	for _, b := range listed.JSON200.Bots {
		if b.Name == name {
			return b.Grn, nil
		}
	}
	declared, err := api.DeclarePersonalBotWithResponse(ctx, platformsdk.PersonalBotDeclaration{Name: name})
	if err != nil {
		return "", errorx.Wrap(err, "declare the personal bot", errorx.KindUnavailable)
	}
	if declared.JSON201 == nil {
		return "", refusal(declared.HTTPResponse, declared.Body)
	}
	return declared.JSON201.Grn, nil
}
