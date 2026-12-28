package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/lib/session"
)

// forgetting is an orgpolicy.Service that notes what it is told to
// forget.
type forgetting struct {
	orgpolicy.Service
	forgot []string
}

func (f *forgetting) Forget(_ context.Context, org string) error {
	f.forgot = append(f.forgot, org)
	return nil
}

// leaving is an organization.Service that leaves any organization.
type leaving struct{ organization.Service }

func (leaving) Leave(context.Context, string) error { return nil }

func TestLeavingAnOrganizationDropsItsDecisions(t *testing.T) {
	decisions := &forgetting{}

	require.NoError(t, app.NewOrganizationService(leaving{}, decisions, nil).Leave(t.Context(), "acme"))

	assert.Equal(t, []string{"acme"}, decisions.forgot)
}

// ending notes the organizations whose registrations it was told to end.
type ending struct{ left []string }

func (e *ending) Leave(_ context.Context, org string) error {
	e.left = append(e.left, org)
	return nil
}

func TestLeavingAnOrganizationEndsItsRegistrations(t *testing.T) {
	registrations := &ending{}

	require.NoError(t, app.NewOrganizationService(leaving{}, &forgetting{}, registrations).Leave(t.Context(), "acme"))

	assert.Equal(t, []string{"acme"}, registrations.left)
}

func TestSigningOutDropsEveryDecision(t *testing.T) {
	decisions := &forgetting{}
	client := account.New(session.New(account.App, "http://127.0.0.1:1", t.TempDir()+"/session.json", nil))
	gate := app.NewNotifyGate(nil, nil)

	_, err := app.NewAccountService(client, gate, nil, decisions).SignOut(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []string{""}, decisions.forgot)
}

func TestLeavingAnOrganizationDropsWhatWasKeptOfIt(t *testing.T) {
	var dropped []string
	drop := func(_ context.Context, org string) error {
		dropped = append(dropped, org)
		return nil
	}

	require.NoError(t, app.NewOrganizationService(leaving{}, &forgetting{}, nil, drop).Leave(t.Context(), "acme"))

	assert.Equal(t, []string{"acme"}, dropped)
}
