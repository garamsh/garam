package daemon

import (
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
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
	// Whether a Bot is confined does not change, so it is made anew.
	if err := s.DeleteObject(v1alpha1.KindBot, name, "", Precondition{}); err != nil {
		require.ErrorIs(t, err, ErrNotFound)
	}
	_, _, err := s.PutObject(v1alpha1.KindBot, name, []byte(confinedBot(name, agent)), Precondition{})
	require.NoError(t, err)
}

// bornConfined has the Bot be one that was confined, or was not, since it was made, as its host and its keys
// already know it.
func bornConfined(s *service, name string, confined bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.objects[v1alpha1.KindBot+"/"+name]
	o.value.(*declaration.Bot).Spec.Agent.Confined = confined
	s.refreshLocked(o)
}

func confinedBot(name, agent string) string {
	return `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"` + name + `"},` +
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code","confined":true` + agent + `},"permissions":{"egress":[{"host":"api.anthropic.com"}]},` +
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`
}

// waitsOf is why a message given to the Bot waits, and why its next piece of work would not be given.
func waitsOf(t *testing.T, s *service, name string) (reason, why string) {
	t.Helper()
	_, _ = s.GiveMessage(name, "m", v1alpha1.NewMessage{Content: "hello"})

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
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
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
	s, _ := keyedPlace(t, &loginEngine{})
	managed := false
	s.opts.EngineManaged = func(string) bool { return managed }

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

// What a workspace holds from when its Bot was not confined would run in it once it is.
func TestPutObject_RefusesAChangeOfConfined_CONF1(t *testing.T) {
	s, _, _, _ := twoAccounts(t)
	_, _, err := s.PutObject(v1alpha1.KindBot, "ada", []byte(confinedBot("ada", "")), Precondition{})
	require.ErrorIs(t, err, ErrInvalidObject)
	entry, err := s.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	assert.NotContains(t, string(entry.Object), "confined")

	require.NoError(t, s.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))
	_, _, err = s.PutObject(v1alpha1.KindBot, "ada", []byte(confinedBot("ada", "")), Precondition{})
	require.NoError(t, err, "one made again is another Bot, with a workspace of its own")
	_, _, err = s.PutObject(v1alpha1.KindBot, "ada", []byte(strings.Replace(confinedBot("ada", ""), `"confined":true`, `"confined":false`, 1)), Precondition{})
	require.ErrorIs(t, err, ErrInvalidObject)
}

// keyedPlace is a place whose gateway holds a model key for ada, who is confined, and whose engine is e.
func keyedPlace(t *testing.T, e *loginEngine) (*service, *LoginGuard) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	require.NoError(t, egresssocket.MarkModelsListed(dir))
	require.NoError(t, os.WriteFile(egresssocket.ModelsFile(dir, "ada"), []byte(`[{"provider":"anthropic","secret":"s","placeholder":"p"}]`), 0o600))
	s, g := guardedPlaceOf(t, e, WorkspaceProvider{Name: "host-sandbox", EgressGateway: dir})
	s.opts.EngineManaged = func(string) bool { return false }
	looksEach(g, 5*time.Millisecond)
	confine(t, s, "ada", "")

	return s, g
}

// eachWay runs do for a confined ada on a login and on a model key, with the engine as before has it.
func eachWay(t *testing.T, before func(*loginEngine), do func(t *testing.T, s *service, g *LoginGuard, e *loginEngine)) {
	t.Helper()
	t.Run("on a login", func(t *testing.T) {
		s, g, e, second := twoAccounts(t)
		s.opts.EngineManaged = func(string) bool { return false }
		planned(g, map[string]LoginPlan{accounts.DefaultID: LoginPersonal, second: LoginPersonal})
		g.work.Wait()
		e.set(func() { e.saw = -1; before(e) })
		looksEach(g, 5*time.Millisecond)
		confine(t, s, "ada", "")
		_, err := s.EngineAccount("ada")
		if err != nil {
			require.ErrorIs(t, err, ErrAuthExhausted)
		}
		do(t, s, g, e)
	})
	t.Run("on a model key", func(t *testing.T) {
		e := &loginEngine{saw: -1}
		before(e)
		s, g := keyedPlace(t, e)
		do(t, s, g, e)
	})
}

func runs(t *testing.T, s *service) {
	t.Helper()
	require.Eventually(t, func() bool {
		_, _ = s.EngineAccount("ada")
		return s.LoginWaits(t.Context(), "ada") == "" && confinedReason(t, s, "ada") == ""
	}, 5*time.Second, time.Millisecond)
}

func TestConfined_WaitsUntilTheEngineWasSeenToConfine_OBJ11(t *testing.T) {
	look := make(chan struct{})
	eachWay(t, func(e *loginEngine) { e.onLook = func() { <-look } }, func(t *testing.T, s *service, _ *LoginGuard, _ *loginEngine) {
		reason, why := waitsOf(t, s, "ada")
		assert.Equal(t, v1alpha1.ReasonEngineUnanswered, reason)
		assert.Equal(t, v1alpha1.ReasonEngineUnanswered, confinedReason(t, s, "ada"))
		assert.Equal(t, confinedMessages[v1alpha1.ReasonEngineUnanswered], why)

		look <- struct{}{}

		runs(t, s)
	})
}

// An engine that did not confine, and one that could not be looked at, hold the Bot until an update does.
func TestConfined_WaitsForAnEngineThatConfines_OBJ11(t *testing.T) {
	for name, err := range map[string]error{"it does not": ErrNotConfined, "it could not be seen": os.ErrDeadlineExceeded} {
		t.Run(name, func(t *testing.T) {
			eachWay(t, func(e *loginEngine) { e.loose = map[int]error{0: err} }, func(t *testing.T, s *service, _ *LoginGuard, e *loginEngine) {
				require.Eventually(t, func() bool { return confinedReason(t, s, "ada") == v1alpha1.ReasonEngineNotConfined }, 5*time.Second, time.Millisecond)
				reason, why := waitsOf(t, s, "ada")
				assert.Equal(t, v1alpha1.ReasonEngineNotConfined, reason)
				assert.Equal(t, confinedMessages[v1alpha1.ReasonEngineNotConfined], why)

				e.set(func() { e.program++ })

				runs(t, s)
			})
		})
	}
}

// Each piece of work is asked about on the program installed then.
func TestConfined_IsHeldByAnUpdateThatDoesNotConfine_OBJ11(t *testing.T) {
	eachWay(t, func(e *loginEngine) { e.loose = map[int]error{1: ErrNotConfined} }, func(t *testing.T, s *service, _ *LoginGuard, e *loginEngine) {
		runs(t, s)
		var looks int
		e.set(func() { looks = e.looks })
		for range 3 {
			require.Empty(t, s.LoginWaits(t.Context(), "ada"))
		}
		e.set(func() { assert.Equal(t, looks, e.looks, "a program is looked at once"); e.program++ })

		assert.NotEmpty(t, s.LoginWaits(t.Context(), "ada"))
		require.Eventually(t, func() bool {
			return s.LoginWaits(t.Context(), "ada") == confinedMessages[v1alpha1.ReasonEngineNotConfined]
		}, 5*time.Second, time.Millisecond)
	})
}

// The person's message goes on by itself once the engine was looked at.
func TestConfined_IsAskedForAgainOnceTheEngineWasLookedAt_OBJ11(t *testing.T) {
	look := make(chan struct{})
	s, g, e, second := twoAccounts(t)
	s.opts.EngineManaged = func(string) bool { return false }
	planned(g, map[string]LoginPlan{accounts.DefaultID: LoginPersonal, second: LoginPersonal})
	e.set(func() { e.saw, e.onLook = -1, func() { <-look } })
	confine(t, s, "ada", "")
	_, err := s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted)
	before := wakeOf(t, s, "ada")

	close(look)

	require.Eventually(t, func() bool { return wakeOf(t, s, "ada") > before }, 5*time.Second, time.Millisecond)
}

func TestConfined_RunsNowhereInDeveloperMode_OBJ11(t *testing.T) {
	eachWay(t, func(*loginEngine) {}, func(t *testing.T, s *service, _ *LoginGuard, _ *loginEngine) {
		runs(t, s)

		s.mu.Lock()
		s.opts.UnsandboxedProvider = "host-sandbox"
		s.mu.Unlock()

		assert.Equal(t, v1alpha1.ReasonEngineNotConfined, confinedReason(t, s, "ada"))
		reason, why := waitsOf(t, s, "ada")
		assert.Equal(t, v1alpha1.ReasonEngineNotConfined, reason)
		assert.Equal(t, confinedMessages[v1alpha1.ReasonEngineNotConfined], why)
	})
}

// What a workspace holds is of the Bot's identity, which the daemon keeps, so a file that is changed while the
// daemon is off is held to it as one that is changed while it runs.
func TestAFileThatChangesWhetherItsBotIsConfinedWhileTheDaemonIsOffIsLeftOut_CONF1(t *testing.T) {
	dir := t.TempDir()
	opts := Options{
		StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"), BindingsDir: filepath.Join(dir, "bindings"),
		Logger: slog.New(slog.DiscardHandler), Now: time.Now,
		EgressResolver: func(string) ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil },
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	file := filepath.Join(opts.DeclarationsDir, "ada.json")
	declare := func(confined bool) {
		require.NoError(t, os.WriteFile(file, []byte(strings.Replace(confinedBot("ada", ""), "true", strconv.FormatBool(confined), 1)), 0o600))
	}
	start := func() *service {
		svc, err := NewService(opts)
		require.NoError(t, err)
		return svc.(*service)
	}
	uid := func(s *service) string {
		answer, ok, err := s.AccessBot("ada")
		require.NoError(t, err)
		require.True(t, ok)
		return answer.UID
	}
	absent := func(s *service) {
		_, err := s.Object(v1alpha1.KindBot, "ada")
		require.ErrorIs(t, err, ErrNotFound)
	}
	for _, was := range []bool{false, true} {
		declare(was)
		s := start()
		made := uid(s)

		declare(!was)
		s = start()
		absent(s)
		s = start()
		absent(s)
		_, _, err := s.PutObject(v1alpha1.KindBot, "ada", []byte(strings.Replace(confinedBot("ada", ""), "true", strconv.FormatBool(!was), 1)), Precondition{})
		require.ErrorIs(t, err, ErrInvalidObject, "nor is it made past the file")

		declare(was)
		s.Rescan()
		require.Equal(t, made, uid(s), "the file as it was has its Bot again")

		declare(!was)
		s = start()
		absent(s)
		require.NoError(t, os.Remove(file))
		s.Rescan()
		declare(!was)
		s.Rescan()
		require.NotEqual(t, made, uid(s), "a Bot made again after the file went is another one")
		require.NoError(t, os.Remove(file))
		s.Rescan()
	}
}

func TestAPlaceKeptBeforeBotsWereConfinedHeldNoneThatWas_CONF1(t *testing.T) {
	dir := t.TempDir()
	opts := Options{
		StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"), BindingsDir: filepath.Join(dir, "bindings"),
		Logger: slog.New(slog.DiscardHandler), Now: time.Now,
	}
	require.NoError(t, os.MkdirAll(opts.StateDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(opts.StateDir, stateFile), []byte(`{"placeId":"p","objects":[],"stopped":[],"bindings":[],"botUids":{"ada":"u"}}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(opts.DeclarationsDir, "ada.json"), []byte(confinedBot("ada", "")), 0o600))

	svc, err := NewService(opts)

	require.NoError(t, err)
	_, err = svc.Object(v1alpha1.KindBot, "ada")
	assert.ErrorIs(t, err, ErrNotFound)
}
