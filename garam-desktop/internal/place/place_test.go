package place_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam-bot/api/daemon/v1alpha1/conformance/client"
	"github.com/garamsh/garam-bot/api/daemon/v1alpha1/reference"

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
	assert.Equal(t, []place.Bot{
		{Name: "arlo", Role: "Designer"},
		{Name: "bea", Role: "Writer"},
		{Name: "kai", Role: "Engineer"},
		{Name: "mira", Role: "Game Lead"},
		{Name: "zed", Role: "Reviewer"},
	}, bots, "the list is sorted by name, whatever order the daemon answers in")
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
	assert.Contains(t, err.Error(), "v1alpha1 "+v1alpha1.SpecRelease, "VER-3 names the release the client speaks")
}

func TestBotsOfADaemonThatIsNotThereIsUnreachableNotUnsupported(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	_, err := place.New(nil).Bots(ctx)

	require.Error(t, err)
	assert.NotErrorIs(t, err, place.ErrUnsupported)
}

func TestWatchHoldsTheBotsTheDaemonHolds(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")

	view := place.New(nil).Watch(t.Context())

	require.Eventually(t, func() bool { return len(view.Bots()) == 1 }, 10*time.Second, 5*time.Millisecond)
	assert.Equal(t, []place.Bot{{Name: "mira", Role: "Game Lead"}}, view.Bots())
}
