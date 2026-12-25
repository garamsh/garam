package account

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// SeatAdmin is an organization's seats as the signed-in account keeps
// them. A nil client is an account never signed in.
type SeatAdmin struct {
	Client *Client
}

var _ organization.SeatDirectory = SeatAdmin{}

func (a SeatAdmin) api(ctx context.Context) (*platformsdk.ClientWithResponses, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	return a.Client.session.SignedIn(ctx)
}

// Seats implements organization.SeatDirectory.
func (a SeatAdmin) Seats(ctx context.Context, org string) ([]organization.Seat, error) {
	api, err := a.api(ctx)
	if err != nil {
		return nil, err
	}
	me, err := api.MeWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if me.JSON200 == nil {
		return nil, refusal(me.HTTPResponse, me.Body)
	}
	all := []organization.Seat{}
	params := &platformsdk.ListBotSeatsParams{}
	for range seatPages {
		resp, err := api.ListBotSeatsWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list the seats", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, s := range resp.JSON200.Seats {
			seat, err := organizationSeat(s, me.JSON200.Grn)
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
	return nil, errorx.New(errorx.KindUnavailable, "the list of seats does not end")
}

// organizationSeat is s as the account whose GRN me is reads it.
func organizationSeat(s platformsdk.BotSeat, me string) (organization.Seat, error) {
	id, err := identifier(s.Id)
	if err != nil {
		return organization.Seat{}, err
	}
	seat := organization.Seat{
		ID: id, State: organization.SeatState(s.State), Version: s.Version, Name: s.Name, Job: s.Job,
		Shown: s.InstructionsShown, Teams: []string{}, TeamsApart: []string{},
	}
	for _, t := range s.Teams {
		seat.Teams = append(seat.Teams, t.Id)
	}
	if s.TeamsApart != nil {
		for _, t := range *s.TeamsApart {
			seat.TeamsApart = append(seat.TeamsApart, contactName(t))
		}
	}
	if b := s.Bot; b != nil {
		seat.Bot = &organization.SeatBot{
			GRN: b.Grn, Name: b.Name, Owner: contactName(b.Owner), AcceptedVersion: b.AcceptedVersion,
			Mine: b.Owner.Id == me,
		}
		if b.DeclinedVersion != nil {
			seat.Bot.DeclinedVersion = *b.DeclinedVersion
		}
	}
	if r := s.Request; r != nil {
		seat.Request = &organization.SeatRequest{ID: r.Id, Member: contactName(r.Member), Version: r.Version, Mine: r.Member.Id == me}
	}
	if w := s.Waiting; w != nil {
		seat.Waiting = &organization.SeatWaiting{Tasks: w.Tasks, Messages: w.Messages}
	}
	if s.LeftOut != nil {
		seat.LeftOut = len(*s.LeftOut)
	}
	return seat, nil
}

func (a SeatAdmin) seat(ctx context.Context, org, seat string) (*platformsdk.BotSeat, error) {
	api, err := a.api(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.GetBotSeatWithResponse(ctx, org, seat)
	if err != nil {
		return nil, errorx.Wrap(err, "read the seat", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200, nil
}

// SeatTerms implements organization.SeatDirectory.
func (a SeatAdmin) SeatTerms(ctx context.Context, org, seat string) (organization.SeatTerms, error) {
	s, err := a.seat(ctx, org, seat)
	if err != nil {
		return organization.SeatTerms{}, err
	}
	return organization.SeatTerms{Name: s.Name, Job: s.Job, Instructions: text(s.Instructions)}, nil
}

// SeatRights implements organization.SeatDirectory.
func (a SeatAdmin) SeatRights(ctx context.Context, org, seat string) ([]organization.SeatRight, error) {
	api, err := a.api(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListBotSeatRightsWithResponse(ctx, org, seat)
	if err != nil {
		return nil, errorx.Wrap(err, "list the seat's rights", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	rights := []organization.SeatRight{}
	for _, r := range resp.JSON200.Rights {
		rights = append(rights, organization.SeatRight{
			ID: r.Id, Kind: string(r.Kind), Name: text(r.Name), Role: text(r.Role), Givable: r.Givable,
		})
	}
	return rights, nil
}

// CreateSeat implements organization.SeatDirectory.
func (a SeatAdmin) CreateSeat(ctx context.Context, org string, d organization.SeatDraft) (organization.SeatMade, error) {
	api, err := a.api(ctx)
	if err != nil {
		return organization.SeatMade{}, err
	}
	body := platformsdk.BotSeatDraft{Terms: seatTerms(d.Terms), About: optional(d.About)}
	if len(d.Teams) > 0 {
		body.Teams = &d.Teams
	}
	resp, err := api.CreateBotSeatWithResponse(ctx, org, body)
	if err != nil {
		return organization.SeatMade{}, errorx.Wrap(err, "make the seat", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return organization.SeatMade{}, refusal(resp.HTTPResponse, resp.Body)
	}
	// The seat is made from here on: an error would have the screen
	// make another.
	seat, err := identifier(resp.JSON201.Id)
	if err == nil {
		err = addTeamRights(ctx, api, org, seat, d.Teams)
	}
	return organization.SeatMade{TeamsFailed: len(d.Teams) > 0 && err != nil}, nil
}

// addTeamRights adds the rights of each of teams to what seat's bot may
// be given. The API answers one that is listed already as it stands.
func addTeamRights(ctx context.Context, api *platformsdk.ClientWithResponses, org, seat string, teams []string) error {
	for _, team := range teams {
		resp, err := api.AddBotSeatRightWithResponse(ctx, org, seat,
			platformsdk.BotSeatRightDraft{Kind: platformsdk.BotSeatRightTeam, Resource: team})
		if err != nil {
			return errorx.Wrap(err, "add the team's rights", errorx.KindUnavailable)
		}
		if err := done(resp.HTTPResponse, resp.Body); err != nil {
			return err
		}
	}
	return nil
}

func seatTerms(t organization.SeatTerms) platformsdk.BotSeatTerms {
	return platformsdk.BotSeatTerms{Name: t.Name, Job: t.Job, Instructions: t.Instructions}
}

// ChangeSeatTerms implements organization.SeatDirectory.
func (a SeatAdmin) ChangeSeatTerms(ctx context.Context, org, seat string, version int, terms organization.SeatTerms) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ChangeBotSeatTermsWithResponse(ctx, org, seat,
		platformsdk.BotSeatTermsChange{Version: version, Terms: seatTerms(terms)})
	if err != nil {
		return errorx.Wrap(err, "change the instructions", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

func (a SeatAdmin) patch(ctx context.Context, org, seat string, patch platformsdk.BotSeatPatch) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ChangeBotSeatWithResponse(ctx, org, seat, patch)
	if err != nil {
		return errorx.Wrap(err, "change the seat", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// ShowSeatInstructions implements organization.SeatDirectory.
func (a SeatAdmin) ShowSeatInstructions(ctx context.Context, org, seat string, shown bool) error {
	return a.patch(ctx, org, seat, platformsdk.BotSeatPatch{InstructionsShown: &shown})
}

// SetSeatTeams implements organization.SeatDirectory. The API takes
// the whole list of teams, and keeps the seat in those the account may
// not read (ADR-0394). The rights of a team left are taken off before
// the teams are written, so a call that stopped is made whole by the
// same call again.
func (a SeatAdmin) SetSeatTeams(ctx context.Context, org, seat string, teams []string) error {
	s, err := a.seat(ctx, org, seat)
	if err != nil {
		return err
	}
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	var left []string
	for _, t := range s.Teams {
		if !slices.Contains(teams, t.Id) {
			left = append(left, t.Id)
		}
	}
	if err := removeTeamRights(ctx, api, org, seat, left); err != nil {
		return err
	}
	if teams == nil {
		teams = []string{}
	}
	if err := a.patch(ctx, org, seat, platformsdk.BotSeatPatch{Teams: &teams}); err != nil {
		return err
	}
	return addTeamRights(ctx, api, org, seat, teams)
}

func removeTeamRights(ctx context.Context, api *platformsdk.ClientWithResponses, org, seat string, teams []string) error {
	if len(teams) == 0 {
		return nil
	}
	list, err := api.ListBotSeatRightsWithResponse(ctx, org, seat)
	if err != nil {
		return errorx.Wrap(err, "list the seat's rights", errorx.KindUnavailable)
	}
	if list.JSON200 == nil {
		return refusal(list.HTTPResponse, list.Body)
	}
	for _, r := range list.JSON200.Rights {
		if r.Kind != platformsdk.BotSeatRightTeam || !slices.Contains(teams, r.Resource) {
			continue
		}
		resp, err := api.RemoveBotSeatRightWithResponse(ctx, org, seat, r.Id)
		if err != nil {
			return errorx.Wrap(err, "take the team's rights off", errorx.KindUnavailable)
		}
		if err := done(resp.HTTPResponse, resp.Body); err != nil {
			return err
		}
	}
	return nil
}

// AskForSeat implements organization.SeatDirectory.
func (a SeatAdmin) AskForSeat(ctx context.Context, org, seat, member string, version int, rights []string) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.AskForBotSeatWithResponse(ctx, org, platformsdk.BotSeatAsk{
		Seat: grn.New(org, "seat", seat).String(), Member: member, Version: version, Rights: confirmed(rights),
	})
	if err != nil {
		return errorx.Wrap(err, "ask the member", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// confirmed is rights as the API takes them: a list, also when empty.
func confirmed(rights []string) []string {
	if rights == nil {
		return []string{}
	}
	return rights
}

// TakeBackSeatRequest implements organization.SeatDirectory.
func (a SeatAdmin) TakeBackSeatRequest(ctx context.Context, org, request string, version int) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.TakeBackBotSeatWithResponse(ctx, org, request, &platformsdk.TakeBackBotSeatParams{Version: version})
	if err != nil {
		return errorx.Wrap(err, "take the request back", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// ApproveSeatApplication implements organization.SeatDirectory.
func (a SeatAdmin) ApproveSeatApplication(ctx context.Context, org, request string, version int, rights []string) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ApproveBotSeatWithResponse(ctx, org, request,
		platformsdk.BotSeatApproval{Version: version, Rights: confirmed(rights)})
	if err != nil {
		return errorx.Wrap(err, "approve the application", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// RefuseSeatApplication implements organization.SeatDirectory.
func (a SeatAdmin) RefuseSeatApplication(ctx context.Context, org, request string, version int) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeclineBotSeatApplicationWithResponse(ctx, org, request,
		platformsdk.BotSeatTermsAnswer{Version: version})
	if err != nil {
		return errorx.Wrap(err, "decline the application", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// RemoveSeatBot implements organization.SeatDirectory.
func (a SeatAdmin) RemoveSeatBot(ctx context.Context, org, seat, bot string) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RemoveBotFromSeatWithResponse(ctx, org, seat, &platformsdk.RemoveBotFromSeatParams{Bot: bot})
	if err != nil {
		return errorx.Wrap(err, "take the bot out", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// MailSeat implements organization.SeatDirectory.
func (a SeatAdmin) MailSeat(ctx context.Context, org, seat, body string) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SendSeatMailWithResponse(ctx, org, seat, platformsdk.BotMailBody{Body: body})
	if err != nil {
		return errorx.Wrap(err, "send the mail", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// DeleteSeat implements organization.SeatDirectory.
func (a SeatAdmin) DeleteSeat(ctx context.Context, org, seat string, version int, bot string) error {
	api, err := a.api(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteBotSeatWithResponse(ctx, org, seat,
		&platformsdk.DeleteBotSeatParams{Version: version, Bot: optional(bot)})
	if err != nil {
		return errorx.Wrap(err, "delete the seat", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}
