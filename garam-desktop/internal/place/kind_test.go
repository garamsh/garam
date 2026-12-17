package place_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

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

func TestKindStatuses_MarksTheKindsThePlaceCannotRun(t *testing.T) {
	serveProviders(t,
		v1alpha1.Provider{Name: "host-sandbox", Ready: true},
		v1alpha1.Provider{Name: "container", Ready: false, Message: "no container engine answers"},
	)

	statuses, err := place.New(nil).KindStatuses(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []place.KindStatus{
		{Kind: place.KindHostSandbox, Ready: true},
		{Kind: place.KindContainer, Message: "no container engine answers"},
		{Kind: place.KindMvmd, Message: "this PC's daemon does not link it"},
	}, statuses)
}

func TestSetKind_MovesTheBotsHomeToTheClassOfTheKindAndKeepsItsFiles(t *testing.T) {
	serveProviders(t,
		v1alpha1.Provider{Name: "host-sandbox", Ready: true},
		v1alpha1.Provider{Name: "container", Ready: true},
	)
	client := place.New(nil)
	form := settings("Game Lead")
	form.Environment.Files = "Session"
	_, err := client.CreateBot(t.Context(), "mira", form)
	require.NoError(t, err)

	require.NoError(t, client.SetKind(t.Context(), "mira", place.KindContainer))

	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "container", after.Settings.Environment.Size)
	assert.Equal(t, place.KindContainer, after.Settings.Environment.Kind)
	assert.Equal(t, place.RuntimeContainer, after.Settings.Environment.Runtime)
	assert.Equal(t, form.Environment.Files, after.Settings.Environment.Files)
	assert.False(t, after.Stopped)
	classes, err := client.WorkspaceClasses(t.Context())
	require.NoError(t, err)
	var provider string
	for _, class := range classes {
		if class.Name == "container" {
			provider = class.Spec.Provider
		}
	}
	assert.Equal(t, "container", provider, "the class names the provider of the kind")
}

func TestSetKind_RefusesAKindThePlaceCannotRunAndChangesNothing(t *testing.T) {
	serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	err = client.SetKind(t.Context(), "mira", place.KindMvmd)

	require.ErrorIs(t, err, place.ErrKindNotReady)
	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, place.StandardClass, after.Settings.Environment.Size)
	assert.False(t, after.Stopping, "the Bot was not stopped for it")
	classes, err := client.WorkspaceClasses(t.Context())
	require.NoError(t, err)
	assert.Len(t, classes, 1, "no class was made for it")
}

func TestSetKind_RefusesANameThatIsNoKind(t *testing.T) {
	serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	require.ErrorIs(t, client.SetKind(t.Context(), "mira", "bare-metal"), place.ErrNoKind)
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
	daemon := serveProviders(t,
		v1alpha1.Provider{Name: "host-sandbox", Ready: true},
		v1alpha1.Provider{Name: "container", Ready: true})
	addBot(t, daemon, "mira", "Game Lead")

	err := place.New(nil).SetKind(t.Context(), "mira", place.KindContainer)

	require.ErrorIs(t, err, place.ErrReadOnly)
}

func TestKindOfClass_ReadsTheClassesTheAppMakes(t *testing.T) {
	assert.Equal(t, place.KindHostSandbox, place.KindOfClass("standard"))
	assert.Equal(t, place.KindContainer, place.KindOfClass("container"))
	assert.Equal(t, place.KindMvmd, place.KindOfClass("mvmd"))
	assert.Equal(t, place.WorkspaceKind(""), place.KindOfClass("big"))
}

func TestDaemon_AnswersTheDaemonsOwnReleaseAndProviders(t *testing.T) {
	serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})

	status, err := place.New(nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.Equal(t, place.DaemonStatus{
		Version:   "reference",
		Kind:      v1alpha1.PlacePC,
		Providers: []v1alpha1.Provider{{Name: "host-sandbox", Ready: true}},
		// The reference daemon serves the release that answers it, and runs with it off.
		DeveloperModeKnown: true,
	}, status)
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

func TestOnMvmd_ReportsABotWhoseHomeIsOfTheMvmdKindAlone(t *testing.T) {
	serveProviders(t,
		v1alpha1.Provider{Name: "host-sandbox", Ready: true},
		v1alpha1.Provider{Name: "mvmd", Ready: true},
	)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	on, err := client.OnMvmd(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, on, "the control: a bot of the host sandbox")

	require.NoError(t, client.SetKind(t.Context(), "mira", place.KindMvmd))
	on, err = client.OnMvmd(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, on)
}

func TestThroughGateway_ReportsABotOfTheHostSandboxOrMvmdAndNotOfAContainer(t *testing.T) {
	serveProviders(t,
		v1alpha1.Provider{Name: "host-sandbox", Ready: true},
		v1alpha1.Provider{Name: "container", Ready: true},
		v1alpha1.Provider{Name: "mvmd", Ready: true},
	)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	through, err := client.ThroughGateway(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, through, "a bot of the host sandbox")

	require.NoError(t, client.SetKind(t.Context(), "mira", place.KindContainer))
	through, err = client.ThroughGateway(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, through, "a bot of a container")

	require.NoError(t, client.SetKind(t.Context(), "mira", place.KindMvmd))
	through, err = client.ThroughGateway(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, through, "a bot of mvmd")
}
