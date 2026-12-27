package administration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/administration"
)

type account struct {
	administration.Rules
	oversight
	signedIn bool
	policies []administration.Policy
	clusters []administration.Cluster
	bots     []administration.Bot
	asked    []administration.Check
	err      error
}

func (a *account) SignedIn(context.Context) bool { return a.signedIn }

func (a *account) Policies(context.Context, string) ([]administration.Policy, error) {
	return a.policies, a.err
}

func (a *account) Check(_ context.Context, _ string, checks []administration.Check) ([]administration.Decision, error) {
	a.asked = checks
	out := []administration.Decision{}
	for _, c := range checks {
		out = append(out, administration.Decision{Check: c, Decision: "allow"})
	}
	return out, a.err
}

func (a *account) Clusters(context.Context, string) ([]administration.Cluster, error) {
	return a.clusters, a.err
}

func (a *account) Bots(context.Context, string) ([]administration.Bot, error) {
	return a.bots, a.err
}

func TestPolicies_AreOrderedByName(t *testing.T) {
	a := &account{signedIn: true, policies: []administration.Policy{{Name: "zeta"}, {Name: "alpha"}}}

	got, err := administration.NewService(a).Policies(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []administration.Policy{{Name: "alpha"}, {Name: "zeta"}}, got)
}

func TestCheck_AnswersADecisionForEachCheckInOrder(t *testing.T) {
	a := &account{signedIn: true}
	checks := []administration.Check{{Action: "iam:org.invite"}, {Action: "iam:group.read", ResourceType: "group", Resource: "eng"}}

	got, err := administration.NewService(a).Check(t.Context(), "acme", checks)

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, checks, a.asked)
	assert.Equal(t, "iam:group.read", got[1].Action)
	assert.Equal(t, "allow", got[1].Decision)
}

func TestCheck_WithNothingToAskAsksNothing(t *testing.T) {
	a := &account{signedIn: true}

	got, err := administration.NewService(a).Check(t.Context(), "acme", nil)

	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Nil(t, a.asked)
}

func TestComputers_AreTheClustersAndTheBotsEachByName(t *testing.T) {
	a := &account{
		signedIn: true,
		clusters: []administration.Cluster{{Name: "b"}, {Name: "a"}},
		bots:     []administration.Bot{{Name: "y"}, {Name: "x"}},
	}

	got, err := administration.NewService(a).Computers(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []administration.Cluster{{Name: "a"}, {Name: "b"}}, got.Clusters)
	assert.Equal(t, []administration.Bot{{Name: "x"}, {Name: "y"}}, got.Bots)
}

func TestService_NeedsASignedInAccount(t *testing.T) {
	s := administration.NewService(&account{})

	_, err := s.Policies(t.Context(), "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = s.Check(t.Context(), "acme", []administration.Check{{Action: "iam:org.read"}})
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = s.Computers(t.Context(), "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
}

func TestService_AnswersTheAccountsRefusalAndNoPartialList(t *testing.T) {
	refused := errors.New("refused")
	s := administration.NewService(&account{signedIn: true, err: refused, clusters: []administration.Cluster{{Name: "a"}}})

	policies, err := s.Policies(t.Context(), "acme")
	assert.ErrorIs(t, err, refused)
	assert.Nil(t, policies)
	computers, err := s.Computers(t.Context(), "acme")
	assert.ErrorIs(t, err, refused)
	assert.Empty(t, computers.Clusters)
}
