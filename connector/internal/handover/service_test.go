package handover_test

import (
	"context"
	"errors"
	"testing"
	"time"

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

// registrar holds the claim as identity.Service stores it.
type registrar struct {
	registrations int
	claim         identity.Claim
}

func (r *registrar) LastClaim() identity.Claim { return r.claim }

func (r *registrar) RecordClaim(_ context.Context,
	claim identity.Claim) error {
	r.claim = claim
	return nil
}

func (r *registrar) Register(context.Context,
	identity.RegistrationToken) (identity.Record, error) {
	r.registrations++
	r.claim.GRN = "grn:o:iam/instance/1"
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

func TestSweep_ReportsAnEarlierRunsClaimAsItEnded(t *testing.T) {
	cases := map[string]struct {
		claim      identity.Claim
		registered bool
		message    string
	}{
		"registered": {claim: identity.Claim{Registration: "1", GRN: "grn:x"},
			registered: true, message: "registered as grn:x"},
		"failed": {claim: identity.Claim{Registration: "1", Failure: "why"},
			message: "why"},
		"stopped midway": {claim: identity.Claim{Registration: "1"},
			message: "stopped before reporting"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d := &daemon{held: pending("garam")}
			d.held.State = handover.Claimed

			sweep(t, handover.NewService(handover.Config{
				Daemon: d, Registrar: &registrar{claim: c.claim}}), 2)

			assert.Zero(t, d.claims)
			require.Len(t, d.reports, 1)
			assert.Equal(t, c.registered, d.reports[0].IsRegistered())
			assert.Contains(t, d.reports[0].Message(), c.message)
		})
	}
}

func TestSweep_LeavesAClaimItDidNotMake(t *testing.T) {
	d := &daemon{held: pending("garam")}
	d.held.State = handover.Claimed

	sweep(t, handover.NewService(handover.Config{Daemon: d,
		Registrar: &registrar{claim: identity.Claim{Registration: "0"}}}), 2)

	assert.Zero(t, d.claims)
	assert.Empty(t, d.reports)
}

func TestSweep_LeavesARegistrationAnotherClaimedFirst(t *testing.T) {
	d := &daemon{held: pending("garam"), claimErr: handover.ErrSettled}
	r := &registrar{}
	service := handover.NewService(handover.Config{Daemon: d, Registrar: r})
	sweep(t, service, 1)
	d.held.State = handover.Claimed

	sweep(t, service, 1)

	assert.Empty(t, d.reports)
	assert.Zero(t, r.claim)
}

func TestRun_BacksOffWhileTheReportFails(t *testing.T) {
	d := &daemon{held: pending("garam"), reportErr: errors.New("no answer")}
	var waits []time.Duration
	stop := errors.New("stop")
	service := handover.NewService(handover.Config{
		Daemon: d, Registrar: &registrar{},
		Sleep: func(_ context.Context, wait time.Duration) error {
			waits = append(waits, wait)
			if len(waits) == 7 {
				return stop
			}
			return nil
		}})

	require.ErrorIs(t, service.Run(context.Background()), stop)

	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second,
		4 * time.Second, 8 * time.Second, 16 * time.Second,
		30 * time.Second, 30 * time.Second}, waits)
}

func TestSweep_LeavesAnotherControllersRegistration(t *testing.T) {
	d := &daemon{held: pending("other")}

	sweep(t, handover.NewService(
		handover.Config{Daemon: d, Registrar: &registrar{}}), 1)

	assert.Zero(t, d.claims)
	assert.Empty(t, d.reports)
}
