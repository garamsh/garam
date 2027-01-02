package place_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/conformance/client"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/lib/errorx"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// suiteClient adapts the place client to garam-bot's client suite
// (interface 12's conformance): the suite hands each call a clock of
// its own, which the place client waits by.
type suiteClient struct{}

var _ client.Client = suiteClient{}

func (suiteClient) Check(ctx context.Context, p client.Place) error {
	err := place.New(p.Sleep).Check(ctx)
	if errors.Is(err, place.ErrUnsupported) {
		return errors.Join(client.ErrUnsupported, err)
	}
	return err
}

func (suiteClient) Watch(ctx context.Context, p client.Place) (client.View, error) {
	return suiteView{place.New(p.Sleep).Watch(ctx)}, nil
}

func (suiteClient) Claim(ctx context.Context, p client.Place, id string) (string, error) {
	return place.New(p.Sleep).Claim(ctx, id)
}

func (suiteClient) Delete(ctx context.Context, p client.Place, owner, kind, name string) error {
	return place.New(p.Sleep).Delete(ctx, owner, kind, name)
}

type suiteView struct{ view *place.View }

func (v suiteView) Place() v1alpha1.Place              { return v.view.Place() }
func (v suiteView) Objects() map[string]v1alpha1.Entry { return v.view.Objects() }

// The place client passes the client suite of interface 12 at the
// pinned api tag.
func TestClientSuite(t *testing.T) {
	client.Run(t, suiteClient{})
}

// serve starts the reference daemon on a socket the environment names
// and returns it. The socket's directory is short and outside the
// test's long name, which a socket path cannot hold.
func serve(t *testing.T) *reference.Server {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}})
	server := &http.Server{Handler: daemon.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return daemon
}

func addBot(t *testing.T, daemon *reference.Server, name, role string) {
	t.Helper()
	data := []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"` + name +
		`","namespace":"default"},"spec":{"persona":{"role":"` + role + `"},"agent":{"harness":"claude-code"}}}`)
	require.NoError(t, daemon.AddFile(data))
}

// idle is a started Bot with no task.
func idle(name, role string) place.Bot {
	return place.Bot{Name: name, Role: role, Harness: "claude-code", Activity: v1alpha1.Activity{Finished: []v1alpha1.FinishedTask{}}}
}

// The first scaffold's test: the place's Bots, listed from the
// reference daemon.
func TestBotsListsThePlacesBotsFromTheReferenceDaemon(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")
	addBot(t, daemon, "kai", "Engineer")
	addBot(t, daemon, "arlo", "Designer")
	addBot(t, daemon, "zed", "Reviewer")
	addBot(t, daemon, "bea", "Writer")

	bots, err := place.New(nil).Bots(t.Context())

	require.NoError(t, err)
	assert.NotEmpty(t, bots[0].Identity, "the daemon's identity of it is read")
	assert.Equal(t, []place.Bot{
		idle("arlo", "Designer"),
		idle("bea", "Writer"),
		idle("kai", "Engineer"),
		idle("mira", "Game Lead"),
		idle("zed", "Reviewer"),
	}, withoutAvailability(bots), "the list is sorted by name, whatever order the daemon answers in")
}

func TestBotsOfAPlaceWithNoBotIsAnEmptyListNotNil(t *testing.T) {
	serve(t)

	bots, err := place.New(nil).Bots(t.Context())

	require.NoError(t, err)
	assert.NotNil(t, bots, "the page reads null as no answer, and [] as no Bot")
	assert.Empty(t, bots)
}

func TestBotsNamesBothReleasesWhereTheDaemonServesNoneItSpeaks(t *testing.T) {
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	old := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.0.4"}],` +
			`"daemon":{"version":"old"},"declaration":{"versions":[]}}`))
	})
	server := &http.Server{Handler: old}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	_, err = place.New(nil).Bots(t.Context())

	require.ErrorIs(t, err, place.ErrUnsupported)
	assert.Contains(t, err.Error(), "v1alpha1 0.0.4", "VER-3 names the release the daemon serves")
	assert.Contains(t, err.Error(), "v1alpha1 0.1.0", "VER-3 names the release the client speaks")
}

func TestBotsOfADaemonThatIsNotThereIsUnreachableNotUnsupported(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	_, err := place.New(nil).Bots(ctx)

	require.Error(t, err)
	assert.NotErrorIs(t, err, place.ErrUnsupported)
	assert.ErrorIs(t, err, place.ErrUnreachable)
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "place.unreachable", code, "the page words it by its code")
	assert.NotContains(t, err.Error(), "none.sock", "its text reaches the page")
}

// withoutAvailability drops the condition, which carries the daemon's
// clock, and what the place says of the object, whose revision and
// identity are the daemon's; their own tests read them.
func withoutAvailability(bots []place.Bot) []place.Bot {
	for i := range bots {
		bots[i].Available = nil
		bots[i].Held = place.Held{}
		bots[i].Identity = ""
	}
	return bots
}

func TestWatchHoldsTheBotsTheDaemonHolds(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")

	view := place.New(nil).Watch(t.Context())

	require.Eventually(t, func() bool { return len(view.Bots()) == 1 }, 10*time.Second, 5*time.Millisecond)
	assert.Equal(t, []place.Bot{idle("mira", "Game Lead")}, withoutAvailability(view.Bots()))
}

func TestWatchFollowsABotsTaskUntilItFinishes(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")
	view := place.New(nil).Watch(t.Context())
	require.Eventually(t, func() bool { return len(view.Bots()) == 1 }, 10*time.Second, 5*time.Millisecond)

	require.NoError(t, daemon.StartTask("mira", "review the level"))

	require.Eventually(t, func() bool { return view.Bots()[0].Activity.Current != nil }, 10*time.Second, 5*time.Millisecond)
	assert.Equal(t, "review the level", view.Bots()[0].Activity.Current.Summary)

	require.NoError(t, daemon.EndTask("mira", "abandoned", nil, 0))

	require.Eventually(t, func() bool { return len(view.Bots()[0].Activity.Finished) == 1 }, 10*time.Second, 5*time.Millisecond)
	activity := view.Bots()[0].Activity
	assert.Nil(t, activity.Current)
	assert.Equal(t, "review the level", activity.Finished[0].Summary)
	assert.Equal(t, "unknown", activity.Finished[0].Outcome, "VER-5: an outcome the client does not know")
}

func TestBotsCarryTheDaemonsAvailableCondition(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")
	client := place.New(nil)

	bots, err := client.Bots(t.Context())

	require.NoError(t, err)
	require.NotNil(t, bots[0].Available)
	assert.Equal(t, "False", bots[0].Available.Status)
	assert.Equal(t, "Starting", bots[0].Available.Reason)
	assert.False(t, bots[0].Available.Since.IsZero())

	bot, err := client.Stop(t.Context(), "mira", place.StopNow)

	require.NoError(t, err)
	assert.Equal(t, "Stopped", bot.Available.Reason)
}

func TestStop_OfABusyBot(t *testing.T) {
	tests := []struct {
		name     string
		mode     place.StopMode
		stopped  bool
		stopping bool
	}{
		{name: "no mode waits for the task", mode: "", stopping: true},
		{name: "after-current waits for the task", mode: place.StopAfterCurrent, stopping: true},
		{name: "now stops at once", mode: place.StopNow, stopped: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			daemon := serve(t)
			addBot(t, daemon, "mira", "Game Lead")
			require.NoError(t, daemon.StartTask("mira", "review the level"))

			bot, err := place.New(nil).Stop(t.Context(), "mira", tt.mode)

			require.NoError(t, err)
			assert.Equal(t, tt.stopped, bot.Stopped)
			assert.Equal(t, tt.stopping, bot.Stopping)
			assert.Equal(t, tt.stopping, bot.Activity.Current != nil, "a task runs on only while the stop is pending")
		})
	}
}

func TestStart_CancelsAPendingStopAndStartsAStoppedBot(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")
	require.NoError(t, daemon.StartTask("mira", "review the level"))
	client := place.New(nil)

	_, err := client.Stop(t.Context(), "mira", place.StopAfterCurrent)
	require.NoError(t, err)
	bot, err := client.Start(t.Context(), "mira")

	require.NoError(t, err)
	assert.False(t, bot.Stopping)
	assert.False(t, bot.Stopped)

	_, err = client.Stop(t.Context(), "mira", place.StopNow)
	require.NoError(t, err)
	bot, err = client.Start(t.Context(), "mira")

	require.NoError(t, err)
	assert.False(t, bot.Stopped)
}

func TestStop_NamesTheDaemonsRefusal(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")
	tests := []struct {
		name string
		bot  string
		mode place.StopMode
		want string
	}{
		{name: "no such Bot", bot: "nobody", mode: place.StopNow, want: "404"},
		{name: "unknown mode", bot: "mira", mode: "later", want: "400"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := place.New(nil).Stop(t.Context(), tt.bot, tt.mode)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

// A 0.1.0 daemon ignores the mode and would stop at once (STOP-5).
func TestStop_AfterCurrentAsksNothingOfADaemonTooOldToWait(t *testing.T) {
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	var posted atomic.Bool
	old := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.1.0"}]}`))
	})
	server := &http.Server{Handler: old}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	_, err = place.New(nil).Stop(t.Context(), "mira", place.StopAfterCurrent)

	require.ErrorIs(t, err, place.ErrUnsupported)
	assert.Contains(t, err.Error(), "v1alpha1 0.2.0")
	assert.False(t, posted.Load())
}
