package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

// keptSeats keeps what the last step was asked with, and answers each
// with refusal.
type keptSeats struct {
	asked   []any
	refusal error
}

func (k *keptSeats) keep(asked ...any) error {
	k.asked = asked
	return k.refusal
}

func (k *keptSeats) Seats(_ context.Context, account, org string) ([]organization.Seat, error) {
	return []organization.Seat{{ID: "s1"}}, k.keep("Seats", account, org)
}

func (k *keptSeats) SeatTerms(_ context.Context, account, org, seat string) (organization.SeatVersion, error) {
	return organization.SeatVersion{Version: 3}, k.keep("SeatTerms", account, org, seat)
}

func (k *keptSeats) SeatRights(_ context.Context, account, org, seat string) ([]organization.SeatRight, error) {
	return []organization.SeatRight{{ID: "x"}}, k.keep("SeatRights", account, org, seat)
}

func (k *keptSeats) CreateSeat(_ context.Context, account, org string, d organization.SeatDraft) (organization.SeatMade, error) {
	return organization.SeatMade{TeamsFailed: true}, k.keep("CreateSeat", account, org, d)
}

func (k *keptSeats) ChangeSeatTerms(_ context.Context, account, org, seat string, version int, t organization.SeatTerms) error {
	return k.keep("ChangeSeatTerms", account, org, seat, version, t)
}

func (k *keptSeats) ShowSeatInstructions(_ context.Context, account, org, seat string, shown bool) error {
	return k.keep("ShowSeatInstructions", account, org, seat, shown)
}

func (k *keptSeats) SetSeatTeams(_ context.Context, account, org, seat string, teams []string) error {
	return k.keep("SetSeatTeams", account, org, seat, teams)
}

func (k *keptSeats) AskForSeat(_ context.Context, account, org, seat, member string, version int, rights []string) error {
	return k.keep("AskForSeat", account, org, seat, member, version, rights)
}

func (k *keptSeats) TakeBackSeatRequest(_ context.Context, account, org, request string, version int) error {
	return k.keep("TakeBackSeatRequest", account, org, request, version)
}

func (k *keptSeats) ApproveSeatApplication(_ context.Context, account, org, request string, version int, rights []string) error {
	return k.keep("ApproveSeatApplication", account, org, request, version, rights)
}

func (k *keptSeats) RefuseSeatApplication(_ context.Context, account, org, request string, version int) error {
	return k.keep("RefuseSeatApplication", account, org, request, version)
}

func (k *keptSeats) RemoveSeatBot(_ context.Context, account, org, seat, bot string) error {
	return k.keep("RemoveSeatBot", account, org, seat, bot)
}

func (k *keptSeats) MailSeat(_ context.Context, account, org, seat, body string) error {
	return k.keep("MailSeat", account, org, seat, body)
}

func (k *keptSeats) DeleteSeat(_ context.Context, account, org, seat string, version int, bot string) error {
	return k.keep("DeleteSeat", account, org, seat, version, bot)
}

func TestSeatAdminService_PassesEachStepAndItsAnswerOn(t *testing.T) {
	seats := &keptSeats{}
	service := app.NewSeatAdminService(seats)
	ctx := t.Context()
	draft := organization.SeatDraft{About: "a"}
	terms := organization.SeatTerms{Name: "n"}
	list := []string{"x"}
	steps := []struct {
		do    func() (any, error)
		want  any
		asked []any
	}{
		{func() (any, error) { return service.Seats(ctx, "me", "o") },
			[]organization.Seat{{ID: "s1"}}, []any{"Seats", "me", "o"}},
		{func() (any, error) { return service.Terms(ctx, "me", "o", "s") },
			organization.SeatVersion{Version: 3}, []any{"SeatTerms", "me", "o", "s"}},
		{func() (any, error) { return service.Rights(ctx, "me", "o", "s") },
			[]organization.SeatRight{{ID: "x"}}, []any{"SeatRights", "me", "o", "s"}},
		{func() (any, error) { return service.Create(ctx, "me", "o", draft) },
			organization.SeatMade{TeamsFailed: true}, []any{"CreateSeat", "me", "o", draft}},
		{func() (any, error) { return nil, service.ChangeTerms(ctx, "me", "o", "s", 3, terms) },
			nil, []any{"ChangeSeatTerms", "me", "o", "s", 3, terms}},
		{func() (any, error) { return nil, service.SetShown(ctx, "me", "o", "s", true) },
			nil, []any{"ShowSeatInstructions", "me", "o", "s", true}},
		{func() (any, error) { return nil, service.SetTeams(ctx, "me", "o", "s", list) },
			nil, []any{"SetSeatTeams", "me", "o", "s", list}},
		{func() (any, error) { return nil, service.Ask(ctx, "me", "o", "s", "m", 3, list) },
			nil, []any{"AskForSeat", "me", "o", "s", "m", 3, list}},
		{func() (any, error) { return nil, service.TakeBack(ctx, "me", "o", "r", 3) },
			nil, []any{"TakeBackSeatRequest", "me", "o", "r", 3}},
		{func() (any, error) { return nil, service.Approve(ctx, "me", "o", "r", 3, list) },
			nil, []any{"ApproveSeatApplication", "me", "o", "r", 3, list}},
		{func() (any, error) { return nil, service.Refuse(ctx, "me", "o", "r", 3) },
			nil, []any{"RefuseSeatApplication", "me", "o", "r", 3}},
		{func() (any, error) { return nil, service.RemoveBot(ctx, "me", "o", "s", "b") },
			nil, []any{"RemoveSeatBot", "me", "o", "s", "b"}},
		{func() (any, error) { return nil, service.Mail(ctx, "me", "o", "s", "hi") },
			nil, []any{"MailSeat", "me", "o", "s", "hi"}},
		{func() (any, error) { return nil, service.DeleteSeat(ctx, "me", "o", "s", 3, "b") },
			nil, []any{"DeleteSeat", "me", "o", "s", 3, "b"}},
	}
	for _, step := range steps {
		seats.refusal = nil
		got, err := step.do()
		assert.NoError(t, err)
		assert.Equal(t, step.want, got)
		assert.Equal(t, step.asked, seats.asked)

		seats.refusal = organization.ErrUnanswered
		_, err = step.do()
		assert.ErrorIs(t, err, organization.ErrUnanswered, "%v", step.asked[0])
	}
}
