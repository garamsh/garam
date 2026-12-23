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
	// names are the bot names the platform was asked about.
	names   []string
	account string
	// asking runs while the platform is asked.
	asking func()
	// reply changes the answers before they are returned.
	reply func([]orgpolicy.Answer) []orgpolicy.Answer
}

func (p *platform) Account(context.Context) (string, error) { return p.account, nil }

func (p *platform) CheckBot(_ context.Context, org, name string, checks []orgpolicy.Check) ([]orgpolicy.Answer, error) {
	p.asked++
	p.names = append(p.names, name)
	if p.asking != nil {
		p.asking()
	}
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

// registered maps a local bot to the organization it is registered
// with; the name the organization holds it by is "slug-" and the bot.
type registered map[string]string

func (r registered) Registration(_ context.Context, bot string) (string, string, bool, error) {
	org, ok := r[bot]
	return org, "slug-" + bot, ok, nil
}

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func setup(t *testing.T, p *platform, s registered, options ...orgpolicy.Option) (orgpolicy.Service, *clock) {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	c := &clock{at: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	return orgpolicy.NewService(p, s, sqlite.New(db), c.now, options...), c
}

func TestDecideAsksThePlatformForABotOfAnOrganization(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"acme": {"evil.example"}}}
	svc, c := setup(t, p, registered{"ann": "acme"})

	allowed, err := svc.Decide(t.Context(), "ann", orgpolicy.SiteReach, "good.example")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{Covered: true, Allow: true, Until: c.at.Add(orgpolicy.DefaultMaxAge)}, allowed)

	denied, err := svc.Decide(t.Context(), "ann", orgpolicy.SiteReach, "evil.example")
	require.NoError(t, err)
	assert.True(t, denied.Covered)
	assert.False(t, denied.Allow)
}

func TestDecideCoversNothingForABotNoOrganizationHolds(t *testing.T) {
	p := &platform{unknown: map[string]bool{"acme": true}}
	svc, _ := setup(t, p, registered{"ann": "acme"})

	d, err := svc.Decide(t.Context(), "loner", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.False(t, d.Covered)
}

func TestDecideDeniesWhereTheOrganizationDoesNotKnowTheBot(t *testing.T) {
	p := &platform{account: "me"}
	svc, c := setup(t, p, registered{"ann": "acme"})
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
			svc, _ := setup(t, p, registered{"ann": "acme"})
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
	svc, _ := setup(t, p, registered{"ann": "acme"})
	checks := []orgpolicy.Check{
		{Action: orgpolicy.SiteReach, Target: "good.example"},
		{Action: orgpolicy.SiteReach, Target: "evil.example"},
	}
	view, err := svc.View(t.Context(), "ann", checks)
	require.NoError(t, err)
	assert.Equal(t, []orgpolicy.Verdict{
		{Check: checks[0], Known: true, Allow: true},
		{Check: checks[1], Known: true, Allow: false, Reason: "the organization acme denies this"},
	}, view.Organizations[0].Decisions)
}

func TestTheCacheBelongsToTheAccountThatFetchedIt(t *testing.T) {
	p := &platform{account: "ada", denied: map[string][]string{"acme": {"files"}}}
	svc, c := setup(t, p, registered{"ann": "acme"})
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
	assert.Contains(t, d.Reason, "no current decision")
}

func TestForgetDropsDecisionsSoOfflineDeniesAgain(t *testing.T) {
	for name, forget := range map[string]string{"sign-out and sign-in": "", "leaving the organization": "acme"} {
		t.Run(name, func(t *testing.T) {
			p := &platform{account: "ada"}
			svc, c := setup(t, p, registered{"ann": "acme"})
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
	svc, c := setup(t, p, registered{"ann": "acme"})
	_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	require.NoError(t, svc.Forget(t.Context(), "beta"))
	p.err = errors.New("offline")
	c.at = c.at.Add(time.Hour)
	d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.True(t, d.Allow)
}

func TestDecideAsksForTheRegisteredBotByTheNameTheOrganizationHoldsIt(t *testing.T) {
	p := &platform{account: "me"}
	svc, _ := setup(t, p, registered{"ann": "acme"})

	_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.Equal(t, []string{"slug-ann"}, p.names)
}

func TestDecideBindsAPersonalBotToNoOrganization(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"acme": {"files"}}}
	svc, _ := setup(t, p, registered{"ann": "acme"})

	d, err := svc.Decide(t.Context(), "owners-bot", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{}, d)
	view, err := svc.View(t.Context(), "owners-bot", []orgpolicy.Check{{Action: orgpolicy.ToolCall, Target: "files"}})
	require.NoError(t, err)
	assert.Empty(t, view.Organizations)
	assert.Zero(t, p.asked)
}

func TestDecideKeepsAFetchedDecisionForAMinute(t *testing.T) {
	p := &platform{account: "me"}
	svc, c := setup(t, p, registered{"ann": "acme"})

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
	svc, c := setup(t, p, registered{"ann": "acme"})
	_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	_, err = svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
	require.NoError(t, err)

	until := c.at.Add(orgpolicy.DefaultMaxAge)
	p.err = errorx.New(errorx.KindUnavailable, "offline")
	c.at = c.at.Add(time.Hour)

	denied, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{Covered: true, Reason: "the organization acme denies this"}, denied)
	allowed, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{Covered: true, Allow: true, Until: until}, allowed, "it is no newer for being used")
}

// silent is a platform that answers nothing until its caller gives up.
type silent struct{ *platform }

func (silent) Account(ctx context.Context) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

// What waits for a decision may have its own time end first, and gets
// the answer without garam all the same.
func TestDecideAnswersFromWhatIsKeptWhereThePlatformDoesNotAnswer(t *testing.T) {
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	c := &clock{at: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	bots := registered{"ann": "acme"}
	answering := &platform{account: "me"}
	_, err = orgpolicy.NewService(answering, bots, sqlite.New(db), c.now).Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
	require.NoError(t, err)
	until := c.at.Add(orgpolicy.DefaultMaxAge)

	for name, tt := range map[string]struct {
		asks, caller time.Duration
		callerEnds   bool
	}{
		"one asking ends by itself": {20 * time.Millisecond, 5 * time.Second, false},
		"its caller's time ends":    {5 * time.Second, 200 * time.Millisecond, true},
	} {
		t.Run(name, func(t *testing.T) {
			svc := orgpolicy.NewService(silent{answering}, bots, sqlite.New(db), c.now, orgpolicy.WithAskLimit(tt.asks))
			decide := func(at time.Time) orgpolicy.Decision {
				c.at = at
				ctx, cancel := context.WithTimeout(t.Context(), tt.caller)
				defer cancel()
				d, err := svc.Decide(ctx, "ann", orgpolicy.ToolCall, "notes")
				require.NoError(t, err)
				assert.Equal(t, tt.callerEnds, ctx.Err() != nil)
				return d
			}
			assert.Equal(t, orgpolicy.Decision{Covered: true, Allow: true, Until: until}, decide(until))
			late := decide(until.Add(time.Second))
			assert.True(t, late.Covered)
			assert.False(t, late.Allow)
		})
	}
}

func TestDecideDeniesOfflineWhereNoDecisionWasFetched(t *testing.T) {
	p := &platform{account: "me", err: errors.New("offline")}
	svc, _ := setup(t, p, registered{"ann": "acme"})

	d, err := svc.Decide(t.Context(), "ann", orgpolicy.SecretUse, "key")
	require.NoError(t, err)
	assert.True(t, d.Covered)
	assert.False(t, d.Allow)
	assert.Contains(t, d.Reason, "no current decision")
}

func TestViewShowsEachDecisionWithItsTime(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"acme": {"evil.example"}}}
	svc, c := setup(t, p, registered{"ann": "acme"})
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
		{Check: checks[1], Known: true, Allow: false, Reason: "the organization acme denies this"},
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
	svc, _ := setup(t, p, registered{"ann": "acme"})

	view, err := svc.View(t.Context(), "ann", []orgpolicy.Check{{Action: orgpolicy.ToolCall, Target: "files"}})
	require.NoError(t, err)
	require.Len(t, view.Organizations, 1)
	assert.True(t, view.Organizations[0].Offline)
	assert.Nil(t, view.Organizations[0].FetchedAt)
	assert.False(t, view.Organizations[0].Decisions[0].Known)
}

func TestADenialCarriesTheReasonTheTabShows(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"acme": {"files"}}}
	svc, _ := setup(t, p, registered{"ann": "acme"})
	check := orgpolicy.Check{Action: orgpolicy.ToolCall, Target: "files"}

	d, err := svc.Decide(t.Context(), "ann", check.Action, check.Target)
	require.NoError(t, err)
	view, err := svc.View(t.Context(), "ann", []orgpolicy.Check{check})
	require.NoError(t, err)

	assert.Equal(t, "the organization acme denies this", d.Reason)
	assert.Equal(t, d.Reason, view.Organizations[0].Decisions[0].Reason)

	allowed, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
	require.NoError(t, err)
	assert.Empty(t, allowed.Reason)
}

func TestTheReasonSaysWhenNoDecisionIsHeldOrTheBotIsUnknown(t *testing.T) {
	check := orgpolicy.Check{Action: orgpolicy.ToolCall, Target: "files"}

	offline := &platform{account: "me", err: errors.New("offline")}
	svc, _ := setup(t, offline, registered{"ann": "acme"})
	d, err := svc.Decide(t.Context(), "ann", check.Action, check.Target)
	require.NoError(t, err)
	view, err := svc.View(t.Context(), "ann", []orgpolicy.Check{check})
	require.NoError(t, err)
	assert.Contains(t, d.Reason, "acme")
	assert.Equal(t, d.Reason, view.Organizations[0].Decisions[0].Reason)

	unknown := &platform{account: "me", unknown: map[string]bool{"acme": true}}
	svc, _ = setup(t, unknown, registered{"ann": "acme"})
	d, err = svc.Decide(t.Context(), "ann", check.Action, check.Target)
	require.NoError(t, err)
	view, err = svc.View(t.Context(), "ann", []orgpolicy.Check{check})
	require.NoError(t, err)
	assert.Contains(t, d.Reason, "does not know this bot")
	assert.Equal(t, d.Reason, view.Organizations[0].Decisions[0].Reason)
}

func TestViewInsideTheBoundShowsTheCachedDecisionAndItsTime(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"acme": {"evil.example"}}}
	svc, c := setup(t, p, registered{"ann": "acme"})
	checks := []orgpolicy.Check{{Action: orgpolicy.SiteReach, Target: "evil.example"}}

	first, err := svc.View(t.Context(), "ann", checks)
	require.NoError(t, err)
	fetched := c.at
	assert.Equal(t, 1, p.asked)

	c.at = c.at.Add(30 * time.Second)
	for range 3 {
		again, err := svc.View(t.Context(), "ann", checks)
		require.NoError(t, err)
		assert.Equal(t, first, again)
		assert.Equal(t, fetched, *again.Organizations[0].FetchedAt)
	}
	assert.Equal(t, 1, p.asked, "a refresh inside the bound asks nothing")

	c.at = c.at.Add(time.Minute)
	later, err := svc.View(t.Context(), "ann", checks)
	require.NoError(t, err)
	assert.Equal(t, 2, p.asked)
	assert.Equal(t, c.at, *later.Organizations[0].FetchedAt)
}

func TestViewAsksOnlyForWhatIsNotFresh(t *testing.T) {
	p := &platform{account: "me"}
	svc, _ := setup(t, p, registered{"ann": "acme"})
	known := orgpolicy.Check{Action: orgpolicy.ToolCall, Target: "files"}
	_, err := svc.Decide(t.Context(), "ann", known.Action, known.Target)
	require.NoError(t, err)

	view, err := svc.View(t.Context(), "ann", []orgpolicy.Check{known, {Action: orgpolicy.ToolCall, Target: "notes"}})
	require.NoError(t, err)
	assert.Equal(t, 2, p.asked)
	assert.True(t, view.Organizations[0].Decisions[0].Known)
	assert.True(t, view.Organizations[0].Decisions[1].Known)
}

func TestOfflineDecisionsStandOnlyWithinTheMaxAge(t *testing.T) {
	p := &platform{account: "me", denied: map[string][]string{"acme": {"files"}}}
	svc, c := setup(t, p, registered{"ann": "acme"}, orgpolicy.WithMaxAge(6*time.Hour))
	for _, target := range []string{"files", "notes"} {
		_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, target)
		require.NoError(t, err)
	}
	p.err = errors.New("offline")

	c.at = c.at.Add(6 * time.Hour)
	allowed, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "notes")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{Covered: true, Allow: true, Until: c.at}, allowed, "at the max age the decision still stands")

	c.at = c.at.Add(time.Second)
	for _, target := range []string{"files", "notes"} {
		d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, target)
		require.NoError(t, err)
		assert.True(t, d.Covered)
		assert.False(t, d.Allow, "past the max age %s is denied as if none was fetched", target)
		assert.Contains(t, d.Reason, "no current decision")
	}

	view, err := svc.View(t.Context(), "ann", []orgpolicy.Check{{Action: orgpolicy.ToolCall, Target: "notes"}})
	require.NoError(t, err)
	assert.True(t, view.Organizations[0].Offline)
	assert.False(t, view.Organizations[0].Decisions[0].Known)
	assert.False(t, view.Organizations[0].Decisions[0].Allow)
	assert.Nil(t, view.Organizations[0].FetchedAt)
}

func TestTheMaxAgeDoesNotDenyWhileThePlatformAnswers(t *testing.T) {
	p := &platform{account: "me"}
	svc, c := setup(t, p, registered{"ann": "acme"}, orgpolicy.WithMaxAge(time.Hour))
	_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)

	c.at = c.at.Add(48 * time.Hour)
	d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.Equal(t, orgpolicy.Decision{Covered: true, Allow: true, Until: c.at.Add(time.Hour)}, d)
}

func TestTheMaxAgeDefaultsWhereNoneIsSet(t *testing.T) {
	p := &platform{account: "me"}
	svc, c := setup(t, p, registered{"ann": "acme"}, orgpolicy.WithMaxAge(0))
	_, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	p.err = errors.New("offline")

	c.at = c.at.Add(orgpolicy.DefaultMaxAge)
	d, err := svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.True(t, d.Allow)

	c.at = c.at.Add(time.Second)
	d, err = svc.Decide(t.Context(), "ann", orgpolicy.ToolCall, "files")
	require.NoError(t, err)
	assert.False(t, d.Allow)
}

// An allow asked for as one person is not the one's who signed in before it
// was answered.
func TestDecide_KeepsNoAnswerAcrossAChangeOfTheAccount(t *testing.T) {
	for name, change := range map[string]func(*platform, orgpolicy.Service){
		"another is signed in": func(p *platform, _ orgpolicy.Service) { p.account = "bo" },
		"the decisions were dropped": func(_ *platform, svc orgpolicy.Service) {
			require.NoError(t, svc.Forget(t.Context(), ""))
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := &platform{account: "me"}
			svc, _ := setup(t, p, registered{"ann": "acme"})
			p.asking = func() { p.asking = nil; change(p, svc) }

			first, err := svc.Decide(t.Context(), "ann", orgpolicy.SecretUse, "key")
			require.NoError(t, err)
			assert.False(t, first.Allow)

			p.denied = map[string][]string{"acme": {"key"}}
			next, err := svc.Decide(t.Context(), "ann", orgpolicy.SecretUse, "key")
			require.NoError(t, err)
			assert.False(t, next.Allow, "it is asked for again")
			assert.Equal(t, 2, p.asked)
		})
	}
}
