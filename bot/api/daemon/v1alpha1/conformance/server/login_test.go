//go:build conformance

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// since040 skips a test of release 0.4.0 against a daemon that serves an earlier one, and one against
// a daemon that keeps no login at all, and runs it with the first harness the place keeps a login for.
func since040(test func(t *testing.T, harness string)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 4) {
				t.Skipf("the daemon serves %s %s, before 0.4.0", v.Version, v.SpecRelease)
			}
		}
		logins := loginList(t)
		if len(logins) == 0 {
			t.Skip("the place keeps no login")
		}
		harness := logins[0].Harness
		t.Cleanup(func() { api(t, http.MethodDelete, "/logins/"+harness+"/session", nil) })
		test(t, harness)
	}
}

// atLeast says whether release is 0.minor or later.
func atLeast(release string, minor int) bool {
	var major, got, patch int
	n, _ := fmt.Sscanf(release, "%d.%d.%d", &major, &got, &patch)
	return n == 3 && (major > 0 || got >= minor)
}

func loginList(t *testing.T) []v1alpha1.Login {
	t.Helper()
	got := api(t, http.MethodGet, "/logins", nil)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var list v1alpha1.List[v1alpha1.Login]
	got.unmarshal(t, &list)
	return list.Items
}

func loginOf(t *testing.T, harness string) v1alpha1.Login {
	t.Helper()
	got := api(t, http.MethodGet, "/logins/"+harness, nil)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var l v1alpha1.Login
	got.unmarshal(t, &l)
	return l
}

// startSession starts a session of harness, after ending one a test before it left running.
func startSession(t *testing.T, harness string) v1alpha1.LoginSession {
	t.Helper()
	api(t, http.MethodDelete, "/logins/"+harness+"/session", nil)
	got := api(t, http.MethodPost, "/logins/"+harness+"/session", nil)
	require.Equal(t, http.StatusCreated, got.status, got.raw)
	var l v1alpha1.Login
	got.unmarshal(t, &l)
	require.NotNil(t, l.Session, "a start answers the login with its session (LOGIN-4): %s", got.raw)
	return *l.Session
}

// sendCode answers harness's session id with code.
func sendCode(t *testing.T, harness, id, code string) answer {
	t.Helper()
	body, err := json.Marshal(v1alpha1.LoginCode{ID: id, Code: code})
	require.NoError(t, err)
	return api(t, http.MethodPost, "/logins/"+harness+"/session/code", body)
}

// fixtureCode is the code the engine's login takes for the session waiting for one: the place's own
// where bot is empty, else bot's workspace sign-in (LOGIN-11). It is empty where the engine's login
// takes no code and ends by itself (LOGIN-10).
func fixtureCode(t *testing.T, harness, bot string) string {
	t.Helper()
	args := []string{"login", "code", harness}
	if bot != "" {
		args = append(args, bot)
	}
	var answer struct {
		Code string `json:"code"`
	}
	require.NoError(t, json.Unmarshal(run(t, args...), &answer))
	return answer.Code
}

// finishSession has the person finish harness's own session, which waits at its address, and answers
// the session once it has ended. Where the engine's login takes a code the person pastes the one it
// shows (LOGIN-6), a wrong one where refused; where it takes none the person finishes at the address
// and the engine's login ends by itself (LOGIN-10), reporting no sign-in where refused.
func finishSession(t *testing.T, harness string, session v1alpha1.LoginSession, refused bool) v1alpha1.LoginSession {
	t.Helper()
	if code := fixtureCode(t, harness, ""); code != "" {
		if refused {
			code += "-wrong"
		}
		got := sendCode(t, harness, session.ID, code)
		require.Equal(t, http.StatusOK, got.status, got.raw)
		return sessionOf(t, got)
	}
	args := []string{"login", "finish", harness}
	if refused {
		args = append(args, "refused")
	}
	run(t, args...)
	deadline := time.Now().Add(10 * time.Second)
	for {
		l := loginOf(t, harness)
		require.NotNil(t, l.Session, "the session is the login's latest (LOGIN-1)")
		require.Equal(t, session.ID, l.Session.ID, "LOGIN-1")
		if !running(l.Session.State) {
			return *l.Session
		}
		require.True(t, time.Now().Before(deadline), "the session did not end once its engine's login did (LOGIN-10): %s", l.Session.State)
		time.Sleep(20 * time.Millisecond)
	}
}

// running says whether a session's state is one of a session still running (LOGIN-3).
func running(state string) bool {
	return state == v1alpha1.SessionStarting || state == v1alpha1.SessionWaitingForCode || state == v1alpha1.SessionVerifying
}

// codeSession starts a session whose engine's login takes the code the person pastes (LOGIN-6), and
// answers it with that code: the place's own session where its engine's login takes one, else the
// session of a Bot's workspace (LOGIN-11). It skips against a place that runs neither.
func codeSession(t *testing.T, harness string) (v1alpha1.LoginSession, string) {
	t.Helper()
	session := startSession(t, harness)
	if code := fixtureCode(t, harness, ""); code != "" {
		return session, code
	}
	api(t, http.MethodDelete, "/logins/"+harness+"/session", nil)
	name := unique("signin")
	putBot(t, name, "")
	t.Cleanup(func() {
		api(t, http.MethodDelete, "/logins/"+harness+"/session?bot="+name, nil)
		api(t, http.MethodDelete, "/objects/Bot/"+name, nil)
	})
	body, err := json.Marshal(v1alpha1.LoginSessionStart{Bot: name})
	require.NoError(t, err)
	got := api(t, http.MethodPost, "/logins/"+harness+"/session", body)
	if got.status != http.StatusCreated {
		t.Skipf("the place's own sign-in takes no code, and the place signs no Bot's workspace in: %d %s", got.status, got.raw)
	}
	session = sessionOf(t, got)
	require.Equal(t, v1alpha1.SessionWaitingForCode, session.State, "LOGIN-11")
	code := fixtureCode(t, harness, name)
	require.NotEmpty(t, code, "a Bot's workspace sign-in takes a code (LOGIN-11)")
	return session, code
}

// sessionNamed is the session of id in harness's login: its own, or a Bot's (LOGIN-12).
func sessionNamed(t *testing.T, harness, id string) v1alpha1.LoginSession {
	t.Helper()
	l := loginOf(t, harness)
	if l.Session != nil && l.Session.ID == id {
		return *l.Session
	}
	for _, session := range l.BotSessions {
		if session.ID == id {
			return session
		}
	}
	require.Failf(t, "no session", "the login lists no session %s (LOGIN-1, LOGIN-12)", id)
	return v1alpha1.LoginSession{}
}

// sessionOf is the session an answer's login carries.
func sessionOf(t *testing.T, a answer) v1alpha1.LoginSession {
	t.Helper()
	var l v1alpha1.Login
	a.unmarshal(t, &l)
	require.NotNil(t, l.Session, a.raw)
	return *l.Session
}

func loginsAnswerEach(t *testing.T, _ string) {
	logins := loginList(t)
	assert.True(t, slices.IsSortedFunc(logins, func(a, b v1alpha1.Login) int { return strings.Compare(a.Harness, b.Harness) }), "sorted by harness (LOGIN-1)")
	for _, l := range logins {
		assert.Equal(t, l, loginOf(t, l.Harness), "LOGIN-1")
		assert.NotEmpty(t, l.State, "LOGIN-1")
	}
	assert.Equal(t, logins, stateOf(t).Logins, "the state holds every login (WATCH-1)")
	missing := api(t, http.MethodGet, "/logins/no-such-harness", nil)
	assert.Equal(t, http.StatusNotFound, missing.status, missing.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, missing.code, "LOGIN-1")
	noSession := api(t, http.MethodPost, "/logins/no-such-harness/session", nil)
	assert.Equal(t, v1alpha1.ErrNotFound, noSession.code, "LOGIN-1")
}

// statusStates are the states a daemon that reads no login may answer (LOGIN-2).
var statusStates = []string{v1alpha1.LoginLoggedIn, v1alpha1.LoginExpired, v1alpha1.LoginMissing, v1alpha1.LoginNotInstalled, v1alpha1.LoginUnsupported, v1alpha1.LoginUnknown}

// loginsReadNone holds LOGIN-2: the daemon reads no login, so none carries an account or a
// checkedAt, its state is one the engine's own status command can tell, and a session's changes are
// changes of type login in the watch.
func loginsReadNone(t *testing.T, harness string) {
	for _, l := range loginList(t) {
		assert.Contains(t, statusStates, l.State, "%s: LOGIN-2", l.Harness)
		assert.Empty(t, l.Account, "%s: LOGIN-2", l.Harness)
		assert.Nil(t, l.CheckedAt, "%s: LOGIN-2", l.Harness)
	}
	for _, refused := range []bool{false, true} {
		cursor := stateOf(t).Cursor
		ended := finishSession(t, harness, startSession(t, harness), refused)
		want := v1alpha1.SessionSucceeded
		if refused {
			want = v1alpha1.SessionFailed
		}
		assert.Equal(t, want, ended.State, "LOGIN-4")
		l := loginOf(t, harness)
		assert.Contains(t, statusStates, l.State, "after a session that ended %s (LOGIN-2)", ended.State)
		assert.Empty(t, l.Account, "LOGIN-2")
		assert.Nil(t, l.CheckedAt, "LOGIN-2")
		c, got := changes(t, cursor, 0)
		require.Equal(t, http.StatusOK, got.status, got.raw)
		_, count := changeOf(c, v1alpha1.ChangeLogin, harness)
		assert.Positive(t, count, "a session's change is a login change (LOGIN-2, WATCH-2): %s", got.raw)
	}
}

func loginsSessionSignsIn(t *testing.T, harness string) {
	session := startSession(t, harness)
	assert.Regexp(t, uuid, session.ID, "LOGIN-3")
	require.Equal(t, v1alpha1.SessionWaitingForCode, session.State, "a start is answered once the session waits at its address (LOGIN-4)")
	u, err := url.Parse(session.URL)
	require.NoError(t, err)
	assert.Equal(t, "https", u.Scheme, "LOGIN-5")
	require.NotNil(t, session.ExpiresAt, "LOGIN-3")
	ended := finishSession(t, harness, session, false)
	assert.Equal(t, v1alpha1.SessionSucceeded, ended.State, "a session ends as the engine's login reports itself done (LOGIN-4, LOGIN-6, LOGIN-10)")
	assert.Empty(t, ended.URL, "a url only while waiting for a code (LOGIN-3)")
	assert.Empty(t, ended.UserCode, "LOGIN-3")
	assert.Nil(t, ended.ExpiresAt, "LOGIN-3")
	assert.Equal(t, ended, *loginOf(t, harness).Session, "a login carries its latest session (LOGIN-1)")
}

func loginsRefuseASecondSession(t *testing.T, harness string) {
	first := startSession(t, harness)
	second := api(t, http.MethodPost, "/logins/"+harness+"/session", nil)
	assert.Equal(t, http.StatusConflict, second.status, second.raw)
	assert.Equal(t, v1alpha1.ErrLoginInProgress, second.code, "LOGIN-4")
	assert.Equal(t, first, *loginOf(t, harness).Session, "a refused start leaves the session as it is (LOGIN-4)")
	cancelled := api(t, http.MethodDelete, "/logins/"+harness+"/session", nil)
	require.Equal(t, http.StatusOK, cancelled.status, cancelled.raw)
	assert.Equal(t, v1alpha1.SessionCancelled, sessionOf(t, cancelled).State, "LOGIN-8")
	again := api(t, http.MethodDelete, "/logins/"+harness+"/session", nil)
	require.Equal(t, http.StatusOK, again.status, again.raw)
	assert.Equal(t, v1alpha1.SessionCancelled, sessionOf(t, again).State, "an ended session is left as it is (LOGIN-8)")
	late := sendCode(t, harness, first.ID, "a-code")
	assert.Equal(t, v1alpha1.ErrLoginNotWaiting, late.code, "a cancelled session takes no code (LOGIN-6)")
	// Control: once the session ended, a start is taken.
	started := api(t, http.MethodPost, "/logins/"+harness+"/session", nil)
	require.Equal(t, http.StatusCreated, started.status, started.raw)
	assert.NotEqual(t, first.ID, sessionOf(t, started).ID, "LOGIN-3")
}

func loginsTakeOneCode(t *testing.T, harness string) {
	session, code := codeSession(t, harness)
	for label, bad := range map[string]string{
		"an empty code":  "",
		"a code of 1025": strings.Repeat("c", v1alpha1.MaxLoginCode+1),
		"two lines":      "one\ntwo",
	} {
		got := sendCode(t, harness, session.ID, bad)
		assert.Equal(t, http.StatusBadRequest, got.status, "%s: %s", label, got.raw)
		assert.Equal(t, v1alpha1.ErrInvalidRequest, got.code, "%s (LOGIN-6)", label)
	}
	stale := sendCode(t, harness, "00000000-0000-4000-8000-000000000000", code)
	assert.Equal(t, http.StatusConflict, stale.status, stale.raw)
	assert.Equal(t, v1alpha1.ErrLoginNotWaiting, stale.code, "a code names the current session (LOGIN-6)")
	assert.Equal(t, v1alpha1.SessionWaitingForCode, sessionNamed(t, harness, session.ID).State, "a refused code leaves the session waiting (LOGIN-6)")
	// Control: the code of the current session is taken, once.
	got := sendCode(t, harness, session.ID, code)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	assert.Equal(t, v1alpha1.SessionSucceeded, sessionNamed(t, harness, session.ID).State, "LOGIN-6")
	repeated := sendCode(t, harness, session.ID, code)
	assert.Equal(t, http.StatusConflict, repeated.status, repeated.raw)
	assert.Equal(t, v1alpha1.ErrLoginNotWaiting, repeated.code, "a session takes one code (LOGIN-6)")
}

// loginsSayWhetherTheyTakeACode holds LOGIN-3 since 0.24.0: a session says whether it takes a pasted
// code, `true` where its engine's login takes one (LOGIN-6), on the place's own session where it does
// and else on a Bot's (LOGIN-11). Where the fixture's engine takes no code for the place's own login,
// that session says it takes none, and a code sent to it is refused (LOGIN-10).
func loginsSayWhetherTheyTakeACode(t *testing.T, harness string) {
	session, code := codeSession(t, harness)
	assert.True(t, session.TakesCode, "a session whose engine's login takes a code says so (LOGIN-3)")
	require.Equal(t, http.StatusOK, sendCode(t, harness, session.ID, code).status, "the code the session showed ends it (LOGIN-6)")
	// Control on the place's own session, which waits while the fixture is asked for its code: where
	// the engine's login takes no code for it, that session says it takes none, a code sent to it is
	// refused, and it ends by itself at its address (LOGIN-10).
	own := startSession(t, harness)
	if fixtureCode(t, harness, "") != "" {
		finishSession(t, harness, own, false)
		t.Skip("the fixture's engine takes a code for the place's own login")
	}
	assert.False(t, own.TakesCode, "a device sign-in's session takes no code (LOGIN-3, LOGIN-10)")
	refused := sendCode(t, harness, own.ID, "a-code")
	assert.Equal(t, http.StatusConflict, refused.status, refused.raw)
	assert.Equal(t, v1alpha1.ErrLoginNotWaiting, refused.code, "a device sign-in's session takes no code (LOGIN-10)")
	finishSession(t, harness, own, false)
}

func loginsRefusedSignInFails(t *testing.T, harness string) {
	before := loginOf(t, harness)
	session := startSession(t, harness)
	ended := finishSession(t, harness, session, true)
	assert.Equal(t, v1alpha1.SessionFailed, ended.State, "a sign-in the engine refuses fails the session (LOGIN-4, LOGIN-6, LOGIN-10)")
	assert.NotEmpty(t, ended.Message, "a failed session says why (LOGIN-3)")
	if session.TakesCode {
		assert.Equal(t, v1alpha1.SessionCodeRefused, ended.Reason, "a code the engine refused is told from every other failure (LOGIN-3)")
	}
	assert.Equal(t, before.State, loginOf(t, harness).State, "a session that fails leaves the login as it was (LOGIN-4)")
	retry := sendCode(t, harness, session.ID, "a-code")
	assert.Equal(t, v1alpha1.ErrLoginNotWaiting, retry.code, "a failed session takes no second code (LOGIN-6)")
	// Control: a new session signs in.
	again := finishSession(t, harness, startSession(t, harness), false)
	assert.Equal(t, v1alpha1.SessionSucceeded, again.State)
}

func loginsNeverAnswerTheCode(t *testing.T, harness string) {
	cursor := stateOf(t).Cursor
	session, code := codeSession(t, harness)
	require.Equal(t, http.StatusOK, sendCode(t, harness, session.ID, code).status)
	for _, path := range []string{"/logins", "/logins/" + harness, "/state", "/changes?wait=0&after=" + cursor} {
		got := api(t, http.MethodGet, path, nil)
		require.Equal(t, http.StatusOK, got.status, got.raw)
		assert.Contains(t, got.raw, session.ID, path)
		assert.NotContains(t, got.raw, code, "no answer carries a code (LOGIN-7): %s", path)
	}
}

func loginsAnswerHTTPSAlone(t *testing.T, harness string) {
	for _, address := range []string{"http://login.example/authorize?state=1", "file:///etc/passwd", "https:///no-host", "https://login.example/" + strings.Repeat("a", v1alpha1.MaxLoginURL)} {
		run(t, "login", "url", harness, address)
		session := startSession(t, harness)
		assert.Equal(t, v1alpha1.SessionFailed, session.State, "a session whose harness printed %.40s fails (LOGIN-5)", address)
		assert.Empty(t, session.URL, "LOGIN-5")
	}
	// Control: an https address is answered as the harness printed it.
	const address = "https://login.example/authorize?code=true&state=conformance"
	run(t, "login", "url", harness, address)
	session := startSession(t, harness)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, session.State, "LOGIN-5")
	assert.Equal(t, address, session.URL, "LOGIN-5")
}

func loginsRestartDropsTheSession(t *testing.T, harness string) {
	before := loginOf(t, harness)
	session := startSession(t, harness)
	run(t, "restart")
	l := loginOf(t, harness)
	assert.Nil(t, l.Session, "a restart drops every session (LOGIN-9)")
	assert.Equal(t, before.State, l.State, "the login outlives a restart (LOGIN-9)")
	late := sendCode(t, harness, session.ID, "a-code")
	assert.Equal(t, v1alpha1.ErrLoginNotWaiting, late.code, "LOGIN-9")
	none := api(t, http.MethodDelete, "/logins/"+harness+"/session", nil)
	assert.Equal(t, http.StatusNotFound, none.status, "a login with no session has none to cancel (LOGIN-8): %s", none.raw)
	// Control: a session starts after the restart.
	assert.Equal(t, v1alpha1.SessionWaitingForCode, startSession(t, harness).State)
}

// loginsAreTheOwnersAlone holds T-5: the place names the uids its login is for, and an admitted peer
// that is not one of them reaches no login route and sees no login in its state or its watch, while
// an owner uid does. The controller socket names a uid other than the daemon's own account, so the
// daemon's account is the peer that is refused: a login does not key on the account the daemon runs as.
func loginsAreTheOwnersAlone(t *testing.T, harness string) {
	var controller struct {
		Socket string `json:"socket"`
		Owner  int    `json:"owner"`
	}
	require.NoError(t, json.Unmarshal(run(t, "controller-socket"), &controller))
	assert.NotEqual(t, os.Getuid(), controller.Owner,
		"the place names an owner uid other than the daemon's own account (T-5)")
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/logins"},
		{http.MethodGet, "/logins/" + harness},
		{http.MethodPost, "/logins/" + harness + "/session"},
		{http.MethodPost, "/logins/" + harness + "/session/code"},
	} {
		got := do(t, controller.Socket, route.method, v1alpha1.Prefix+route.path, nil)
		assert.Equal(t, http.StatusForbidden, got.status, "T-5: %s %s: %s", route.method, route.path, got.raw)
		assert.Equal(t, v1alpha1.ErrLoginForbidden, got.code, "T-5: %s", route.path)
	}
	got := do(t, controller.Socket, http.MethodGet, v1alpha1.Prefix+"/state", nil)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var state v1alpha1.State
	got.unmarshal(t, &state)
	assert.Empty(t, state.Logins, "a non-owner's state carries no login (T-5)")
	startSession(t, harness)
	changed := do(t, controller.Socket, http.MethodGet, v1alpha1.Prefix+"/changes?wait=0&after="+state.Cursor, nil)
	require.Equal(t, http.StatusOK, changed.status, changed.raw)
	var changes v1alpha1.Changes
	changed.unmarshal(t, &changes)
	_, count := changeOf(changes, v1alpha1.ChangeLogin, harness)
	assert.Zero(t, count, "a non-owner's changes carry no login (T-5)")
	// Control: the place owner's account reaches the same login and holds it in its state.
	assert.Equal(t, http.StatusOK, api(t, http.MethodGet, "/logins/"+harness, nil).status)
	assert.NotEmpty(t, stateOf(t).Logins, "the owner's state carries the login (T-5)")
}

// objectsReportTheAuthKind holds OBJ-9: the place reports how each Bot reaches its model.
func objectsReportTheAuthKind(t *testing.T, _ string) {
	name := unique("mira")
	assert.Equal(t, v1alpha1.AuthKindSubscription, putBot(t, name, "").AuthKind,
		"a Bot of a harness the place keeps a login for uses the login (OBJ-9)")
	other := unique("mira")
	got := api(t, http.MethodPut, "/objects/Bot/"+other, botHarness(other, "", "Game Lead", "opencode"))
	require.Equal(t, http.StatusCreated, got.status, got.raw)
	var entry v1alpha1.Entry
	got.unmarshal(t, &entry)
	assert.Equal(t, v1alpha1.AuthKindAPIKey, entry.AuthKind,
		"a Bot of a harness the place keeps no login for uses the gateway (OBJ-9)")
	assert.Equal(t, v1alpha1.AuthKindAPIKey, getEntry(t, "Bot", other).AuthKind, "a read answers it too (OBJ-9)")
}

// objectsReportADeclaredSubscription holds OBJ-9 since 0.17.0: a Bot that declares `subscription` is
// reported so where the place keeps no login for its harness, and a declared `apiKey` lowers nothing
// where the place keeps one.
func objectsReportADeclaredSubscription(t *testing.T, harness string) {
	put := func(harness, auth string) v1alpha1.Entry {
		t.Helper()
		name := unique("mira")
		manifest := fmt.Sprintf(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":%q},`+
			`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":%q,"auth":%q}}}`, name, harness, auth)
		got := api(t, http.MethodPut, "/objects/Bot/"+name, []byte(manifest))
		require.Equal(t, http.StatusCreated, got.status, got.raw)
		var entry v1alpha1.Entry
		got.unmarshal(t, &entry)
		assert.Equal(t, entry.AuthKind, getEntry(t, "Bot", name).AuthKind, "a read answers it too")
		return entry
	}
	// Control: a Bot of a harness the place keeps no login for, declaring nothing, is the gateway's.
	assert.Equal(t, v1alpha1.AuthKindAPIKey, putOther(t).AuthKind, "OBJ-9 as before")
	assert.Equal(t, v1alpha1.AuthKindSubscription, put("opencode", "subscription").AuthKind,
		"a declared subscription holds where the place keeps no login for the harness (OBJ-9)")
	assert.Equal(t, v1alpha1.AuthKindAPIKey, put("opencode", "apiKey").AuthKind,
		"a declared apiKey where the place keeps no login for the harness is the gateway's (OBJ-9)")
	assert.Equal(t, v1alpha1.AuthKindSubscription, put(harness, "apiKey").AuthKind,
		"a declared apiKey lowers nothing where the place keeps the harness's login (OBJ-9)")
}

// putOther is a Bot of the harness `opencode`, which the place keeps no login for, declaring no auth.
func putOther(t *testing.T) v1alpha1.Entry {
	t.Helper()
	name := unique("mira")
	got := api(t, http.MethodPut, "/objects/Bot/"+name, botHarness(name, "", "Game Lead", "opencode"))
	require.Equal(t, http.StatusCreated, got.status, got.raw)
	var entry v1alpha1.Entry
	got.unmarshal(t, &entry)
	return entry
}

// loginsRefuseABotSession holds LOGIN-11's refusals: a session names a Bot of a place that holds it,
// for claude-code alone, and never together with an account, and a refusal starts no session. A
// session that signs a Bot's workspace in runs Claude Code in it, which the fixture stands in for and
// the daemon's own tests hold.
func loginsRefuseABotSession(t *testing.T, _ string) {
	for _, l := range loginList(t) {
		path := "/logins/" + l.Harness + "/session"
		before := loginOf(t, l.Harness)
		both, _ := json.Marshal(v1alpha1.LoginSessionStart{Bot: "no-such-bot", Account: v1alpha1.NewAccount})
		assert.Equal(t, http.StatusBadRequest, api(t, http.MethodPost, path, both).status, l.Harness+" a Bot with an account")
		unknown, _ := json.Marshal(v1alpha1.LoginSessionStart{Bot: "no-such-bot"})
		got := api(t, http.MethodPost, path, unknown)
		if l.Harness == "claude-code" {
			assert.Equal(t, http.StatusNotFound, got.status, l.Harness+" a Bot the place does not hold: "+string(got.raw))
		} else {
			assert.Equal(t, http.StatusBadRequest, got.status, l.Harness+" signs in no Bot's workspace: "+string(got.raw))
		}
		// Control: the refusals started no session.
		after := loginOf(t, l.Harness)
		assert.Equal(t, before.Session, after.Session, l.Harness)
		assert.Equal(t, before.BotSessions, after.BotSessions, l.Harness+" lists no session a refusal started (LOGIN-12)")
	}
}

// loginsRefuseAnOwnLogin holds LOGIN-15's refusals on every login the place keeps, and that a refusal
// starts no session.
func loginsRefuseAnOwnLogin(t *testing.T, _ string) {
	for _, l := range loginList(t) {
		path := "/logins/" + l.Harness + "/session"
		before := loginOf(t, l.Harness)
		for why, start := range map[string]v1alpha1.LoginSessionStart{
			"with no account":      {OfBot: "no-such-bot"},
			"with another account": {OfBot: "no-such-bot", Account: v1alpha1.NewAccount},
			"beside a Bot":         {OfBot: "no-such-bot", Account: v1alpha1.OwnAccount, Bot: "no-such-bot"},
		} {
			body, _ := json.Marshal(start)
			assert.Equal(t, http.StatusBadRequest, api(t, http.MethodPost, path, body).status, l.Harness+" "+why)
		}
		unknown, _ := json.Marshal(v1alpha1.LoginSessionStart{OfBot: "no-such-bot", Account: v1alpha1.OwnAccount})
		got := api(t, http.MethodPost, path, unknown)
		assert.Equal(t, http.StatusNotFound, got.status, l.Harness+" a Bot the place does not hold: "+string(got.raw))
		// Control: the refusals started no session.
		assert.Equal(t, before.Session, loginOf(t, l.Harness).Session, l.Harness)
	}
}

// loginsRefuseAMethod holds LOGIN-13's refusals on every login the place keeps, and that a refusal starts
// no session. A session that signs in to a Console account needs the engine's own sign-in and is held by
// the daemon's own tests.
func loginsRefuseAMethod(t *testing.T, _ string) {
	for _, l := range loginList(t) {
		path := "/logins/" + l.Harness + "/session"
		before := loginOf(t, l.Harness)
		refused := map[string]v1alpha1.LoginSessionStart{
			"a method nobody defined": {Method: "no-such-method"},
			"a method beside a Bot":   {Method: v1alpha1.MethodConsole, Bot: "no-such-bot"},
		}
		if l.Harness != "claude-code" {
			refused["another engine's method"] = v1alpha1.LoginSessionStart{Method: v1alpha1.MethodConsole}
		}
		for why, start := range refused {
			body, _ := json.Marshal(start)
			assert.Equal(t, http.StatusBadRequest, api(t, http.MethodPost, path, body).status, l.Harness+" "+why)
		}
		// Control: the refusals started no session.
		after := loginOf(t, l.Harness)
		assert.Equal(t, before.Session, after.Session, l.Harness)
		assert.Equal(t, before.BotSessions, after.BotSessions, l.Harness)
	}
}

// loginsListEveryBotSession holds LOGIN-12: the login lists the session of every Bot whose sign-in it
// started, sorted by Bot, each naming its Bot, whichever of them its `session` shows. A place that signs
// no Bot's workspace in, as a daemon with no running workspace, answers a start with a refusal and
// lists none: the test then holds that nothing is listed, and skips the rest.
func loginsListEveryBotSession(t *testing.T, harness string) {
	path := "/logins/" + harness + "/session"
	names := []string{"signin-zed", "signin-ada"}
	for _, name := range names {
		putBot(t, name, "")
		t.Cleanup(func() {
			api(t, http.MethodDelete, path+"?bot="+name, nil)
			api(t, http.MethodDelete, "/objects/Bot/"+name, nil)
		})
	}
	listed := func() []v1alpha1.LoginSession { return loginOf(t, harness).BotSessions }
	for _, session := range listed() {
		assert.NotEmpty(t, session.Bot, "LOGIN-12: a listed session is a Bot's")
	}
	body, _ := json.Marshal(v1alpha1.LoginSessionStart{Bot: names[0]})
	first := api(t, http.MethodPost, path, body)
	if first.status != http.StatusCreated {
		assert.Empty(t, listed(), "a refused start lists no session (LOGIN-12)")
		t.Skipf("the place signs no Bot's workspace in: %d %s", first.status, first.raw)
	}
	body, _ = json.Marshal(v1alpha1.LoginSessionStart{Bot: names[1]})
	second := api(t, http.MethodPost, path, body)
	require.Equal(t, http.StatusCreated, second.status, "a Bot's session waits for no other Bot's: %s", second.raw)

	for name, got := range map[string][]v1alpha1.LoginSession{"read": listed(), "list": loginList(t)[0].BotSessions} {
		require.Len(t, got, 2, name)
		assert.Equal(t, []string{"signin-ada", "signin-zed"}, []string{got[0].Bot, got[1].Bot}, name+": sorted by Bot")
		assert.NotEqual(t, got[0].ID, got[1].ID, name)
	}
	var started v1alpha1.Login
	second.unmarshal(t, &started)
	require.NotNil(t, started.Session)
	assert.Equal(t, names[1], started.Session.Bot, "the answer to a start carries the session it started")
	assert.Len(t, started.BotSessions, 2, "and lists every Bot's")

	// A cancel that names a Bot ends that Bot's session and no other's (LOGIN-12).
	cancelled := api(t, http.MethodDelete, path+"?bot="+names[0], nil)
	require.Equal(t, http.StatusOK, cancelled.status, cancelled.raw)
	state := map[string]string{}
	for _, session := range listed() {
		state[session.Bot] = session.State
	}
	assert.Equal(t, v1alpha1.SessionCancelled, state[names[0]], "the named Bot's session is cancelled")
	assert.Equal(t, v1alpha1.SessionWaitingForCode, state[names[1]], "another Bot's session keeps running")
	missing := api(t, http.MethodDelete, path+"?bot=signin-nobody", nil)
	assert.Equal(t, http.StatusNotFound, missing.status, "a Bot that started no session has none to cancel")
}
