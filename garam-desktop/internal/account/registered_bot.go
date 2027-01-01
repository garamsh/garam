package account

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// RegisteredBots is the registeredbot.Platform over the client: the
// handshake as the signed-in person, and the mail and the access trace
// as the bot, with the delegated token the session asks for (ADR-0255,
// garam-server ADR-0374).
type RegisteredBots struct {
	Client *Client
	// PC is the ID this PC drew, which garam's record of a personal bot
	// names (ADR-0398 decision 15). Only the personal bots read it.
	PC string
}

var _ registeredbot.Platform = RegisteredBots{}

// Identity implements registeredbot.Platform.
func (p RegisteredBots) Identity(ctx context.Context) (string, error) {
	return p.Client.Identity(ctx)
}

// Request implements registeredbot.Platform.
func (p RegisteredBots) Request(ctx context.Context, org string, o registeredbot.Offer) (registeredbot.Remote, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return registeredbot.Remote{}, err
	}
	resp, err := api.RequestBotRegistrationWithResponse(ctx, org, offer(o))
	if err != nil {
		return registeredbot.Remote{}, errorx.Wrap(err, "offer the bot to the organization", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return registeredbot.Remote{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return remote(*resp.JSON201)
}

// Registrations implements registeredbot.Platform.
func (p RegisteredBots) Registrations(ctx context.Context, org string) ([]registeredbot.Remote, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListBotRegistrationsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the registrations", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	all := make([]registeredbot.Remote, 0, len(resp.JSON200.Bots))
	for _, b := range resp.JSON200.Bots {
		r, err := remote(b)
		if err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	return all, nil
}

// Get implements registeredbot.Platform.
func (p RegisteredBots) Get(ctx context.Context, org, slug string) (registeredbot.Remote, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return registeredbot.Remote{}, err
	}
	resp, err := api.GetBotRegistrationWithResponse(ctx, org, slug)
	if err != nil {
		return registeredbot.Remote{}, errorx.Wrap(err, "read the registration", errorx.KindUnavailable)
	}
	if ended(resp.HTTPResponse, resp.Body) {
		return registeredbot.Remote{Slug: slug, State: registeredbot.StateEnded}, nil
	}
	if resp.JSON200 == nil {
		return registeredbot.Remote{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return remote(*resp.JSON200)
}

// ended says whether the answer is the server's word, in place of the
// record, that the registration ended: a 410 whose problem carries
// registration_state "ended". A 410 without it, which a registration
// the caller cannot read is answered with too, says nothing.
func ended(resp *http.Response, body []byte) bool {
	if resp.StatusCode != http.StatusGone {
		return false
	}
	var problem struct {
		State string `json:"registration_state"`
	}
	return json.Unmarshal(body, &problem) == nil && problem.State == string(registeredbot.StateEnded)
}

// End implements registeredbot.Platform.
func (p RegisteredBots) End(ctx context.Context, org, slug string) error {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.EndBotRegistrationWithResponse(ctx, org, slug)
	if err != nil {
		return errorx.Wrap(err, "end the registration", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode/100 != 2 {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// SetIsolation implements registeredbot.Platform.
func (p RegisteredBots) SetIsolation(ctx context.Context, org, slug, isolation string) error {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	value := platformsdk.OnThisPc
	if isolation == string(platformsdk.Isolated) {
		value = platformsdk.Isolated
	}
	resp, err := api.SetBotIsolationWithResponse(ctx, org, slug, platformsdk.BotIsolationBody{Isolation: value})
	if err != nil {
		return errorx.Wrap(err, "tell the organization where the bot runs", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// SetAI implements registeredbot.Platform.
func (p RegisteredBots) SetAI(ctx context.Context, org, slug string, ai registeredbot.AI) (time.Time, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return time.Time{}, err
	}
	resp, err := api.SetBotAIWithResponse(ctx, org, slug, platformsdk.BotAIBody{
		Engine: ai.Engine, Company: optional(ai.Company), Model: optional(ai.Model),
	})
	if err != nil {
		return time.Time{}, errorx.Wrap(err, "tell the organization which AI the bot runs on", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		err := refusal(resp.HTTPResponse, resp.Body)
		if code, _, ok := errorx.CodeOf(err); ok && code == codeUnsupported {
			return time.Time{}, registeredbot.ErrUntold
		}
		return time.Time{}, err
	}
	if resp.JSON200.Ai == nil || resp.JSON200.Ai.ReportedAt == nil {
		return time.Time{}, errorx.New(errorx.KindUnavailable, "the API answered the registration without its AI")
	}
	return *resp.JSON200.Ai.ReportedAt, nil
}

// SetLook implements registeredbot.Platform.
func (p RegisteredBots) SetLook(ctx context.Context, org, slug string, look participant.Drawn) error {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SetBotLookWithResponse(ctx, org, slug, platformsdk.BotLook{
		Color: look.Color, Head: worn(look.Head), Face: worn(look.Face), Tool: worn(look.Tool),
	})
	if err != nil {
		return errorx.Wrap(err, "tell the organization how the bot is drawn", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		err := refusal(resp.HTTPResponse, resp.Body)
		if code, _, ok := errorx.CodeOf(err); ok && code == codeUnsupported {
			return registeredbot.ErrUntold
		}
		return err
	}
	return nil
}

// bot is a client presenting the delegated token of the registered bot
// org's slug for the actions scope names, which garam checks the route
// against (garam-server ADR-0374 decision 8). The token is the
// session's to ask for and keep (session.BotAPI), so the PC holds no
// credential of the bot's own. It names the run that ctx names
// (botrun.Of).
func (p RegisteredBots) bot(ctx context.Context, org, slug string, scope ...string) (*platformsdk.ClientWithResponses, error) {
	return p.Client.session.BotAPI(ctx, RegisteredBotGRN(org, slug), botrun.Of(ctx), scope)
}

// RegisteredBotGRN is the GRN garam holds the registered bot by.
func RegisteredBotGRN(org, slug string) string { return grn.New(org, "bot", slug).String() }

// Mail implements registeredbot.Platform.
func (p RegisteredBots) Mail(ctx context.Context, org, slug string) ([]registeredbot.Mail, error) {
	ctx, cancel := p.Client.bounded(ctx)
	defer cancel()
	api, err := p.bot(ctx, org, slug, actionMessageSend)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListRegisteredBotMailWithResponse(ctx, org, slug, &platformsdk.ListRegisteredBotMailParams{})
	if err != nil {
		return nil, errorx.Wrap(err, "list the bot's mail", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	all := make([]registeredbot.Mail, 0, len(resp.JSON200.Mail))
	for _, m := range resp.JSON200.Mail {
		if m.Direction != platformsdk.In {
			continue
		}
		person, err := identifier(m.Person)
		if err != nil {
			return nil, err
		}
		mail := registeredbot.Mail{ID: m.Id, Person: person, Body: m.Body, At: m.CreatedAt, Standing: string(m.Standing)}
		if m.Team != nil {
			mail.Team = m.Team.Id
			mail.Closed = m.Team.ByGaram != nil && *m.Team.ByGaram
		}
		all = append(all, mail)
	}
	return all, nil
}

// Take implements registeredbot.Platform.
func (p RegisteredBots) Take(ctx context.Context, org, slug, mail string) error {
	ctx, cancel := p.Client.bounded(ctx)
	defer cancel()
	api, err := p.bot(ctx, org, slug, actionMessageSend)
	if err != nil {
		return err
	}
	resp, err := api.TakeRegisteredBotMailWithResponse(ctx, org, slug, mail)
	if err != nil {
		return errorx.Wrap(err, "take the bot's mail", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode/100 != 2 {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Reply implements registeredbot.Platform.
func (p RegisteredBots) Reply(ctx context.Context, org, slug, mail, body string) error {
	ctx, cancel := p.Client.bounded(ctx)
	defer cancel()
	api, err := p.bot(ctx, org, slug, actionMessageSend)
	if err != nil {
		return err
	}
	resp, err := api.ReplyRegisteredBotMailWithResponse(ctx, org, slug, mail, platformsdk.BotMailBody{Body: body})
	if err != nil {
		return errorx.Wrap(err, "answer the bot's mail", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		err := refusal(resp.HTTPResponse, resp.Body)
		switch {
		case namesNoOpenRun(err):
			return err
		case resp.StatusCode() >= http.StatusInternalServerError:
			return errorx.Wrap(err, "answer the bot's mail", errorx.KindUnavailable)
		case errorx.IsKind(err, errorx.KindPermissionDenied), errorx.IsKind(err, errorx.KindNotFound),
			errorx.IsKind(err, errorx.KindFailedPrecondition):
			return &registeredbot.ReplyRefused{Err: err}
		}
		return err
	}
	return nil
}

// Present implements registeredbot.Platform.
func (p RegisteredBots) Present(ctx context.Context, org, slug, status string) error {
	ctx, cancel := p.Client.bounded(ctx)
	defer cancel()
	api, err := p.bot(ctx, org, slug, actionMessageSend)
	if err != nil {
		return err
	}
	resp, err := api.ReportRegisteredBotPresenceWithResponse(ctx, org, slug, platformsdk.BotPresenceReport{
		Status: platformsdk.PresenceStatus(status),
	})
	if err != nil {
		return errorx.Wrap(err, "tell the organization the bot is here", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode/100 != 2 {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Access implements registeredbot.Platform.
func (p RegisteredBots) Access(ctx context.Context, org, slug string, e botaccess.Entry) error {
	ctx, cancel := p.Client.bounded(ctx)
	defer cancel()
	api, err := p.bot(ctx, org, slug, actionMessageSend)
	if err != nil {
		return err
	}
	resp, err := api.RecordRegisteredBotAccessWithResponse(ctx, org, slug, platformsdk.BotAccessBody{
		Actor:    platformsdk.BotAccessBodyActor(e.Subject),
		Target:   platformsdk.BotAccessBodyTarget(e.Target),
		OpenedAt: e.OpenedAt,
	})
	if err != nil {
		return errorx.Wrap(err, "tell the organization of the open", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

func offer(o registeredbot.Offer) platformsdk.BotOffer {
	isolation := platformsdk.OnThisPc
	if o.Isolation == string(platformsdk.Isolated) {
		isolation = platformsdk.Isolated
	}
	return platformsdk.BotOffer{Name: o.Name, Soul: o.SOUL, Isolation: isolation}
}

func remote(b platformsdk.RegisteredBot) (registeredbot.Remote, error) {
	slug, err := identifier(b.Grn)
	if err != nil {
		return registeredbot.Remote{}, err
	}
	r := registeredbot.Remote{
		Slug: slug, Name: b.Name, State: registeredbot.State(b.State), Owner: b.Owner.Grn,
	}
	if b.SoulVersion != nil {
		r.SoulVersion = *b.SoulVersion
	}
	if b.Soul != nil {
		r.SOUL = *b.Soul
	}
	if b.Ai != nil && b.Ai.ReportedAt != nil {
		r.AI = registeredbot.AI{Engine: b.Ai.Engine, Company: text(b.Ai.Company), Model: text(b.Ai.Model)}
		r.AIToldAt = *b.Ai.ReportedAt
	}
	return r, nil
}
