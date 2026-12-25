package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

// SeatAdminService is the seats of the organizations on garam, as the
// screens of who keeps them read and change them. Each method passes
// the platform's answer on, its refusal included. The members and teams
// a seat takes are OrganizationService.Members and TeamService.Teams,
// and what the account may do AdministrationService.Check.
type SeatAdminService struct {
	seats organization.SeatDirectory
}

// NewSeatAdminService returns the service over seats.
func NewSeatAdminService(seats organization.SeatDirectory) *SeatAdminService {
	return &SeatAdminService{seats: seats}
}

// Seats answers every seat of the organization.
func (s *SeatAdminService) Seats(ctx context.Context, org string) ([]organization.Seat, error) {
	return s.seats.Seats(ctx, org)
}

// Terms answers the last version of a seat's terms.
func (s *SeatAdminService) Terms(ctx context.Context, org, seat string) (organization.SeatTerms, error) {
	return s.seats.SeatTerms(ctx, org, seat)
}

// Rights answers what a seat's bot may be given.
func (s *SeatAdminService) Rights(ctx context.Context, org, seat string) ([]organization.SeatRight, error) {
	return s.seats.SeatRights(ctx, org, seat)
}

// Create makes a seat.
func (s *SeatAdminService) Create(ctx context.Context, org string, draft organization.SeatDraft) error {
	return s.seats.CreateSeat(ctx, org, draft)
}

// ChangeTerms writes the next version of a seat's terms.
func (s *SeatAdminService) ChangeTerms(ctx context.Context, org, seat string, version int, terms organization.SeatTerms) error {
	return s.seats.ChangeSeatTerms(ctx, org, seat, version, terms)
}

// SetShown says whether every member may read the instructions while
// the seat is open.
func (s *SeatAdminService) SetShown(ctx context.Context, org, seat string, shown bool) error {
	return s.seats.ShowSeatInstructions(ctx, org, seat, shown)
}

// AddTeam puts a seat in the team whose GRN team is.
func (s *SeatAdminService) AddTeam(ctx context.Context, org, seat, team string) error {
	return s.seats.AddSeatTeam(ctx, org, seat, team)
}

// RemoveTeam takes a seat out of the team whose GRN team is.
func (s *SeatAdminService) RemoveTeam(ctx context.Context, org, seat, team string) error {
	return s.seats.RemoveSeatTeam(ctx, org, seat, team)
}

// Ask asks the member whose GRN member is to take a seat.
func (s *SeatAdminService) Ask(ctx context.Context, org, seat, member string, version int, rights []string) error {
	return s.seats.AskForSeat(ctx, org, seat, member, version, rights)
}

// TakeBack ends a request.
func (s *SeatAdminService) TakeBack(ctx context.Context, org, request string, version int) error {
	return s.seats.TakeBackSeatRequest(ctx, org, request, version)
}

// Approve approves a member's application.
func (s *SeatAdminService) Approve(ctx context.Context, org, request string, version int, rights []string) error {
	return s.seats.ApproveSeatApplication(ctx, org, request, version, rights)
}

// Refuse declines a member's application.
func (s *SeatAdminService) Refuse(ctx context.Context, org, request string, version int) error {
	return s.seats.RefuseSeatApplication(ctx, org, request, version)
}

// RemoveBot takes the bot out of a seat.
func (s *SeatAdminService) RemoveBot(ctx context.Context, org, seat, bot string) error {
	return s.seats.RemoveSeatBot(ctx, org, seat, bot)
}

// Mail writes to the bot at a seat.
func (s *SeatAdminService) Mail(ctx context.Context, org, seat, body string) error {
	return s.seats.MailSeat(ctx, org, seat, body)
}

// DeleteSeat deletes a seat as it was read, with the bot in it or with
// none for an empty bot.
func (s *SeatAdminService) DeleteSeat(ctx context.Context, org, seat string, version int, bot string) error {
	return s.seats.DeleteSeat(ctx, org, seat, version, bot)
}
