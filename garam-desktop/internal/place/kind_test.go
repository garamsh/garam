package place_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveProviders serves the reference daemon with a place that lists
// providers, which the reference daemon lists none of.
func serveProviders(t *testing.T, providers ...v1alpha1.Provider) *reference.Server {
	t.Helper()
	return servePlace(t, func(held *v1alpha1.Place) { held.Providers = providers })
}

// servePlace serves the reference daemon with its place's answer changed by change.
func servePlace(t *testing.T, change func(*v1alpha1.Place)) *reference.Server {
	t.Helper()
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}})
	inner := daemon.Handler()
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != v1alpha1.Prefix+"/place" {
			inner.ServeHTTP(w, r)
			return
		}
		recorder := httptest.NewRecorder()
		inner.ServeHTTP(recorder, r)
		var held v1alpha1.Place
		if err := json.Unmarshal(recorder.Body.Bytes(), &held); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		change(&held)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(held)
	}))
	return daemon
}

func TestKindStatuses_MarksTheKindsThePlaceCannotRunAndListsNoOther(t *testing.T) {
	serveProviders(t,
		v1alpha1.Provider{Name: "host-sandbox", Ready: false, Message: "the sandbox does not start"},
		v1alpha1.Provider{Name: "container", Ready: true},
	)

	statuses, err := place.New(nil).KindStatuses(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []place.KindStatus{
		{Kind: place.KindHostSandbox, Message: "the sandbox does not start"},
	}, statuses, "a provider that is no kind of the app is not listed")
}

func TestSetKind_RefusesAKindThePlaceCannotRunAndChangesNothing(t *testing.T) {
	serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: false, Message: "the sandbox does not start"})
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	err = client.SetKind(t.Context(), "mira", place.KindHostSandbox)

	require.ErrorIs(t, err, place.ErrKindNotReady)
	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, place.StandardClass, after.Settings.Environment.Size)
	assert.False(t, after.Stopping, "the Bot was not stopped for it")
}

func TestSetKind_RefusesANameThatIsNoKind(t *testing.T) {
	serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	require.ErrorIs(t, client.SetKind(t.Context(), "mira", "bare-metal"), place.ErrNoKind)
	require.ErrorIs(t, client.SetKind(t.Context(), "mira", "container"), place.ErrNoKind, "a container is no kind of the app")
}

func TestSetKind_LeavesABotInThatKindAloneAndRunning(t *testing.T) {
	daemon := serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	require.NoError(t, client.SetKind(t.Context(), "mira", place.KindHostSandbox))

	bots, err := client.Bots(t.Context())
	require.NoError(t, err)
	require.NotNil(t, bots[0].Activity.Current, "the task in hand was not touched")
	assert.False(t, bots[0].Stopping)
}

func TestSetKind_RefusesABotReadFromAFile(t *testing.T) {
	daemon := serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})
	addBot(t, daemon, "mira", "Game Lead")

	err := place.New(nil).SetKind(t.Context(), "mira", place.KindHostSandbox)

	require.ErrorIs(t, err, place.ErrReadOnly)
}

func TestKindOfClass_ReadsTheClassesTheAppMakes(t *testing.T) {
	assert.Equal(t, place.KindHostSandbox, place.KindOfClass("standard"))
	assert.Equal(t, place.WorkspaceKind(""), place.KindOfClass("container"), "no kind makes a class of a container")
	assert.Equal(t, place.WorkspaceKind(""), place.KindOfClass("mvmd"), "no kind makes a class of mvmd")
	assert.Equal(t, place.WorkspaceKind(""), place.KindOfClass("big"))
}

func TestDaemon_AnswersTheDaemonsOwnReleaseAndProviders(t *testing.T) {
	serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})

	status, err := place.New(nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.NotEmpty(t, status.Run)
	assert.False(t, status.Since.IsZero())
	status.Run, status.Since = "", time.Time{}
	assert.Equal(t, place.DaemonStatus{
		Version:   "reference",
		Kind:      v1alpha1.PlacePC,
		Providers: []v1alpha1.Provider{{Name: "host-sandbox", Ready: true}},
		// The reference daemon serves the release that answers it, and runs with it off.
		DeveloperModeKnown: true,
		KeepsSandboxed:     true,
		Behind:             []string{},
		BotsMemory:         &v1alpha1.BotsMemory{LimitBytes: 16 << 30, DefaultBytes: 16 << 30, MinBytes: 1 << 30, MaxBytes: 32 << 30},
	}, status)
}

func TestDaemon_NamesTheBotsThatAnotherVersionStillRuns(t *testing.T) {
	daemon := serveProviders(t)
	for bot, version := range map[string]string{"nova": "before", "mira": "before", "jin": "reference", "sol": ""} {
		require.NoError(t, daemon.PutWorkspace(v1alpha1.Workspace{
			Name: bot + "-home", Phase: "running", Version: version, For: v1alpha1.Ref{Kind: v1alpha1.KindBot, Name: bot},
		}))
	}

	status, err := place.New(nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{"mira", "nova"}, status.Behind)
}

func TestDaemon_AnswersWhetherTheDaemonRunsInDeveloperMode(t *testing.T) {
	servePlace(t, func(held *v1alpha1.Place) { held.DeveloperMode = true })

	status, err := place.New(nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.True(t, status.DeveloperModeKnown)
	assert.True(t, status.DeveloperMode)
}

func TestDaemon_DoesNotReadAnEarlierDaemonAsHavingDeveloperModeOff(t *testing.T) {
	inner := reference.New(reference.Options{Admitted: []int{os.Getuid()}}).Handler()
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != v1alpha1.VersionsPath {
			inner.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v1alpha1.Versions{
			Versions: []v1alpha1.ServedVersion{{Version: v1alpha1.Version, SpecRelease: "0.12.0"}},
		})
	}))

	status, err := place.New(nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.False(t, status.DeveloperModeKnown)
}

func TestThroughGateway_ReportsABotOfTheHostSandbox(t *testing.T) {
	serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	through, err := client.ThroughGateway(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, through, "a bot of the host sandbox")
}

func TestSetKind_MovesABotOfAnotherClass(t *testing.T) {
	serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})
	client := place.New(nil)
	bot := v1alpha1.Bot{Bot: declared.Bot{
		ObjectMeta: metav1.ObjectMeta{Name: "mira"},
		Spec: declared.BotSpec{
			Persona: declared.Persona{Role: "Game Lead"}, Agent: declared.Agent{Harness: "claude-code"},
			Workspaces: []declared.WorkspaceAttachment{{
				Name: "home", Template: &declared.WorkspaceTemplate{Lifetime: declared.LifetimeSession},
			}},
		},
	}}
	bot.NameClass("home", "big")
	_, err := client.Create(t.Context(), place.OfBot(bot))
	require.NoError(t, err)

	require.NoError(t, client.SetKind(t.Context(), "mira", place.KindHostSandbox))

	after := rawBot(t, "mira")
	assert.Equal(t, map[string]string{"home": place.StandardClass}, after.OldForm.Classes)
	require.Len(t, after.Spec.Workspaces, 1)
	assert.Equal(t, declared.LifetimeSession, after.Spec.Workspaces[0].Template.Lifetime, "its files last as before")
}
