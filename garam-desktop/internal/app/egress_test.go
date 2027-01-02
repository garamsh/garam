package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

type listed struct {
	registeredbot.Service
	all []registeredbot.Registration
}

func (l listed) List(context.Context) ([]registeredbot.Registration, error) { return l.all, nil }

// viewing answers View from what an organization denies, and an empty
// view for a bot no organization binds.
type viewing struct {
	orgpolicy.Service
	denies map[string][]string
}

func (v viewing) View(_ context.Context, bot string, checks []orgpolicy.Check) (orgpolicy.View, error) {
	denied, bound := v.denies[bot]
	if !bound {
		return orgpolicy.View{Organizations: []orgpolicy.Organization{}}, nil
	}
	o := orgpolicy.Organization{ID: "acme"}
	for _, c := range checks {
		o.Decisions = append(o.Decisions, orgpolicy.Verdict{Check: c, Known: true, Allow: !contains(denied, c.Target)})
	}
	return orgpolicy.View{Organizations: []orgpolicy.Organization{o}}, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

type narrowing struct {
	hosts  map[string][]string
	screen map[string][]string
	narrow map[string][]string
	// forbid holds the connectors last declared forbidden for each bot, and order what was done to it.
	forbid map[string][]string
	order  []string
	err    error
	// sides are the side bots of each bot, and side what was refused to each.
	sides map[string][]place.Side
	side  map[string][]string
}

func (n *narrowing) SidesOf(_ context.Context, bot string) ([]place.Side, error) {
	return n.sides[bot], nil
}

func (n *narrowing) NarrowSide(_ context.Context, name string, denied []string) error {
	if n.side == nil {
		n.side = map[string][]string{}
	}
	n.side[name] = denied
	n.order = append(n.order, "narrow side "+name)
	return nil
}

func (n *narrowing) ForbidToolCalls(_ context.Context, name string, connectors []string) error {
	if n.forbid == nil {
		n.forbid = map[string][]string{}
	}
	n.forbid[name] = connectors
	n.order = append(n.order, "forbid "+name)
	return nil
}

func (n *narrowing) Halt(_ context.Context, name string) error {
	if _, ok := n.hosts[name]; !ok {
		return place.ErrNotFound
	}
	n.order = append(n.order, "halt "+name)
	return nil
}

func (n *narrowing) Unnarrow(_ context.Context, name string) error {
	n.order = append(n.order, "unnarrow "+name)
	return nil
}

func (n *narrowing) Describe(_ context.Context, name string) (place.Described, error) {
	hosts, ok := n.hosts[name]
	if !ok {
		return place.Described{}, place.ErrNotFound
	}
	d := place.Described{Name: name}
	d.Settings.Environment.Internet = hosts
	d.ScreenHosts = n.screen[name]
	return d, nil
}

func (n *narrowing) NarrowEgress(_ context.Context, name string, denied []string) error {
	if n.err != nil {
		return n.err
	}
	n.narrow[name] = denied
	n.order = append(n.order, "narrow "+name)
	return nil
}

func TestEgressNarrower_DeniesTheHostsTheOrganizationDeniesOfARegisteredBotAlone(t *testing.T) {
	active := func(name, bot string) registeredbot.Registration {
		return registeredbot.Registration{Name: name, Bot: bot, State: registeredbot.StateActive}
	}
	p := &narrowing{
		hosts:  map[string][]string{"reg": {"github.com", "paste.example"}, "personal": {"paste.example"}},
		narrow: map[string][]string{},
	}
	registered := listed{all: []registeredbot.Registration{
		active("Reviewer", "reg"),
		active("Not yet made", "missing"),
		{Name: "Waiting", Bot: "waiting", State: registeredbot.StateRequested},
		{Name: "Ended", Bot: "gone", State: registeredbot.StateEnded},
	}}
	// "personal" is no registered bot: no registration lists it, so it is
	// never asked, and an organization that denies its sites binds it not.
	decisions := viewing{denies: map[string][]string{"reg": {"paste.example"}, "personal": {"paste.example"}}}

	require.NoError(t, app.NewEgressNarrower(registered, decisions, p).Narrow(t.Context()))

	assert.Equal(t, map[string][]string{"reg": {"paste.example"}}, p.narrow)
}

func TestEgressNarrower_DeniesAHostNoDecisionStandsFor(t *testing.T) {
	p := &narrowing{hosts: map[string][]string{"reg": {"github.com"}}, narrow: map[string][]string{}}
	registered := listed{all: []registeredbot.Registration{{Name: "Reviewer", Bot: "reg", State: registeredbot.StateActive}}}

	require.NoError(t, app.NewEgressNarrower(registered, offline{}, p).Narrow(t.Context()))

	assert.Equal(t, map[string][]string{"reg": {"github.com"}}, p.narrow,
		"offline with none fetched, the host the organization could cover is not declared")
}

// offline answers the decisions as a PC that cannot reach garam.sh and
// holds none: not known, so denied.
type offline struct{ orgpolicy.Service }

func (offline) View(_ context.Context, _ string, checks []orgpolicy.Check) (orgpolicy.View, error) {
	o := orgpolicy.Organization{ID: "acme", Offline: true}
	for _, c := range checks {
		o.Decisions = append(o.Decisions, orgpolicy.Verdict{Check: c})
	}
	return orgpolicy.View{Organizations: []orgpolicy.Organization{o}}, nil
}

func TestEgressNarrower_OneBotsFailureDoesNotStopTheOthers(t *testing.T) {
	p := &narrowing{hosts: map[string][]string{"a": {"x.example"}, "b": {"x.example"}}, narrow: map[string][]string{}, err: errors.New("daemon busy")}
	registered := listed{all: []registeredbot.Registration{
		{Name: "A", Bot: "a", State: registeredbot.StateActive}, {Name: "B", Bot: "b", State: registeredbot.StateActive},
	}}
	decisions := viewing{denies: map[string][]string{"a": nil, "b": nil}}

	err := app.NewEgressNarrower(registered, decisions, p).Narrow(t.Context())

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"A"`)
	assert.Contains(t, err.Error(), `"B"`)
}

// failing is a policy service whose View errors.
type failing struct{ orgpolicy.Service }

func (failing) View(context.Context, string, []orgpolicy.Check) (orgpolicy.View, error) {
	return orgpolicy.View{}, errors.New("the policy cannot be read")
}

func TestEgressNarrower_AnErrorReadingTheDecisionsDeclaresNoHost(t *testing.T) {
	p := &narrowing{hosts: map[string][]string{"reg": {"github.com", "paste.example"}}, narrow: map[string][]string{}}
	registered := listed{all: []registeredbot.Registration{{Name: "Reviewer", Bot: "reg", State: registeredbot.StateActive}}}

	require.NoError(t, app.NewEgressNarrower(registered, failing{}, p).Narrow(t.Context()))

	assert.Equal(t, map[string][]string{"reg": {"github.com", "paste.example"}}, p.narrow,
		"whatever keeps the decision from being read, every host is left out")
}

func TestEgressNarrower_AsksTheDecisionOfAScreenTargetsHostsToo(t *testing.T) {
	p := &narrowing{
		hosts:  map[string][]string{"reg": {"github.com"}},
		screen: map[string][]string{"reg": {"github.com", "news.example", "ads.example"}},
		narrow: map[string][]string{},
	}
	registered := listed{all: []registeredbot.Registration{{Name: "Reviewer", Bot: "reg", State: registeredbot.StateActive}}}
	decisions := viewing{denies: map[string][]string{"reg": {"ads.example"}}}

	require.NoError(t, app.NewEgressNarrower(registered, decisions, p).Narrow(t.Context()))

	assert.Equal(t, map[string][]string{"reg": {"ads.example"}}, p.narrow,
		"a host only a screen target names is asked about, and github.com is asked once")
}

func TestEgressNarrower_OfflineDeniesAScreenTargetsHostsAsItDoesTheWorkspaces(t *testing.T) {
	p := &narrowing{
		hosts:  map[string][]string{"reg": {"github.com"}},
		screen: map[string][]string{"reg": {"news.example"}},
		narrow: map[string][]string{},
	}
	registered := listed{all: []registeredbot.Registration{{Name: "Reviewer", Bot: "reg", State: registeredbot.StateActive}}}

	require.NoError(t, app.NewEgressNarrower(registered, offline{}, p).Narrow(t.Context()))

	assert.Equal(t, map[string][]string{"reg": {"github.com", "news.example"}}, p.narrow)
}

func TestEgressNarrower_ForbidsTheScreenTheOrganizationForbidsBeforeItNarrowsAnything(t *testing.T) {
	p := &narrowing{hosts: map[string][]string{"reg": {"github.com"}, "free": {"github.com"}}, narrow: map[string][]string{}}
	registered := listed{all: []registeredbot.Registration{
		{Name: "Reviewer", Bot: "reg", State: registeredbot.StateActive},
		{Name: "Free", Bot: "free", State: registeredbot.StateActive},
	}}
	decisions := viewing{denies: map[string][]string{"reg": {"screen-browser"}, "free": {"mail"}}}

	require.NoError(t, app.NewEgressNarrower(registered, decisions, p).Narrow(t.Context()))

	assert.Equal(t, map[string][]string{"reg": {"screen-browser"}, "free": nil}, p.forbid,
		"the organization's forbid is declared, and a bot it does not name is declared none")
	assert.Equal(t, []string{"forbid reg", "narrow reg", "forbid free", "narrow free"}, p.order,
		"a forbid is a stop: it is declared at once, and not after the narrowing that waits for the task")
}

func TestEgressNarrower_ForbidsTheScreenWhereNoDecisionCanBeRead(t *testing.T) {
	p := &narrowing{hosts: map[string][]string{"reg": {"github.com"}}, narrow: map[string][]string{}}
	registered := listed{all: []registeredbot.Registration{{Name: "Reviewer", Bot: "reg", State: registeredbot.StateActive}}}

	require.NoError(t, app.NewEgressNarrower(registered, offline{}, p).Narrow(t.Context()))
	assert.Equal(t, []string{"screen-browser"}, p.forbid["reg"], "offline with none fetched, the screen is not left open")

	failing := &narrowing{hosts: map[string][]string{"reg": {"github.com"}}, narrow: map[string][]string{}}
	require.NoError(t, app.NewEgressNarrower(registered, unreadable{}, failing).Narrow(t.Context()))
	assert.Equal(t, []string{"screen-browser"}, failing.forbid["reg"], "a decision that cannot be read forbids it")
}

// unreadable answers no decision at all.
type unreadable struct{ orgpolicy.Service }

func (unreadable) View(context.Context, string, []orgpolicy.Check) (orgpolicy.View, error) {
	return orgpolicy.View{}, errors.New("the platform cannot be reached")
}

func TestEgressNarrower_NarrowsALeadsWorkersBeforeTheLead(t *testing.T) {
	p := &narrowing{
		hosts:  map[string][]string{"reg": {"github.com", "paste.example"}},
		narrow: map[string][]string{},
		sides: map[string][]place.Side{"reg": {
			{Name: "worker-1", Of: "reg", Kind: place.SideWorker},
			{Name: "chat-1", Of: "reg", Kind: place.SideChat},
		}},
	}
	registered := listed{all: []registeredbot.Registration{{Name: "Reviewer", Bot: "reg", State: registeredbot.StateActive}}}
	decisions := viewing{denies: map[string][]string{"reg": {"paste.example"}}}

	require.NoError(t, app.NewEgressNarrower(registered, decisions, p).Narrow(t.Context()))

	assert.Equal(t, map[string][]string{"worker-1": {"paste.example"}}, p.side)
	assert.Equal(t, []string{"forbid reg", "narrow side worker-1", "narrow reg"}, p.order)
}

func TestEgressNarrower_NarrowsAWorkerAsItIsDeclaredOfARegisteredBotAlone(t *testing.T) {
	p := &narrowing{hosts: map[string][]string{"reg": {"github.com", "paste.example"}, "personal": {"paste.example"}}}
	registered := listed{all: []registeredbot.Registration{{Name: "Reviewer", Bot: "reg", State: registeredbot.StateActive}}}
	narrower := app.NewEgressNarrower(registered, viewing{denies: map[string][]string{"reg": {"paste.example"}}}, p)

	require.NoError(t, narrower.NarrowWorker(t.Context(), "reg", "worker-1"))
	require.NoError(t, narrower.NarrowWorker(t.Context(), "personal", "worker-2"))

	assert.Equal(t, map[string][]string{"worker-1": {"paste.example"}}, p.side)
}
