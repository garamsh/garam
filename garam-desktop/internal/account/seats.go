package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// seatPages bounds how many pages of seats are read.
const seatPages = 100

// Seats implements registeredbot.Platform. A server without seats has
// none.
func (p RegisteredBots) Seats(ctx context.Context) ([]registeredbot.Seat, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	var all []registeredbot.Seat
	params := &platformsdk.ListMyBotSeatsParams{}
	for range seatPages {
		resp, err := api.ListMyBotSeatsWithResponse(ctx, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list your seats", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			err := refusal(resp.HTTPResponse, resp.Body)
			if code, _, ok := errorx.CodeOf(err); ok && code == codeUnsupported {
				return nil, nil
			}
			return nil, err
		}
		for _, s := range resp.JSON200.Seats {
			seat, err := seatOf(s)
			if err != nil {
				return nil, err
			}
			all = append(all, seat)
		}
		next := resp.JSON200.NextPageToken
		if next == nil || *next == "" {
			return all, nil
		}
		params.PageToken = next
	}
	return nil, errorx.New(errorx.KindUnavailable, "the list of your seats does not end")
}

// Accept implements registeredbot.Platform.
func (p RegisteredBots) Accept(ctx context.Context, org, request string, a registeredbot.Acceptance) (registeredbot.Seat, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return registeredbot.Seat{}, err
	}
	body := platformsdk.BotSeatAcceptance{
		Version: a.Version, Pc: platformsdk.BotSeatPC{Id: a.PC.ID, Name: a.PC.Name},
		Isolation: platformsdk.OnThisPc,
	}
	if a.Isolation == string(platformsdk.Isolated) {
		body.Isolation = platformsdk.Isolated
	}
	if a.AI.Engine != "" {
		body.Ai = &platformsdk.BotAIBody{Engine: a.AI.Engine, Company: optional(a.AI.Company), Model: optional(a.AI.Model)}
	}
	resp, err := api.AcceptBotSeatWithResponse(ctx, org, request, body)
	if err != nil {
		return registeredbot.Seat{}, errorx.Wrap(err, "accept the request", errorx.KindUnavailable)
	}
	return answeredSeat(resp.JSON200, resp.HTTPResponse, resp.Body)
}

// Decline implements registeredbot.Platform.
func (p RegisteredBots) Decline(ctx context.Context, org, request string, version int) error {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeclineBotSeatWithResponse(ctx, org, request, platformsdk.BotSeatTermsAnswer{Version: version})
	if err != nil {
		return errorx.Wrap(err, "decline the request", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// Apply implements registeredbot.Platform.
func (p RegisteredBots) Apply(ctx context.Context, org string, a registeredbot.Application) (registeredbot.Seat, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return registeredbot.Seat{}, err
	}
	var body platformsdk.BotSeatApplication
	if a.Seat != "" {
		address := grn.New(org, "seat", a.Seat).String()
		body.Seat, body.Version = &address, &a.Version
	} else {
		body.Terms = &platformsdk.BotSeatTerms{Name: a.Name, Job: a.Job, Instructions: a.Instructions}
	}
	resp, err := api.ApplyForBotSeatWithResponse(ctx, org, body)
	if err != nil {
		return registeredbot.Seat{}, errorx.Wrap(err, "apply for the seat", errorx.KindUnavailable)
	}
	return answeredSeat(resp.JSON201, resp.HTTPResponse, resp.Body)
}

// Withdraw implements registeredbot.Platform.
func (p RegisteredBots) Withdraw(ctx context.Context, org, request string, version int) error {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.WithdrawBotSeatApplicationWithResponse(ctx, org, request,
		&platformsdk.WithdrawBotSeatApplicationParams{Version: version})
	if err != nil {
		return errorx.Wrap(err, "take the application back", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// AcceptTerms implements registeredbot.Platform.
func (p RegisteredBots) AcceptTerms(ctx context.Context, org, seat string, version int) (registeredbot.Seat, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return registeredbot.Seat{}, err
	}
	resp, err := api.AcceptBotSeatTermsWithResponse(ctx, org, seat, platformsdk.BotSeatTermsAnswer{Version: version})
	if err != nil {
		return registeredbot.Seat{}, errorx.Wrap(err, "accept the instructions", errorx.KindUnavailable)
	}
	return answeredSeat(resp.JSON200, resp.HTTPResponse, resp.Body)
}

// DeclineTerms implements registeredbot.Platform.
func (p RegisteredBots) DeclineTerms(ctx context.Context, org, seat string, version int) (registeredbot.Seat, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return registeredbot.Seat{}, err
	}
	resp, err := api.DeclineBotSeatTermsWithResponse(ctx, org, seat, platformsdk.BotSeatTermsAnswer{Version: version})
	if err != nil {
		return registeredbot.Seat{}, errorx.Wrap(err, "decline the instructions", errorx.KindUnavailable)
	}
	return answeredSeat(resp.JSON200, resp.HTTPResponse, resp.Body)
}

// Move implements registeredbot.Platform.
func (p RegisteredBots) Move(ctx context.Context, org, seat, slug, from string, pc registeredbot.PC) (registeredbot.Seat, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return registeredbot.Seat{}, err
	}
	resp, err := api.MoveBotSeatWithResponse(ctx, org, seat, platformsdk.BotSeatMove{
		Bot: RegisteredBotGRN(org, slug), From: optional(from), Pc: platformsdk.BotSeatPC{Id: pc.ID, Name: pc.Name},
	})
	if err != nil {
		return registeredbot.Seat{}, errorx.Wrap(err, "say which PC runs the bot", errorx.KindUnavailable)
	}
	return answeredSeat(resp.JSON200, resp.HTTPResponse, resp.Body)
}

// Remove implements registeredbot.Platform.
func (p RegisteredBots) Remove(ctx context.Context, org, seat, slug string) error {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RemoveBotFromSeatWithResponse(ctx, org, seat,
		&platformsdk.RemoveBotFromSeatParams{Bot: RegisteredBotGRN(org, slug)})
	if err != nil {
		return errorx.Wrap(err, "take the bot out", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// done is the refusal of an answer that is not a success.
func done(resp *http.Response, body []byte) error {
	if resp.StatusCode/100 != 2 {
		return refusal(resp, body)
	}
	return nil
}

func answeredSeat(s *platformsdk.MyBotSeat, resp *http.Response, body []byte) (registeredbot.Seat, error) {
	if s == nil {
		return registeredbot.Seat{}, refusal(resp, body)
	}
	return seatOf(*s)
}

// seatOf is the seat as this PC reads it. The organization and the seat
// are read off the seat's address, and the bot off its GRN.
func seatOf(s platformsdk.MyBotSeat) (registeredbot.Seat, error) {
	address, err := grn.Parse(s.Seat)
	if err != nil {
		return registeredbot.Seat{}, errorx.Wrap(err, "the API answered a malformed seat", errorx.KindUnavailable)
	}
	seat := registeredbot.Seat{
		Organization: address.Organization, ID: address.Identifier,
		State: registeredbot.SeatState(s.State), Terms: termsOf(s.Terms),
	}
	if s.AcceptedTerms != nil {
		accepted := termsOf(*s.AcceptedTerms)
		seat.Accepted = &accepted
	}
	if s.DeclinedVersion != nil {
		seat.Declined = *s.DeclinedVersion
	}
	if s.Keeper != nil {
		seat.Keeper = contactName(*s.Keeper)
	}
	if s.Teams != nil {
		for _, team := range *s.Teams {
			seat.Teams = append(seat.Teams, contactName(team))
		}
	}
	if s.Request != nil {
		seat.Request = &registeredbot.SeatRequest{
			ID: s.Request.Id, ByOrganization: s.Request.By == platformsdk.BotSeatRequestByOrganization,
			Version: s.Request.Version, At: s.Request.At,
		}
	}
	if s.Bot != nil {
		if seat.Slug, err = identifier(*s.Bot); err != nil {
			return registeredbot.Seat{}, err
		}
	}
	if s.Pc != nil {
		seat.PC = &registeredbot.PC{ID: s.Pc.Id, Name: s.Pc.Name}
	}
	if s.Since != nil {
		seat.Since = *s.Since
	}
	if s.RemovedAt != nil {
		seat.RemovedAt = *s.RemovedAt
	}
	if s.SkillsWaiting != nil {
		seat.SkillsWaiting = *s.SkillsWaiting
	}
	if seat.State == registeredbot.SeatFilled && seat.Slug == "" {
		return registeredbot.Seat{}, errorx.New(errorx.KindUnavailable, "the API answered a filled seat with no bot")
	}
	return seat, nil
}

func termsOf(v platformsdk.BotSeatVersion) registeredbot.Terms {
	return registeredbot.Terms{
		Version: v.Version, Name: v.Name, Job: v.Job, Instructions: text(v.Instructions),
		Hidden: v.InstructionsHidden != nil && *v.InstructionsHidden, At: v.At,
	}
}

func contactName(c platformsdk.ContactName) string {
	if c.Name != nil && *c.Name != "" {
		return *c.Name
	}
	return c.Id
}
