package place_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveHandler serves handler on a socket the environment names.
func serveHandler(t *testing.T, handler http.Handler) {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	server := &http.Server{Handler: handler, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

// serveOwned serves the reference daemon with this account as the
// place's owner, whose login it is (T-5).
func serveOwned(t *testing.T) *reference.Server {
	t.Helper()
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	serveHandler(t, daemon.Handler())
	return daemon
}

func TestLogin_ReadsTheReferencePlacesLoginAsUnknown(t *testing.T) {
	serveOwned(t)

	login, err := place.New(nil).Login(t.Context(), place.ClaudeCode)

	require.NoError(t, err)
	assert.Equal(t, place.ClaudeCode, login.Harness)
	assert.Equal(t, v1alpha1.LoginUnknown, login.State, "the daemon reads no login (LOGIN-2)")
	assert.Nil(t, login.Session)
}

func TestLogin_SignsInWithTheCodeTheHarnessTakes(t *testing.T) {
	daemon := serveOwned(t)
	client := place.New(nil)

	started, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)
	require.NotNil(t, started.Session)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, started.Session.State)
	assert.True(t, strings.HasPrefix(started.Session.URL, "https://"))
	code, err := daemon.LoginCode(place.ClaudeCode, "")
	require.NoError(t, err)

	signed, err := client.AnswerLogin(t.Context(), place.ClaudeCode, started.Session.ID, code)

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionSucceeded, signed.Session.State)
	assert.Equal(t, v1alpha1.LoginUnknown, signed.State, "a sign-in the daemon only launched leaves the login unread (LOGIN-2)")
}

func TestLogin_ARefusedCodeFailsTheSessionAndIsInNoError(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	started, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)
	const code = "not-the-code-1234"

	failed, err := client.AnswerLogin(t.Context(), place.ClaudeCode, started.Session.ID, code)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, failed.Session.State)
	assert.Equal(t, v1alpha1.LoginUnknown, failed.State)

	// The session took its one code (LOGIN-6).
	_, err = client.AnswerLogin(t.Context(), place.ClaudeCode, started.Session.ID, code)
	require.ErrorIs(t, err, place.ErrLoginNotWaiting)
	assert.NotContains(t, err.Error(), code)
}

func TestLogin_ACodeOnTwoLinesIsRefusedAndIsInNoError(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	started, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)
	const code = "secret-part\nsecond"

	_, err = client.AnswerLogin(t.Context(), place.ClaudeCode, started.Session.ID, code)

	require.ErrorIs(t, err, place.ErrInvalid)
	assert.NotContains(t, err.Error(), "secret-part")
}

func TestLogin_ASecondStartWhileOneRunsIsInProgress(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	_, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)

	_, err = client.StartLogin(t.Context(), place.ClaudeCode)

	require.ErrorIs(t, err, place.ErrLoginInProgress)
}

func TestLogin_CancelEndsTheRunningSession(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	_, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)

	cancelled, err := client.CancelLogin(t.Context(), place.ClaudeCode)

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, cancelled.Session.State)
	assert.Empty(t, cancelled.Session.URL)
}

func TestLogin_OfAnotherOwnersPlaceIsForbidden(t *testing.T) {
	serve(t)

	_, err := place.New(nil).Login(t.Context(), place.ClaudeCode)

	require.ErrorIs(t, err, place.ErrLoginForbidden)
}

func TestLogin_OfAHarnessThePlaceKeepsNoLoginForIsNoLogin(t *testing.T) {
	serveOwned(t)

	_, err := place.New(nil).Login(t.Context(), "codex")

	require.ErrorIs(t, err, place.ErrNoLogin)
}

// A 0.3.0 daemon serves no login (LOGIN-1 is 0.4.0's).
func TestLogin_OfADaemonOlderThanLoginsIsUnsupportedAndAsksNothing(t *testing.T) {
	asked := false
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != v1alpha1.VersionsPath {
			asked = true
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.3.0"}]}`))
	}))

	_, err := place.New(nil).Login(t.Context(), place.ClaudeCode)

	require.ErrorIs(t, err, place.ErrDaemonOlder)
	assert.False(t, asked)
}

// recordingStarts serves the reference daemon but for the session
// starts, which it keeps the body of and answers as a daemon that keeps
// accounts of the harness does (ACCT-5).
func recordingStarts(t *testing.T) *[]string {
	t.Helper()
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	var bodies []string
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/session") {
			daemon.Handler().ServeHTTP(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		var start v1alpha1.LoginSessionStart
		_ = json.Unmarshal(raw, &start)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(v1alpha1.Login{
			Harness: place.ClaudeCode, State: v1alpha1.LoginMissing,
			Session: &v1alpha1.LoginSession{ID: "s1", State: v1alpha1.SessionWaitingForCode, Account: start.Account},
		})
	}))
	return &bodies
}

func TestLogin_StartsASessionThatAddsAFurtherAccountOrSignsOneInAgain(t *testing.T) {
	bodies := recordingStarts(t)
	client := place.New(nil)

	added, err := client.StartAccountLogin(t.Context(), place.ClaudeCode, v1alpha1.NewAccount, "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.NewAccount, added.Session.Account)
	_, err = client.StartAccountLogin(t.Context(), place.ClaudeCode, "work-1", "")
	require.NoError(t, err)

	assert.Equal(t, []string{`{"account":"new"}`, `{"account":"work-1"}`}, *bodies)
}

func TestLogin_AnAccountSessionNeedsADaemonOfTheAccountsRelease(t *testing.T) {
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.10.0"}]}`))
	}))

	_, err := place.New(nil).StartAccountLogin(t.Context(), place.ClaudeCode, v1alpha1.NewAccount, "")

	require.ErrorIs(t, err, place.ErrUnsupported)
}

func TestLogin_ASignInToAConsoleAccountNamesItsMethodAndNeedsADaemonThatKnowsIt(t *testing.T) {
	bodies := recordingStarts(t)
	_, err := place.New(nil).StartAccountLogin(t.Context(), place.ClaudeCode, v1alpha1.NewAccount, v1alpha1.MethodConsole)
	require.NoError(t, err)
	assert.Equal(t, []string{`{"account":"new","method":"console"}`}, *bodies)

	// An older daemon would start the usual sign-in instead.
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.44.0"}]}`))
	}))
	_, err = place.New(nil).StartAccountLogin(t.Context(), place.ClaudeCode, v1alpha1.NewAccount, v1alpha1.MethodConsole)
	require.ErrorIs(t, err, place.ErrUnsupported)
}

func TestLogin_AHarnessWithoutAccountsRefusesAnAccountSession(t *testing.T) {
	serveOwned(t)

	_, err := place.New(nil).StartAccountLogin(t.Context(), place.ClaudeCode, v1alpha1.NewAccount, "")

	require.ErrorIs(t, err, place.ErrNoLogin)
}

func TestLogin_StartsASessionThatSignsInABotsWorkspace(t *testing.T) {
	bodies := recordingStarts(t)

	login, err := place.New(nil).StartBotLogin(t.Context(), place.ClaudeCode, "mira")

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, login.Session.State)
	assert.Equal(t, []string{`{"bot":"mira"}`}, *bodies)
}

func TestLogin_ABotSessionNeedsADaemonOfTheBotsRelease(t *testing.T) {
	asked := false
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			asked = true
		}
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.14.0"}]}`))
	}))

	_, err := place.New(nil).StartBotLogin(t.Context(), place.ClaudeCode, "mira")

	require.ErrorIs(t, err, place.ErrUnsupported)
	assert.False(t, asked, "an older daemon would sign the place in, not the Bot")
}

func TestLogin_CancelsOnlyTheNamedBotsSession(t *testing.T) {
	var asked []string
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodDelete {
			_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.16.0"}]}`))
			return
		}
		asked = append(asked, r.URL.RequestURI())
		_, _ = w.Write([]byte(`{"harness":"claude-code","state":"missing"}`))
	}))

	_, err := place.New(nil).CancelBotLogin(t.Context(), place.ClaudeCode, "mira")

	require.NoError(t, err)
	assert.Equal(t, []string{"/daemon/v1alpha1/logins/claude-code/session?bot=mira"}, asked)
}

func TestLogin_ABotCancelNeedsADaemonOfTheSessionsRelease(t *testing.T) {
	asked := false
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			asked = true
		}
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.15.0"}]}`))
	}))

	_, err := place.New(nil).CancelBotLogin(t.Context(), place.ClaudeCode, "mira")

	require.ErrorIs(t, err, place.ErrUnsupported)
	assert.False(t, asked, "an older daemon would end the place's session, not the Bot's")
}

func TestLogin_CodexIsAskedToComeBackFromTheBrowserOfADaemonThatCan(t *testing.T) {
	for name, tt := range map[string]struct{ release, method, sent string }{
		"a daemon without it":   {"0.46.0", "", `{"account":"default"}`},
		"a daemon with it":      {"0.47.0", "", `{"account":"default","method":"browser"}`},
		"the code is asked for": {"0.47.0", place.MethodCode, `{"account":"default"}`},
	} {
		t.Run(name, func(t *testing.T) {
			var sent string
			serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method != http.MethodPost {
					_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"` + tt.release + `"}]}`))
					return
				}
				raw, _ := io.ReadAll(r.Body)
				sent = string(raw)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"harness":"codex","state":"missing"}`))
			}))

			_, err := place.New(nil).StartAccountLogin(t.Context(), "codex", "default", tt.method)

			require.NoError(t, err)
			assert.Equal(t, tt.sent, sent)
		})
	}
}

// A daemon before 0.49.0 has a bot ask for the model it declares, whatever
// its key is for (WS-4), and one before 0.70.0 ask no cloud (WS-5).
func TestRunsKeyModels_OfAnOlderDaemonIsUnsupported(t *testing.T) {
	for release, runs := range map[string]struct{ models, clouds bool }{"0.45.0": {}, "0.48.0": {}, "0.49.0": {models: true}, "0.69.0": {models: true}, "0.70.0": {true, true}} {
		t.Run(release, func(t *testing.T) {
			serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"` + release + `"}]}`))
			}))

			models, clouds := place.New(nil).RunsKeyModels(t.Context()), place.New(nil).RunsCloudKeys(t.Context())

			assert.Equal(t, runs.models, models == nil)
			assert.Equal(t, runs.clouds, clouds == nil)
			if !runs.clouds {
				require.ErrorIs(t, clouds, place.ErrDaemonOlder)
			}
		})
	}
}

func TestLogin_StartsASessionThatSignsInABotsOwnLogin(t *testing.T) {
	for release, want := range map[string][]string{
		"0.58.0": {`{"account":"own","ofBot":"mira"}`},
		"0.57.0": nil,
	} {
		var sent []string
		serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method != http.MethodPost {
				_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"` + release + `"}]}`))
				return
			}
			body, _ := io.ReadAll(r.Body)
			sent = append(sent, string(body))
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"harness":"claude-code","state":"missing"}`))
		}))

		_, err := place.New(nil).StartOwnLogin(t.Context(), place.ClaudeCode, "mira")

		if want == nil {
			require.ErrorIs(t, err, place.ErrUnsupported, release)
		} else {
			require.NoError(t, err, release)
		}
		assert.Equal(t, want, sent, release)
	}
}
