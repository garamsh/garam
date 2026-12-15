package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// RegisteredBots is the registeredbot.Platform over the client: the
// handshake as the signed-in person, and the mail and the access trace
// as the bot, with the credential its caller holds (ADR-0255).
type RegisteredBots struct {
	Client *Client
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
	if resp.JSON200 == nil {
		return registeredbot.Remote{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return remote(*resp.JSON200)
}

// Answer implements registeredbot.Platform.
func (p RegisteredBots) Answer(ctx context.Context, org, slug string, o registeredbot.Offer) (registeredbot.Remote, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return registeredbot.Remote{}, err
	}
	resp, err := api.AnswerBotInvitationWithResponse(ctx, org, slug, offer(o))
	if err != nil {
		return registeredbot.Remote{}, errorx.Wrap(err, "answer the invitation", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return registeredbot.Remote{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return remote(*resp.JSON200)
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

// Issue implements registeredbot.Platform.
func (p RegisteredBots) Issue(ctx context.Context, org, slug string) (string, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	resp, err := api.IssueRegisteredBotCredentialWithResponse(ctx, org, slug)
	if err != nil {
		return "", errorx.Wrap(err, "collect the bot's credential", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON201.Token, nil
}

// bot is a client presenting the bot's credential in place of the
// person's session.
func (p RegisteredBots) bot(token string) (*platformsdk.ClientWithResponses, error) {
	s := p.Client.session
	api, err := platformsdk.NewClientWithResponses(s.APIBase(), platformsdk.WithHTTPClient(s.HTTP),
		platformsdk.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Bearer "+token)
			return nil
		}))
	if err != nil {
		return nil, errorx.Wrap(err, "api client")
	}
	return api, nil
}

// Mail implements registeredbot.Platform.
func (p RegisteredBots) Mail(ctx context.Context, org, slug, token string) ([]registeredbot.Mail, error) {
	api, err := p.bot(token)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListRegisteredBotMailWithResponse(ctx, org, slug)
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
		all = append(all, registeredbot.Mail{ID: m.Id, Person: person, Body: m.Body, At: m.CreatedAt, Standing: string(m.Standing)})
	}
	return all, nil
}

// Take implements registeredbot.Platform.
func (p RegisteredBots) Take(ctx context.Context, org, slug, token, mail string) error {
	api, err := p.bot(token)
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
func (p RegisteredBots) Reply(ctx context.Context, org, slug, token, mail, body string) error {
	api, err := p.bot(token)
	if err != nil {
		return err
	}
	resp, err := api.ReplyRegisteredBotMailWithResponse(ctx, org, slug, mail, platformsdk.BotMailBody{Body: body})
	if err != nil {
		return errorx.Wrap(err, "answer the bot's mail", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Present implements registeredbot.Platform.
func (p RegisteredBots) Present(ctx context.Context, org, slug, token, status string) error {
	api, err := p.bot(token)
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
func (p RegisteredBots) Access(ctx context.Context, org, slug, token string, e botaccess.Entry) error {
	api, err := p.bot(token)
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
	return platformsdk.BotOffer{Name: o.Name, Soul: o.SOUL, RunsOn: platformsdk.BotRunsOnMemberPc, Isolation: isolation}
}

func remote(b platformsdk.RegisteredBot) (registeredbot.Remote, error) {
	slug, err := identifier(b.Grn)
	if err != nil {
		return registeredbot.Remote{}, err
	}
	r := registeredbot.Remote{
		Slug: slug, Name: b.Name, State: registeredbot.State(b.State), StartedBy: string(b.StartedBy), Owner: b.Owner.Grn,
	}
	if b.SoulVersion != nil {
		r.SoulVersion = *b.SoulVersion
	}
	if b.Soul != nil {
		r.SOUL = *b.Soul
	}
	return r, nil
}
