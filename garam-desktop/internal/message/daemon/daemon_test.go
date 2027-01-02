package daemon_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// A daemon from before messages answers 404 for their paths, which is
// not a Bot it does not hold.
func TestGive_WaitsForADaemonOlderThanMessages(t *testing.T) {
	dir, err := os.MkdirTemp("", "msg-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+v1alpha1.VersionsPath, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"versions":[{"version":"` + v1alpha1.Version + `","specRelease":"0.4.0"}]}`))
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	err = daemon.New(place.New(nil)).Give(t.Context(), "mira", "m1", message.Given{Content: "hello"})

	assert.ErrorIs(t, err, message.ErrUnreachable)
	assert.NotErrorIs(t, err, message.ErrGone)
}

// fakeDaemon serves discovery at release and takes each message,
// keeping the bodies it was given.
type fakeDaemon struct {
	reached bool
	mu      sync.Mutex
	bodies  []v1alpha1.NewMessage
	// suggestion is what every message read back suggests.
	suggestion string
	// busyWith holds the Retry-After of each next PUT the daemon answers 503.
	busyWith []string
}

// busy has the daemon answer the next PUTs 503, each with the Retry-After given.
func (d *fakeDaemon) busy(retryAfter []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.busyWith = retryAfter
}

// reaches has each message read back say its task reached GitHub.
func (d *fakeDaemon) reaches() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reached = true
}

// ends has each message read back suggest suggestion.
func (d *fakeDaemon) ends(suggestion string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.suggestion = suggestion
}

func startDaemon(t *testing.T, release string) *fakeDaemon {
	t.Helper()
	dir, err := os.MkdirTemp("", "msg-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	d := &fakeDaemon{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /daemon/v1alpha1/objects/Bot/{name}/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		d.mu.Lock()
		defer d.mu.Unlock()
		suggestion, _ := json.Marshal(d.suggestion)
		_, _ = w.Write([]byte(`{"id":"` + r.PathValue("id") + `","state":"done","outcome":"failed","reason":"signInLost","movedTo":"team@example.com","githubReached":` + strconv.FormatBool(d.reached) + `,"givenAt":"2026-12-12T00:00:00Z","suggestion":` + string(suggestion) + `}`))
	})
	mux.HandleFunc("GET "+v1alpha1.VersionsPath, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"versions":[{"version":"` + v1alpha1.Version + `","specRelease":"` + release + `"}]}`))
	})
	mux.HandleFunc("PUT "+v1alpha1.Prefix+"/objects/Bot/{name}/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var given v1alpha1.NewMessage
		_ = json.Unmarshal(body, &given)
		d.mu.Lock()
		if len(d.busyWith) > 0 {
			after := d.busyWith[0]
			d.busyWith = d.busyWith[1:]
			d.mu.Unlock()
			if after != "" {
				w.Header().Set("Retry-After", after)
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"temporarily_unavailable","message":"busy"}`))
			return
		}
		d.bodies = append(d.bodies, given)
		d.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"` + r.PathValue("id") + `","state":"waiting","givenAt":"2026-12-12T00:00:00Z"}`))
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return d
}

func (d *fakeDaemon) given() []v1alpha1.NewMessage {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]v1alpha1.NewMessage(nil), d.bodies...)
}

func TestRead_AnswersWhyTheTaskFailed(t *testing.T) {
	startDaemon(t, "0.28.0")

	result, err := daemon.New(place.New(nil)).Read(t.Context(), "bob", "m1")

	require.NoError(t, err)
	assert.Equal(t, message.Result{Ended: true, Failed: true, Reason: message.ReasonSignInLost, MovedTo: "team@example.com"}, result)
}

func TestRead_AnswersThatTheTaskReachedGitHub(t *testing.T) {
	startDaemon(t, "0.71.0").reaches()

	result, err := daemon.New(place.New(nil)).Read(t.Context(), "bob", "m1")

	require.NoError(t, err)
	assert.True(t, result.GitHubReached)
}

// No message carries an environment, so no secret reaches a bot as a
// variable (ADR-0324), and a daemon of any release since messages is
// given one.
func TestGive_GivesNoMessageAnEnvironment(t *testing.T) {
	d := startDaemon(t, "0.7.0")
	bots := daemon.New(place.New(nil))

	require.NoError(t, bots.Give(t.Context(), "bob", "m1", message.Given{Content: "hello"}))

	given := d.given()
	require.Len(t, given, 1)
	assert.Nil(t, given[0].Environment)
}

func TestGive_GivesAMessageItsFilesWhereTheDaemonTakesThem(t *testing.T) {
	d := startDaemon(t, "0.12.0")
	bots := daemon.New(place.New(nil))
	files := []message.Upload{{Name: "a.txt", Type: "text/plain", Data: []byte("alpha")}, {Name: "b.bin", Data: []byte{0, 1, 2}}}

	require.NoError(t, bots.Give(t.Context(), "ann", "m1", message.Given{Content: "hello", Files: files}))

	given := d.given()
	require.Len(t, given, 1)
	assert.Equal(t, []v1alpha1.MessageFile{
		{Name: "a.txt", Type: "text/plain", Data: []byte("alpha")},
		{Name: "b.bin", Data: []byte{0, 1, 2}},
	}, given[0].Files)
}

func TestGive_RefusesAMessageWithFilesToADaemonBefore0120SoItsTaskEnds(t *testing.T) {
	d := startDaemon(t, "0.11.0")
	bots := daemon.New(place.New(nil))

	err := bots.Give(t.Context(), "ann", "m1", message.Given{Content: "hello", Files: []message.Upload{{Name: "a.txt", Data: []byte("alpha")}}})
	require.ErrorIs(t, err, message.ErrRefused, "a daemon that waits shows the person nothing")
	assert.ErrorIs(t, err, message.ErrFilesUnsupported)
	assert.Contains(t, err.Error(), "update the daemon")
	assert.Empty(t, d.given())
	assert.ErrorIs(t, bots.Carries(t.Context()), message.ErrFilesUnsupported)

	require.NoError(t, bots.Give(t.Context(), "ann", "m2", message.Given{Content: "hello"}), "control: a message with none is given")
	assert.Len(t, d.given(), 1)
}

func TestGive_GivesAgainAfterTheDaemonAnswersBusyWaitingAsLongAsItSaysUpToABound(t *testing.T) {
	d := startDaemon(t, "0.12.0")
	var waits []time.Duration
	sleep := func(_ context.Context, w time.Duration) error { waits = append(waits, w); return nil }
	bots := daemon.New(place.New(sleep))
	d.busy([]string{"2", "99", ""})

	require.NoError(t, bots.Give(t.Context(), "ann", "m1", message.Given{Content: "hello"}))

	assert.Equal(t, []time.Duration{2 * time.Second, 10 * time.Second, time.Second}, waits,
		"as it says, no longer than the bound, and not none where it says nothing")
	assert.Len(t, d.given(), 1)
}

func TestGive_GivesUpWhereTheDaemonStaysBusy(t *testing.T) {
	d := startDaemon(t, "0.12.0")
	var waits int
	sleep := func(context.Context, time.Duration) error { waits++; return nil }
	bots := daemon.New(place.New(sleep))
	d.busy([]string{"1", "1", "1", "1", "1", "1"})

	err := bots.Give(t.Context(), "ann", "m1", message.Given{Content: "hello"})

	require.Error(t, err)
	assert.NotErrorIs(t, err, message.ErrRefused, "a busy daemon is tried again at the next pass")
	assert.Equal(t, 3, waits)
	assert.Empty(t, d.given())
}

func TestGive_RefusesFilesTheDaemonWouldRefuse(t *testing.T) {
	d := startDaemon(t, "0.12.0")
	bots := daemon.New(place.New(nil))

	err := bots.Give(t.Context(), "ann", "m1", message.Given{Content: "hello", Files: []message.Upload{{Name: "../x", Data: []byte("alpha")}}})

	require.ErrorIs(t, err, message.ErrRefused)
	assert.Empty(t, d.given())
}

func TestGive_AsksForASuggestionOnlyOfADaemonThatHasOne(t *testing.T) {
	for release, asked := range map[string]bool{"0.40.0": true, "0.39.0": false} {
		d := startDaemon(t, release)

		require.NoError(t, daemon.New(place.New(nil)).Give(t.Context(), "ann", "m1", message.Given{Content: "hello", Suggest: true}))

		given := d.given()
		require.Len(t, given, 1)
		assert.Equal(t, asked, given[0].Suggest, release)
	}
}

// A daemon before the release would take the message and run it with no
// sandbox.
func TestGive_GivesATaskForASandboxAloneToNoDaemonThatCannotKeepIt(t *testing.T) {
	alone := message.Given{Content: "hello", SandboxOnly: true}
	d := startDaemon(t, "0.53.0")
	require.NoError(t, daemon.New(place.New(nil)).Give(t.Context(), "ann", "m1", alone))
	assert.Equal(t, []v1alpha1.NewMessage{{Content: "hello", SandboxOnly: true}}, d.given())

	d = startDaemon(t, "0.52.0")
	bots := daemon.New(place.New(nil))
	require.ErrorIs(t, bots.Give(t.Context(), "ann", "m1", alone), message.ErrNoSandboxOnly)
	assert.Empty(t, d.given())
	require.NoError(t, bots.Give(t.Context(), "ann", "m2", message.Given{Content: "hello"}))
}

func TestGive_ConfirmsTheScreenOnlyToADaemonThatTakesIt(t *testing.T) {
	for release, confirmed := range map[string]bool{"0.66.0": true, "0.65.0": false} {
		d := startDaemon(t, release)

		require.NoError(t, daemon.New(place.New(nil)).Give(t.Context(), "ann", "m1", message.Given{Content: "hello", ScreenConfirmed: true}))

		given := d.given()
		require.Len(t, given, 1)
		assert.Equal(t, confirmed, given[0].ScreenConfirmed, release)
	}
}

func TestGive_NamesTheConversationOnlyToADaemonThatContinuesOne(t *testing.T) {
	for release, continues := range map[string]bool{"0.46.0": true, "0.45.0": false} {
		d := startDaemon(t, release)
		bots := daemon.New(place.New(nil))

		got, err := bots.Converses(t.Context())
		require.NoError(t, err)
		assert.Equal(t, continues, got, release)
		require.NoError(t, bots.Give(t.Context(), "ann", "m1", message.Given{Content: "hello", Conversation: "c", Earlier: "e"}))

		want := v1alpha1.NewMessage{Content: "hello"}
		if continues {
			want.Conversation, want.Earlier = "c", "e"
		}
		assert.Equal(t, []v1alpha1.NewMessage{want}, d.given(), release)
	}
}

func TestGive_GivesAMessageNearTheLongestWithoutWhatWasSaidBefore(t *testing.T) {
	d := startDaemon(t, "0.46.0")
	long := strings.Repeat("a", v1alpha1.MaxBody-1000)

	require.NoError(t, daemon.New(place.New(nil)).Give(t.Context(), "ann", "m1",
		message.Given{Content: long, Conversation: "c", Earlier: strings.Repeat("e", 2000)}))

	assert.Equal(t, []v1alpha1.NewMessage{{Content: long, Conversation: "c"}}, d.given())
}

func TestRead_DropsASuggestionThatMayNotBeShown(t *testing.T) {
	for suggestion, want := range map[string]string{"run the tests": "run the tests", "run the tests\u200b": ""} {
		d := startDaemon(t, "0.40.0")
		d.ends(suggestion)

		result, err := daemon.New(place.New(nil)).Read(t.Context(), "ann", "m1")

		require.NoError(t, err)
		assert.Equal(t, want, result.Suggestion, "%q", suggestion)
	}
}

func TestSteps_OfADaemonOlderThanStepsAreNone(t *testing.T) {
	startDaemon(t, "0.38.0")

	changes, err := daemon.New(place.New(nil)).Steps(t.Context(), "mira", "m1", 0)

	require.NoError(t, err)
	assert.Equal(t, message.StepChanges{}, changes)
}

func TestStop_OfADaemonOlderThanStopsSaysToUpdateIt(t *testing.T) {
	startDaemon(t, "0.38.0")

	err := daemon.New(place.New(nil)).Stop(t.Context(), "mira", "m1")

	assert.ErrorIs(t, err, message.ErrNoStop)
}
