package orgpolicy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/errorx"
)

// platform answers each organization's denied targets, or an error.
type platform struct {
	denied  map[string][]string
	err     error
	unknown map[string]bool
	asked   int
}

func (p *platform) CheckBot(_ context.Context, org, _ string, checks []orgpolicy.Check) ([]orgpolicy.Answer, error) {
	p.asked++
	if p.err != nil {
		return nil, p.err
	}
	if p.unknown[org] {
		return nil, errorx.New(errorx.KindNotFound, "no such bot")
	}
	out := make([]orgpolicy.Answer, len(checks))
	for i, c := range checks {
		out[i] = orgpolicy.Answer{Check: c, Allow: true}
		for _, d := range p.denied[org] {
			if d == c.Target {
				out[i].Allow = false
			}
		}
	}
	return out, nil
}

type shown map[string][]string

func (s shown) Showing(_ context.Context, bot string) ([]string, error) { return s[bot], nil }

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func setup(t *testing.T, p *platform, s shown) (orgpolicy.Service, *clock) {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	c := &clock{at: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	return orgpolicy.NewService(p, s, sqlite.New(db), c.now), c
}

func TestDecideAsksThePlatformForABotOfAnOrganization(t *testing.T) {
	p := &platform{denied: map[string][]string{"acme": {"evil.example"}}}
	svc, _ := setup(t, p, shown{"ann": {"acme"}})

	allowed, err := svc.Decide(t.Context(), "ann", orgpolicy.SiteReach, "good.example")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{Covered: true, Allow: true}, allowed)

	denied, err := svc.Decide(t.Context(), "ann", orgpolicy.SiteReach, "evil.example")
	require.NoError(t, err)
	assert.True(t, denied.Covered)
	assert.False(t, denied.Allow)
}

func TestDecideCoversNothingForABotNoOrganizationHolds(t *testing.T) {
	p := &platform{unknown: map[string]bool{"acme": true}}
	svc, _ := setup(t, p, shown{"ann": {"acme"}})

	for _, bot := range []string{"ann", "loner"} {
		d, err := svc.Decide(t.Context(), bot, orgpolicy.ToolCall, "files")
		require.NoError(t, err)
		assert.False(t, d.Covered, bot)
	}
}

func TestDecideDeniesWhereOneOfTheOrganizationsDenies(t *testing.T) {
	p := &platform{denied: map[string][]string{"beta": {"files"}}}
	svc, _ := setup(t, p, shown{"ann": {"acme", "beta"}})

	d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.True(t, d.Covered)
	assert.False(t, d.Allow)
}

func TestDecideKeepsAFetchedDecisionForAMinute(t *testing.T) {
	p := &platform{}
	svc, c := setup(t, p, shown{"ann": {"acme"}})

	for range 3 {
		_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
		require.NoError(t, err)
	}
	assert.Equal(t, 1, p.asked)

	c.at = c.at.Add(2 * time.Minute)
	_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.Equal(t, 2, p.asked)
}

func TestDecideUsesTheLastDecisionOffline(t *testing.T) {
	p := &platform{denied: map[string][]string{"acme": {"files"}}}
	svc, c := setup(t, p, shown{"ann": {"acme"}})
	_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	_, err = svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
	require.NoError(t, err)

	p.err = errorx.New(errorx.KindUnavailable, "offline")
	c.at = c.at.Add(time.Hour)

	denied, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{Covered: true}, denied)
	allowed, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{Covered: true, Allow: true}, allowed)
}

func TestDecideDeniesOfflineWhereNoDecisionWasFetched(t *testing.T) {
	p := &platform{err: errors.New("offline")}
	svc, _ := setup(t, p, shown{"ann": {"acme"}})

	d, err := svc.Decide(t.Context(), "ann", orgpolicy.SecretUse, "key")
	require.NoError(t, err)
	assert.True(t, d.Covered)
	assert.False(t, d.Allow)
	assert.Contains(t, d.Reason, "was fetched")
}

func TestViewShowsEachDecisionWithItsTime(t *testing.T) {
	p := &platform{denied: map[string][]string{"acme": {"evil.example"}}}
	svc, c := setup(t, p, shown{"ann": {"acme"}})
	checks := []orgpolicy.Check{
		{Action: orgpolicy.SiteReach, Target: "good.example"},
		{Action: orgpolicy.SiteReach, Target: "evil.example"},
	}

	view, err := svc.View(t.Context(), "ann", checks)
	require.NoError(t, err)
	require.Len(t, view.Organizations, 1)
	acme := view.Organizations[0]
	assert.False(t, acme.Offline)
	require.NotNil(t, acme.FetchedAt)
	assert.Equal(t, c.at, *acme.FetchedAt)
	assert.Equal(t, []orgpolicy.Verdict{
		{Check: checks[0], Known: true, Allow: true},
		{Check: checks[1], Known: true, Allow: false},
	}, acme.Decisions)

	p.err = errors.New("offline")
	c.at = c.at.Add(time.Hour)
	view, err = svc.View(t.Context(), "ann", checks)
	require.NoError(t, err)
	acme = view.Organizations[0]
	assert.True(t, acme.Offline)
	assert.Equal(t, c.at.Add(-time.Hour), *acme.FetchedAt)
	assert.False(t, acme.Decisions[1].Allow)
}

func TestViewMarksWhatWasNeverFetched(t *testing.T) {
	p := &platform{err: errors.New("offline")}
	svc, _ := setup(t, p, shown{"ann": {"acme"}})

	view, err := svc.View(t.Context(), "ann", []orgpolicy.Check{{Action: orgpolicy.ToolCall, Target: "files"}})
	require.NoError(t, err)
	require.Len(t, view.Organizations, 1)
	assert.True(t, view.Organizations[0].Offline)
	assert.Nil(t, view.Organizations[0].FetchedAt)
	assert.False(t, view.Organizations[0].Decisions[0].Known)
}
