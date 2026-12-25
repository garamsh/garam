package account

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"sync"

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

// seatCall is one step as an account: a client of one bearer, shown to
// be that account's, so that every request of the step goes out as it,
// and the time the step may take.
type seatCall struct {
	ctx  context.Context
	api  *platformsdk.ClientWithResponses
	done context.CancelFunc
}

func (a SeatAdmin) as(ctx context.Context, account string) (seatCall, error) {
	if a.Client == nil {
		return seatCall{}, organization.ErrSignedOut
	}
	ctx, cancel := a.Client.bounded(ctx)
	api, err := a.Client.session.SignedIn(ctx)
	if err == nil {
		err = signedInAs(ctx, api, account)
	}
	if err != nil {
		cancel()
		return seatCall{}, err
	}
	return seatCall{ctx: ctx, api: api, done: cancel}, nil
}

func signedInAs(ctx context.Context, api *platformsdk.ClientWithResponses, account string) error {
	me, err := api.MeWithResponse(ctx)
	if err != nil {
		return errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if me.JSON200 == nil {
		return refusal(me.HTTPResponse, me.Body)
	}
	if me.JSON200.Grn != account {
		return organization.ErrOtherAccount
	}
	return nil
}

// unsent is err of a request that is not to be made twice and that the
// platform gave no answer to. One whose connection was never made
// reached nobody.
func unsent(err error) error {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return err
	}
	return fmt.Errorf("%w: %w", organization.ErrUnanswered, err)
}

// unconfirmed is why the platform's answer to such a request says
// nothing was done: a refusal. Any other answer leaves it open.
func unconfirmed(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError {
		return err
	}
	return fmt.Errorf("%w: %w", organization.ErrUnanswered, err)
}

// Seats implements organization.SeatDirectory.
func (a SeatAdmin) Seats(ctx context.Context, account, org string) ([]organization.Seat, error) {
	call, err := a.as(ctx, account)
	if err != nil {
		return nil, err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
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
			seat, err := organizationSeat(s, account)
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

func readSeat(ctx context.Context, api *platformsdk.ClientWithResponses, org, seat string) (*platformsdk.BotSeat, error) {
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
func (a SeatAdmin) SeatTerms(ctx context.Context, account, org, seat string) (organization.SeatVersion, error) {
	call, err := a.as(ctx, account)
	if err != nil {
		return organization.SeatVersion{}, err
	}
	defer call.done()
	s, err := readSeat(call.ctx, call.api, org, seat)
	if err != nil {
		return organization.SeatVersion{}, err
	}
	return organization.SeatVersion{
		Version: s.Version,
		Terms:   organization.SeatTerms{Name: s.Name, Job: s.Job, Instructions: text(s.Instructions)},
	}, nil
}

// SeatRights implements organization.SeatDirectory.
func (a SeatAdmin) SeatRights(ctx context.Context, account, org, seat string) ([]organization.SeatRight, error) {
	call, err := a.as(ctx, account)
	if err != nil {
		return nil, err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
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
func (a SeatAdmin) CreateSeat(ctx context.Context, account, org string, d organization.SeatDraft) (organization.SeatMade, error) {
	call, err := a.as(ctx, account)
	if err != nil {
		return organization.SeatMade{}, err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	body := platformsdk.BotSeatDraft{Terms: seatTerms(d.Terms), About: optional(d.About)}
	if len(d.Teams) > 0 {
		body.Teams = &d.Teams
	}
	resp, err := api.CreateBotSeatWithResponse(ctx, org, body)
	if err != nil {
		return organization.SeatMade{}, unsent(errorx.Wrap(err, "make the seat", errorx.KindUnavailable))
	}
	if resp.JSON201 == nil {
		return organization.SeatMade{}, unconfirmed(resp.HTTPResponse, resp.Body)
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
func (a SeatAdmin) ChangeSeatTerms(ctx context.Context, account, org, seat string, version int, terms organization.SeatTerms) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	resp, err := api.ChangeBotSeatTermsWithResponse(ctx, org, seat,
		platformsdk.BotSeatTermsChange{Version: version, Terms: seatTerms(terms)})
	if err != nil {
		return errorx.Wrap(err, "change the instructions", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// writeTeams writes a seat's teams, and says where the write may have
// been made.
func writeTeams(ctx context.Context, api *platformsdk.ClientWithResponses, org, seat string, teams []string) (maybe bool, err error) {
	resp, err := api.ChangeBotSeatWithResponse(ctx, org, seat, platformsdk.BotSeatPatch{Teams: &teams})
	if err != nil {
		return true, errorx.Wrap(err, "change the seat", errorx.KindUnavailable)
	}
	err = done(resp.HTTPResponse, resp.Body)
	return err == nil || resp.HTTPResponse.StatusCode >= http.StatusInternalServerError, err
}

// ShowSeatInstructions implements organization.SeatDirectory.
func (a SeatAdmin) ShowSeatInstructions(ctx context.Context, account, org, seat string, shown bool) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	resp, err := call.api.ChangeBotSeatWithResponse(call.ctx, org, seat, platformsdk.BotSeatPatch{InstructionsShown: &shown})
	if err != nil {
		return errorx.Wrap(err, "change the seat", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// SetSeatTeams implements organization.SeatDirectory. The API takes
// the whole list of teams, and keeps the seat in those the account may
// not read (ADR-0394).
//
// The rights of a team left are taken off after the teams are written,
// so a write the platform refuses takes nothing off. Until they are
// off, what the bot may be given is what it was before. The teams left
// are kept until then, for the same call again to finish.
func (a SeatAdmin) SetSeatTeams(ctx context.Context, account, org, seat string, teams []string) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	s, err := readSeat(ctx, api, org, seat)
	if err != nil {
		return err
	}
	if teams == nil {
		teams = []string{}
	}
	at := org + "/" + seat
	left := a.Client.leaving.get(at)
	for _, t := range s.Teams {
		if !slices.Contains(left, t.Id) {
			left = append(left, t.Id)
		}
	}
	left = slices.DeleteFunc(left, func(t string) bool { return slices.Contains(teams, t) })
	maybe, err := writeTeams(ctx, api, org, seat, teams)
	if maybe {
		a.Client.leaving.set(at, left)
	}
	if err != nil {
		return err
	}
	if err := removeTeamRights(ctx, api, org, seat, left); err != nil {
		return err
	}
	a.Client.leaving.set(at, nil)
	return addTeamRights(ctx, api, org, seat, teams)
}

// leaving is, per seat, the teams it left whose rights are not yet off
// what its bot may be given. It lasts as long as the app.
type leaving struct {
	mu    sync.Mutex
	seats map[string][]string
}

func (l *leaving) get(seat string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.seats[seat])
}

func (l *leaving) set(seat string, teams []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(teams) == 0 {
		delete(l.seats, seat)
		return
	}
	if l.seats == nil {
		l.seats = map[string][]string{}
	}
	l.seats[seat] = teams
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
func (a SeatAdmin) AskForSeat(ctx context.Context, account, org, seat, member string, version int, rights []string) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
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
func (a SeatAdmin) TakeBackSeatRequest(ctx context.Context, account, org, request string, version int) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	resp, err := api.TakeBackBotSeatWithResponse(ctx, org, request, &platformsdk.TakeBackBotSeatParams{Version: version})
	if err != nil {
		return errorx.Wrap(err, "take the request back", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// ApproveSeatApplication implements organization.SeatDirectory.
func (a SeatAdmin) ApproveSeatApplication(ctx context.Context, account, org, request string, version int, rights []string) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	resp, err := api.ApproveBotSeatWithResponse(ctx, org, request,
		platformsdk.BotSeatApproval{Version: version, Rights: confirmed(rights)})
	if err != nil {
		return errorx.Wrap(err, "approve the application", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// RefuseSeatApplication implements organization.SeatDirectory.
func (a SeatAdmin) RefuseSeatApplication(ctx context.Context, account, org, request string, version int) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	resp, err := api.DeclineBotSeatApplicationWithResponse(ctx, org, request,
		platformsdk.BotSeatTermsAnswer{Version: version})
	if err != nil {
		return errorx.Wrap(err, "decline the application", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// RemoveSeatBot implements organization.SeatDirectory.
func (a SeatAdmin) RemoveSeatBot(ctx context.Context, account, org, seat, bot string) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	resp, err := api.RemoveBotFromSeatWithResponse(ctx, org, seat, &platformsdk.RemoveBotFromSeatParams{Bot: bot})
	if err != nil {
		return errorx.Wrap(err, "take the bot out", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}

// MailSeat implements organization.SeatDirectory.
func (a SeatAdmin) MailSeat(ctx context.Context, account, org, seat, body string) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	resp, err := api.SendSeatMailWithResponse(ctx, org, seat, platformsdk.BotMailBody{Body: body})
	if err != nil {
		return unsent(errorx.Wrap(err, "send the mail", errorx.KindUnavailable))
	}
	if resp.HTTPResponse.StatusCode/100 != 2 {
		return unconfirmed(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// DeleteSeat implements organization.SeatDirectory.
func (a SeatAdmin) DeleteSeat(ctx context.Context, account, org, seat string, version int, bot string) error {
	call, err := a.as(ctx, account)
	if err != nil {
		return err
	}
	defer call.done()
	ctx, api := call.ctx, call.api
	resp, err := api.DeleteBotSeatWithResponse(ctx, org, seat,
		&platformsdk.DeleteBotSeatParams{Version: version, Bot: optional(bot)})
	if err != nil {
		return errorx.Wrap(err, "delete the seat", errorx.KindUnavailable)
	}
	return done(resp.HTTPResponse, resp.Body)
}
