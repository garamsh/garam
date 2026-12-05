package handover_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/handover"
	"github.com/garamsh/garam/connector/internal/identity"
)

// daemon holds one registration and records what it is asked.
type daemon struct {
	held      handover.Registration
	claimErr  error
	reportErr error
	claims    int
	reports   []handover.Outcome
}

func (d *daemon) List(context.Context) ([]handover.Registration, error) {
	return []handover.Registration{d.held}, nil
}

func (d *daemon) Claim(context.Context,
	string) (identity.RegistrationToken, error) {
	d.claims++
	return "token", d.claimErr
}

func (d *daemon) Report(_ context.Context, _ string,
	outcome handover.Outcome) error {
	d.reports = append(d.reports, outcome)
	return d.reportErr
}

type registrar struct{ registrations int }

func (r *registrar) Register(context.Context,
	identity.RegistrationToken) (identity.Record, error) {
	r.registrations++
	return identity.Record{GRN: "grn:o:iam/instance/1"}, nil
}

func pending(controller string) handover.Registration {
	return handover.Registration{ID: "1", Controller: controller,
		State: handover.Pending}
}

func sweep(t *testing.T, service handover.Service, times int) {
	t.Helper()
	for range times {
		// The error is the daemon's, which each test sets.
		_ = service.Sweep(context.Background())
	}
}

func TestSweep_NeverRepeatsAClaim(t *testing.T) {
	// The daemon never answered, so the registration is still Pending.
	d := &daemon{held: pending("garam"), claimErr: errors.New("no answer"),
		reportErr: handover.ErrSettled}
	r := &registrar{}

	sweep(t, handover.NewService(handover.Config{Daemon: d, Registrar: r}), 3)

	assert.Equal(t, 1, d.claims)
	assert.Zero(t, r.registrations)
	require.Len(t, d.reports, 1)
	assert.False(t, d.reports[0].IsRegistered())
}

func TestSweep_RepeatsAReportUntilTheDaemonAnswers(t *testing.T) {
	d := &daemon{held: pending("garam"), reportErr: errors.New("no answer")}
	r := &registrar{}
	service := handover.NewService(handover.Config{Daemon: d, Registrar: r})
	sweep(t, service, 1)
	d.held.State, d.reportErr = handover.Claimed, nil

	sweep(t, service, 2)

	assert.Equal(t, 1, d.claims)
	assert.Equal(t, 1, r.registrations)
	require.Len(t, d.reports, 2)
	assert.True(t, d.reports[1].IsRegistered())
}

func TestSweep_ReportsAClaimAnEarlierRunLeftFailed(t *testing.T) {
	d := &daemon{held: pending("garam")}
	d.held.State = handover.Claimed

	sweep(t, handover.NewService(
		handover.Config{Daemon: d, Registrar: &registrar{}}), 2)

	assert.Zero(t, d.claims)
	require.Len(t, d.reports, 1)
	assert.False(t, d.reports[0].IsRegistered())
}

func TestSweep_LeavesAnotherControllersRegistration(t *testing.T) {
	d := &daemon{held: pending("other")}

	sweep(t, handover.NewService(
		handover.Config{Daemon: d, Registrar: &registrar{}}), 1)

	assert.Zero(t, d.claims)
	assert.Empty(t, d.reports)
}
