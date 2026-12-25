package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

// SeatAdminService is the seats of the organizations on garam, as the
// screens of who keeps them read and change them. Each method passes
// the platform's answer on, its refusal included. The members and teams
// a seat takes are OrganizationService.Members and TeamService.Teams,
// what the account may do AdministrationService.Check, and a member's
// own application RegisteredBotService.ApplyForSeat and
// WithdrawSeatApplication.
//
// account is the ID of the Person the screen shows: a step for another
// than the one signed in is refused.
type SeatAdminService struct {
	seats organization.SeatDirectory
}

// NewSeatAdminService returns the service over seats.
func NewSeatAdminService(seats organization.SeatDirectory) *SeatAdminService {
	return &SeatAdminService{seats: seats}
}

// Seats answers every seat of the organization.
func (s *SeatAdminService) Seats(ctx context.Context, account, org string) ([]organization.Seat, error) {
	return s.seats.Seats(ctx, account, org)
}

// Terms answers the last version of a seat's terms, and its number.
func (s *SeatAdminService) Terms(ctx context.Context, account, org, seat string) (organization.SeatVersion, error) {
	return s.seats.SeatTerms(ctx, account, org, seat)
}

// Rights answers what a seat's bot may be given.
func (s *SeatAdminService) Rights(ctx context.Context, account, org, seat string) ([]organization.SeatRight, error) {
	return s.seats.SeatRights(ctx, account, org, seat)
}

// Create makes a seat.
func (s *SeatAdminService) Create(ctx context.Context, account, org string, draft organization.SeatDraft) (organization.SeatMade, error) {
	return s.seats.CreateSeat(ctx, account, org, draft)
}

// ChangeTerms writes the next version of a seat's terms.
func (s *SeatAdminService) ChangeTerms(ctx context.Context, account, org, seat string, version int, terms organization.SeatTerms) error {
	return s.seats.ChangeSeatTerms(ctx, account, org, seat, version, terms)
}

// SetShown says whether every member may read the instructions while
// the seat is open.
func (s *SeatAdminService) SetShown(ctx context.Context, account, org, seat string, shown bool) error {
	return s.seats.ShowSeatInstructions(ctx, account, org, seat, shown)
}

// SetTeams puts a seat in the teams whose GRNs teams are.
func (s *SeatAdminService) SetTeams(ctx context.Context, account, org, seat string, teams []string) error {
	return s.seats.SetSeatTeams(ctx, account, org, seat, teams)
}

// Ask asks the member whose GRN member is to take a seat.
func (s *SeatAdminService) Ask(ctx context.Context, account, org, seat, member string, version int, rights []string) error {
	return s.seats.AskForSeat(ctx, account, org, seat, member, version, rights)
}

// TakeBack ends a request.
func (s *SeatAdminService) TakeBack(ctx context.Context, account, org, request string, version int) error {
	return s.seats.TakeBackSeatRequest(ctx, account, org, request, version)
}

// Approve approves a member's application.
func (s *SeatAdminService) Approve(ctx context.Context, account, org, request string, version int, rights []string) error {
	return s.seats.ApproveSeatApplication(ctx, account, org, request, version, rights)
}

// Refuse declines a member's application.
func (s *SeatAdminService) Refuse(ctx context.Context, account, org, request string, version int) error {
	return s.seats.RefuseSeatApplication(ctx, account, org, request, version)
}

// RemoveBot takes the bot out of a seat.
func (s *SeatAdminService) RemoveBot(ctx context.Context, account, org, seat, bot string) error {
	return s.seats.RemoveSeatBot(ctx, account, org, seat, bot)
}

// Mail writes to the bot at a seat.
func (s *SeatAdminService) Mail(ctx context.Context, account, org, seat, body string) error {
	return s.seats.MailSeat(ctx, account, org, seat, body)
}

// DeleteSeat deletes a seat as it was read, with the bot in it or with
// none for an empty bot.
func (s *SeatAdminService) DeleteSeat(ctx context.Context, account, org, seat string, version int, bot string) error {
	return s.seats.DeleteSeat(ctx, account, org, seat, version, bot)
}
