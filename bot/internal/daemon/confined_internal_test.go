package daemon

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// planned has the guard's records say what the engine last said of the accounts' plans.
func planned(g *LoginGuard, plans map[string]LoginPlan) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for account, plan := range plans {
		key := hostworkspace.ClaudeHarness + "/" + account
		l := *g.loginLocked(key)
		l.Plan = plan
		g.kept.Logins[key] = &l
	}
}

// confinedPlace is twoAccounts with ada confined, whose agent has the members of agent too.
func confinedPlace(t *testing.T, agent string) (s *service, g *LoginGuard, e *loginEngine, second string) {
	t.Helper()
	s, g, e, second = twoAccounts(t)
	s.opts.EngineManaged = func(string) bool { return false }
	confine(t, s, "ada", strings.ReplaceAll(agent, "SECOND", second))

	return s, g, e, second
}

func confine(t *testing.T, s *service, name, agent string) {
	t.Helper()
	_, _, err := s.PutObject(v1alpha1.KindBot, name, []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"`+name+`"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code","confined":true`+agent+`},"permissions":{"egress":[{"host":"api.anthropic.com"}]},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
	require.NoError(t, err)
}

// waitsOf is why a message given to the Bot waits, and why its next piece of work would not be given.
func waitsOf(t *testing.T, s *service, name string) (reason, why string) {
	t.Helper()
	_, _ = s.GiveMessage(name, "m", "hello", nil, nil)

	return reasonOf(t, s, name, "m"), s.LoginWaits(t.Context(), name)
}

func confinedReason(t *testing.T, s *service, name string) string {
	t.Helper()
	entry, err := s.Object(v1alpha1.KindBot, name)
	require.NoError(t, err)

	return entry.ConfinedReason
}

func TestConfined_RunsOnAnAccountOfAPersonalPlanAlone_OBJ11(t *testing.T) {
	const first = accounts.DefaultID
	for name, tt := range map[string]struct {
		agent         string
		first, second LoginPlan
		runs          string // the account, SECOND for the second, and empty for none
		reason        string
	}{
		"the one in use is personal":               {"", LoginPersonal, LoginShared, first, ""},
		"another of the place's is personal":       {"", LoginShared, LoginPersonal, "SECOND", ""},
		"none is":                                  {"", LoginShared, LoginShared, "", v1alpha1.ReasonPlanNotPersonal},
		"the personal one is not in its list":      {`,"accounts":["default"]`, LoginShared, LoginPersonal, "", v1alpha1.ReasonPlanNotPersonal},
		"another of its list is personal":          {`,"accounts":["default","SECOND"]`, LoginShared, LoginPersonal, "SECOND", ""},
		"a plan nobody has heard of is not":        {"", "ultra", LoginShared, "", v1alpha1.ReasonPlanNotPersonal},
		"both are, and the one in use comes first": {"", LoginPersonal, LoginPersonal, first, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s, g, _, second := confinedPlace(t, tt.agent)
			planned(g, map[string]LoginPlan{first: tt.first, second: tt.second})

			account, err := s.EngineAccount("ada")
			reason, why := waitsOf(t, s, "ada")

			assert.Equal(t, tt.reason, reason)
			assert.Equal(t, tt.reason, confinedReason(t, s, "ada"))
			if tt.runs == "" {
				require.ErrorIs(t, err, ErrAuthExhausted)
				assert.Equal(t, confinedMessages[tt.reason], account.Message)
				condition, message := conditionOf(t, s, "ada")
				assert.Equal(t, []string{reasonAuthExhausted, confinedMessages[tt.reason]}, []string{condition, message})
				return
			}
			require.NoError(t, err)
			assert.Equal(t, strings.ReplaceAll(tt.runs, "SECOND", second), account.ID)
			assert.Empty(t, why)
		})
	}
}

// Each piece of work is asked about on the account it is to run on, with the plan of now.
func TestConfined_IsHeldAsItsAccountsPlanChanges_OBJ11(t *testing.T) {
	s, g, _, second := confinedPlace(t, "")
	planned(g, map[string]LoginPlan{accounts.DefaultID: LoginPersonal, second: LoginShared})
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)
	require.Empty(t, s.LoginWaits(t.Context(), "ada"))

	planned(g, map[string]LoginPlan{accounts.DefaultID: LoginShared})
	assert.Equal(t, confinedMessages[v1alpha1.ReasonPlanNotPersonal], s.LoginWaits(t.Context(), "ada"))

	planned(g, map[string]LoginPlan{second: LoginPersonal})
	require.Eventually(t, func() bool { return s.LoginWaits(t.Context(), "ada") == "" }, 5*time.Second, time.Millisecond)
	assert.Equal(t, second, usingOf(s, "ada"))
}

func TestConfined_GoesOnAtALimitWithAPersonalAccountAlone_OBJ11(t *testing.T) {
	s, g, e, second := confinedPlace(t, "")
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	third := e.signIns[2].account
	require.Empty(t, g.Check(t.Context(), hostworkspace.ClaudeHarness, third, ""))
	planned(g, map[string]LoginPlan{accounts.DefaultID: LoginPersonal, second: LoginShared, third: LoginPersonal})
	require.NoError(t, s.SetAccountAuto(true))
	require.NoError(t, s.opts.Accounts.Rest(hostworkspace.ClaudeHarness, accounts.DefaultID, time.Now().Add(time.Hour)))

	account, err := s.EngineAccount("ada")

	require.NoError(t, err)
	assert.Equal(t, third, account.ID)
}

// A record of a daemon that did not ask says nothing, and is asked about, though its file is trusted yet.
func TestConfined_WaitsForAPlanTheEngineHasNotSaid_OBJ11(t *testing.T) {
	s, g, e, second := confinedPlace(t, "")
	planned(g, map[string]LoginPlan{accounts.DefaultID: "", second: LoginShared})
	e.set(func() { e.plans = map[string]LoginPlan{accounts.DefaultID: LoginPersonal} })

	assert.Equal(t, v1alpha1.ReasonEngineUnanswered, confinedReason(t, s, "ada"))

	require.Eventually(t, func() bool { return confinedReason(t, s, "ada") == "" }, 5*time.Second, time.Millisecond)
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)
}

// With no login there is nothing to ask the engine, and a read changes nothing a watcher is told of.
func TestConfined_WaitsForASignInWhereNoAccountHasALogin_OBJ11(t *testing.T) {
	s, g := guardedPlace(t, &loginEngine{})
	s.opts.EngineManaged = func(string) bool { return false }
	confine(t, s, "ada", "")
	g.work.Wait()
	before := s.State(true).Cursor

	assert.Equal(t, v1alpha1.ReasonSignInNeeded, confinedReason(t, s, "ada"))
	g.work.Wait()
	assert.Equal(t, before, s.State(true).Cursor)
	reason, _ := waitsOf(t, s, "ada")
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, reason)
}

func TestConfined_RunsAtNoPCWhoseAdministratorSetTheEngineUp_OBJ11(t *testing.T) {
	s, g, _, second := confinedPlace(t, "")
	planned(g, map[string]LoginPlan{accounts.DefaultID: LoginPersonal, second: LoginPersonal})
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)

	s.opts.EngineManaged = func(harness string) bool { return harness == hostworkspace.ClaudeHarness }

	reason, why := waitsOf(t, s, "ada")
	assert.Equal(t, v1alpha1.ReasonEngineManaged, reason)
	assert.Equal(t, confinedMessages[v1alpha1.ReasonEngineManaged], why)
}

func TestConfined_RunsOnAKeyTheGatewayPutsIn_OBJ11(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	require.NoError(t, egresssocket.MarkModelsListed(dir))
	require.NoError(t, os.WriteFile(egresssocket.ModelsFile(dir, "ada"), []byte(`[{"provider":"anthropic","secret":"s","placeholder":"p"}]`), 0o600))
	s, _ := guardedPlaceOf(t, &loginEngine{}, WorkspaceProvider{Name: "host-sandbox", EgressGateway: dir})
	managed := false
	s.opts.EngineManaged = func(string) bool { return managed }
	confine(t, s, "ada", "")

	reason, why := waitsOf(t, s, "ada")
	assert.Empty(t, reason)
	assert.Empty(t, why)

	managed = true
	_, why = waitsOf(t, s, "ada")
	assert.Equal(t, confinedMessages[v1alpha1.ReasonEngineManaged], why, "no key keeps the administrator's settings out")
}

// The answer is of a confined Bot like this one, which itself runs as it did.
func TestObject_SaysWhetherAConfinedBotLikeItWouldWork_OBJ11(t *testing.T) {
	s, g, _, second := twoAccounts(t)
	s.opts.EngineManaged = func(string) bool { return false }
	planned(g, map[string]LoginPlan{accounts.DefaultID: LoginShared, second: LoginShared})
	assert.Equal(t, v1alpha1.ReasonPlanNotPersonal, confinedReason(t, s, "ada"))
	reason, why := waitsOf(t, s, "ada")
	assert.Empty(t, reason+why)

	planned(g, map[string]LoginPlan{second: LoginPersonal})
	assert.Empty(t, confinedReason(t, s, "ada"))
	assert.Equal(t, accounts.DefaultID, usingOf(s, "ada"))

	_, _, err := s.PutObject(v1alpha1.KindBot, "cody", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"cody"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"codex"}}}`), Precondition{})
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.ReasonEngineNotConfined, confinedReason(t, s, "cody"))
}
