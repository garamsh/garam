package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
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

// PersonalBot is a personal bot as garam holds it.
type PersonalBot struct {
	Name string
	GRN  string
	// Off says the bot is switched off: garam answers no exchange for it.
	Off bool
}

// PersonalBots answers the personal bots garam holds for the person,
// oldest first. It declares nothing. garam keeps the record, so this PC
// keeps none of its own.
func (p RegisteredBots) PersonalBots(ctx context.Context) ([]PersonalBot, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	listed, err := api.ListPersonalBotsWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the personal bots", errorx.KindUnavailable)
	}
	if listed.JSON200 == nil {
		return nil, refusal(listed.HTTPResponse, listed.Body)
	}
	bots := make([]PersonalBot, 0, len(listed.JSON200.Bots))
	for _, b := range listed.JSON200.Bots {
		bots = append(bots, personalBot(b))
	}
	return bots, nil
}

func personalBot(b platformsdk.PersonalBot) PersonalBot {
	return PersonalBot{Name: b.Name, GRN: b.Grn, Off: b.SwitchedOffAt != nil}
}

// personalSlug is the id a personal bot's GRN, grn:root/iam/bot/<id>,
// is reached by.
func personalSlug(grn string) (string, error) {
	slug, ok := strings.CutPrefix(grn, personalPrefix)
	if !ok || slug == "" || strings.Contains(slug, "/") {
		return "", errorx.New(errorx.KindInvalidArgument, "the GRN is not a personal bot's")
	}
	return slug, nil
}

const personalPrefix = "grn:root/iam/bot/"

// PersonalBotGRNs answers the GRN garam holds each of the person's
// personal bots by under root, by the bot's name. It declares nothing.
func (p RegisteredBots) PersonalBotGRNs(ctx context.Context) (map[string]string, error) {
	bots, err := p.PersonalBots(ctx)
	if err != nil {
		return nil, err
	}
	grns := make(map[string]string, len(bots))
	for _, b := range bots {
		grns[b.Name] = b.GRN
	}
	return grns, nil
}

// DeclarePersonalBot has garam hold a personal bot of the name for the
// person and answers its GRN.
func (p RegisteredBots) DeclarePersonalBot(ctx context.Context, name string) (string, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return "", err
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

// DeletePersonalBot has garam delete the personal bot of grn, so no
// exchange is answered for it again. A bot garam holds none of is
// already deleted.
func (p RegisteredBots) DeletePersonalBot(ctx context.Context, grn string) error {
	slug, err := personalSlug(grn)
	if err != nil {
		return err
	}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	deleted, err := api.DeletePersonalBotWithResponse(ctx, slug, nil)
	if err != nil {
		return errorx.Wrap(err, "delete the personal bot", errorx.KindUnavailable)
	}
	if deleted.StatusCode() != http.StatusNoContent && deleted.StatusCode() != http.StatusNotFound {
		return refusal(deleted.HTTPResponse, deleted.Body)
	}
	return nil
}

// SwitchPersonalBot switches the personal bot of grn on or off and
// answers it as garam now holds it.
func (p RegisteredBots) SwitchPersonalBot(ctx context.Context, grn string, on bool) (PersonalBot, error) {
	slug, err := personalSlug(grn)
	if err != nil {
		return PersonalBot{}, err
	}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return PersonalBot{}, err
	}
	if on {
		switched, err := api.SwitchOnPersonalBotWithResponse(ctx, slug)
		if err != nil {
			return PersonalBot{}, errorx.Wrap(err, "switch the personal bot on", errorx.KindUnavailable)
		}
		if switched.JSON200 == nil {
			return PersonalBot{}, refusal(switched.HTTPResponse, switched.Body)
		}
		return personalBot(*switched.JSON200), nil
	}
	switched, err := api.SwitchOffPersonalBotWithResponse(ctx, slug)
	if err != nil {
		return PersonalBot{}, errorx.Wrap(err, "switch the personal bot off", errorx.KindUnavailable)
	}
	if switched.JSON200 == nil {
		return PersonalBot{}, refusal(switched.HTTPResponse, switched.Body)
	}
	return personalBot(*switched.JSON200), nil
}
