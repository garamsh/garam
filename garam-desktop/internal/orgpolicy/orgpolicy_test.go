package orgpolicy_test

import (
	"context"
	"errors"
	"slices"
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
	account string
	// reply changes the answers before they are returned.
	reply func([]orgpolicy.Answer) []orgpolicy.Answer
}

func (p *platform) Account(context.Context) (string, error) { return p.account, nil }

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
	if p.reply != nil {
		out = p.reply(out)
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
	p := &platform{account: "me", denied: map[string][]string{"acme": {"evil.example"}}}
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

	d, err := svc.Decide(t.Context(), "loner", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.False(t, d.Covered)
}

func TestDecideDeniesWhereTheOrganizationDoesNotKnowTheBot(t *testing.T) {
	p := &platform{account: "me"}
	svc, c := setup(t, p, shown{"ann": {"acme"}})
	allowed, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	require.True(t, allowed.Allow)

	// The organization stops knowing the bot: its last allow is not kept.
	p.unknown = map[string]bool{"acme": true}
	c.at = c.at.Add(time.Hour)
	d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.True(t, d.Covered)
	assert.False(t, d.Allow)
	assert.Contains(t, d.Reason, "does not know this bot")

	view, err := svc.View(t.Context(), "ann", []orgpolicy.Check{{Action: orgpolicy.ToolCall, Target: "files"}})
	require.NoError(t, err)
	require.Len(t, view.Organizations, 1)
	assert.True(t, view.Organizations[0].Unknown)
	assert.False(t, view.Organizations[0].Decisions[0].Allow)
}

func TestDecideDeniesAnAnswerThatIsNotTheQuestions(t *testing.T) {
	asked := orgpolicy.Check{Action: orgpolicy.ToolCall, Target: "files"}
	for name, reply := range map[string]func([]orgpolicy.Answer) []orgpolicy.Answer{
		"another target": func(a []orgpolicy.Answer) []orgpolicy.Answer {
			return []orgpolicy.Answer{{Check: orgpolicy.Check{Action: orgpolicy.ToolCall, Target: "notes"}, Allow: true}}
		},
		"another action": func(a []orgpolicy.Answer) []orgpolicy.Answer {
			return []orgpolicy.Answer{{Check: orgpolicy.Check{Action: orgpolicy.SiteReach, Target: "files"}, Allow: true}}
		},
		"none": func([]orgpolicy.Answer) []orgpolicy.Answer { return nil },
		"an extra one": func(a []orgpolicy.Answer) []orgpolicy.Answer {
			return append(a, orgpolicy.Answer{Check: orgpolicy.Check{Action: orgpolicy.ToolCall, Target: "notes"}, Allow: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := &platform{account: "me", reply: reply}
			svc, _ := setup(t, p, shown{"ann": {"acme"}})
			d, err := svc.Decide(t.Context(), "ann", asked.Action, asked.Target)
			require.NoError(t, err)
			assert.True(t, d.Covered)
			assert.False(t, d.Allow)
			// Nothing was kept under either key.
			p.reply = nil
			p.err = errors.New("offline")
			d, err = svc.Decide(t.Context(), "ann", asked.Action, asked.Target)
			require.NoError(t, err)
			assert.False(t, d.Allow)
			d, err = svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
			require.NoError(t, err)
			assert.False(t, d.Allow)
		})
	}
}

func TestDecideMatchesAnswersToQuestionsByIdentity(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"acme": {"evil.example"}}, reply: func(a []orgpolicy.Answer) []orgpolicy.Answer {
		slices.Reverse(a)
		return a
	}}
	svc, _ := setup(t, p, shown{"ann": {"acme"}})
	checks := []orgpolicy.Check{
		{Action: orgpolicy.SiteReach, Target: "good.example"},
		{Action: orgpolicy.SiteReach, Target: "evil.example"},
	}
	view, err := svc.View(t.Context(), "ann", checks)
	require.NoError(t, err)
	assert.Equal(t, []orgpolicy.Verdict{
		{Check: checks[0], Known: true, Allow: true},
		{Check: checks[1], Known: true, Allow: false},
	}, view.Organizations[0].Decisions)
}

func TestTheCacheBelongsToTheAccountThatFetchedIt(t *testing.T) {
	p := &platform{account: "ada", denied: map[string][]string{"acme": {"files"}}}
	svc, c := setup(t, p, shown{"ann": {"acme"}})
	d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	require.False(t, d.Allow)

	// Another person signs in, for whom files is allowed, then loses
	// contact: nothing of Ada's decision stands for them.
	p.account, p.denied = "bo", nil
	c.at = c.at.Add(time.Hour)
	d, err = svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
	require.NoError(t, err)
	require.True(t, d.Allow)
	p.err = errors.New("offline")
	d, err = svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.False(t, d.Allow, "Ada's decision on files is not kept for Bo, so none was fetched")
	assert.Contains(t, d.Reason, "was fetched")
}

func TestForgetDropsDecisionsSoOfflineDeniesAgain(t *testing.T) {
	for name, forget := range map[string]string{"sign-out and sign-in": "", "leaving the organization": "acme"} {
		t.Run(name, func(t *testing.T) {
			p := &platform{account: "ada"}
			svc, c := setup(t, p, shown{"ann": {"acme"}})
			d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
			require.NoError(t, err)
			require.True(t, d.Allow)

			require.NoError(t, svc.Forget(t.Context(), forget))
			p.err = errors.New("offline")
			c.at = c.at.Add(time.Hour)
			d, err = svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
			require.NoError(t, err)
			assert.False(t, d.Allow)
		})
	}
}

func TestForgetAnotherOrganizationKeepsTheDecisions(t *testing.T) {
	p := &platform{account: "ada"}
	svc, c := setup(t, p, shown{"ann": {"acme"}})
	_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	require.NoError(t, svc.Forget(t.Context(), "beta"))
	p.err = errors.New("offline")
	c.at = c.at.Add(time.Hour)
	d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.True(t, d.Allow)
}

func TestDecideDeniesWhereOneOfTheOrganizationsDenies(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"beta": {"files"}}}
	svc, _ := setup(t, p, shown{"ann": {"acme", "beta"}})

	d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.True(t, d.Covered)
	assert.False(t, d.Allow)
}

func TestDecideKeepsAFetchedDecisionForAMinute(t *testing.T) {
	p := &platform{account: "me"}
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
	p := &platform{account: "me", denied: map[string][]string{"acme": {"files"}}}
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
	p := &platform{account: "me", err: errors.New("offline")}
	svc, _ := setup(t, p, shown{"ann": {"acme"}})

	d, err := svc.Decide(t.Context(), "ann", orgpolicy.SecretUse, "key")
	require.NoError(t, err)
	assert.True(t, d.Covered)
	assert.False(t, d.Allow)
	assert.Contains(t, d.Reason, "was fetched")
}

func TestViewShowsEachDecisionWithItsTime(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"acme": {"evil.example"}}}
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
	p := &platform{account: "me", err: errors.New("offline")}
	svc, _ := setup(t, p, shown{"ann": {"acme"}})

	view, err := svc.View(t.Context(), "ann", []orgpolicy.Check{{Action: orgpolicy.ToolCall, Target: "files"}})
	require.NoError(t, err)
	require.Len(t, view.Organizations, 1)
	assert.True(t, view.Organizations[0].Offline)
	assert.Nil(t, view.Organizations[0].FetchedAt)
	assert.False(t, view.Organizations[0].Decisions[0].Known)
}
