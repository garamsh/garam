package daemon_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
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

	err = daemon.New(place.New(nil), nil).Give(t.Context(), "mira", "m1", "hello", nil)

	assert.ErrorIs(t, err, message.ErrUnreachable)
	assert.NotErrorIs(t, err, message.ErrGone)
}

// envValue stands for a secret the bot's owner granted.
const envValue = "granted-secret-value-61b0"

// fakeDaemon serves discovery at release and takes each message,
// keeping the bodies it was given.
type fakeDaemon struct {
	mu     sync.Mutex
	bodies []v1alpha1.NewMessage
	// busyWith holds the Retry-After of each next PUT the daemon answers 503.
	busyWith []string
}

// busy has the daemon answer the next PUTs 503, each with the Retry-After given.
func (d *fakeDaemon) busy(retryAfter []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.busyWith = retryAfter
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

// granted answers envValue as API_KEY for the bot bob alone.
func granted(_ context.Context, bot string) (map[string]string, error) {
	if bot == "bob" {
		return map[string]string{"API_KEY": envValue}, nil
	}
	return map[string]string{}, nil
}

func TestGive_GivesEachMessageItsBotsEnvironmentReadThen(t *testing.T) {
	d := startDaemon(t, "0.8.0")
	bots := daemon.New(place.New(nil), granted)

	require.NoError(t, bots.Give(t.Context(), "bob", "m1", "hello", nil))
	require.NoError(t, bots.Give(t.Context(), "ann", "m2", "hello", nil))

	given := d.given()
	require.Len(t, given, 2)
	assert.Equal(t, map[string]string{"API_KEY": envValue}, given[0].Environment, "a bot given the secret")
	assert.Empty(t, given[1].Environment, "a bot not given it")
}

func TestGive_GivesAMessageWithAnEnvironmentNoDaemonBefore080(t *testing.T) {
	d := startDaemon(t, "0.7.0")
	bots := daemon.New(place.New(nil), granted)

	err := bots.Give(t.Context(), "bob", "m1", "hello", nil)
	require.ErrorIs(t, err, message.ErrUnreachable, "an earlier daemon would drop the variables")
	assert.NotContains(t, err.Error(), envValue)
	assert.Empty(t, d.given())

	require.NoError(t, bots.Give(t.Context(), "ann", "m2", "hello", nil), "control: a message with none is given")
	assert.Len(t, d.given(), 1)
}

func TestGive_GivesNothingWhereTheEnvironmentIsNotRead(t *testing.T) {
	d := startDaemon(t, "0.8.0")
	bots := daemon.New(place.New(nil), func(context.Context, string) (map[string]string, error) {
		return nil, errors.New("the keyring answered nothing")
	})

	err := bots.Give(t.Context(), "bob", "m1", "hello", nil)
	require.Error(t, err)
	assert.NotErrorIs(t, err, message.ErrRefused, "a keyring that does not answer is tried again")
	assert.Empty(t, d.given(), "a message is not given without the variables its bot was given")

	// A grant kept under a name the harness now reserves, as the hub's
	// wiring answers it: the message ends refused, naming the variable.
	bots = daemon.New(place.New(nil), func(context.Context, string) (map[string]string, error) {
		return nil, fmt.Errorf("%w: %w", message.ErrRefused, errors.New("reserved variable LD_AUDIT"))
	})
	err = bots.Give(t.Context(), "bob", "m1", "hello", nil)
	require.ErrorIs(t, err, message.ErrRefused)
	assert.Contains(t, err.Error(), "LD_AUDIT")
	assert.Empty(t, d.given())

	bots = daemon.New(place.New(nil), func(context.Context, string) (map[string]string, error) {
		return map[string]string{"API-KEY": envValue}, nil
	})
	err = bots.Give(t.Context(), "bob", "m1", "hello", nil)
	require.ErrorIs(t, err, message.ErrRefused)
	assert.NotContains(t, err.Error(), envValue, "a refusal names the variable, never its value")
	assert.Empty(t, d.given())
}

func TestGive_GivesAMessageItsFilesWhereTheDaemonTakesThem(t *testing.T) {
	d := startDaemon(t, "0.12.0")
	bots := daemon.New(place.New(nil), nil)
	files := []message.Upload{{Name: "a.txt", Type: "text/plain", Data: []byte("alpha")}, {Name: "b.bin", Data: []byte{0, 1, 2}}}

	require.NoError(t, bots.Give(t.Context(), "ann", "m1", "hello", files))

	given := d.given()
	require.Len(t, given, 1)
	assert.Equal(t, []v1alpha1.MessageFile{
		{Name: "a.txt", Type: "text/plain", Data: []byte("alpha")},
		{Name: "b.bin", Data: []byte{0, 1, 2}},
	}, given[0].Files)
}

func TestGive_RefusesAMessageWithFilesToADaemonBefore0120SoItsTaskEnds(t *testing.T) {
	d := startDaemon(t, "0.11.0")
	bots := daemon.New(place.New(nil), nil)

	err := bots.Give(t.Context(), "ann", "m1", "hello", []message.Upload{{Name: "a.txt", Data: []byte("alpha")}})
	require.ErrorIs(t, err, message.ErrRefused, "a daemon that waits shows the person nothing")
	assert.ErrorIs(t, err, message.ErrFilesUnsupported)
	assert.Contains(t, err.Error(), "update the daemon")
	assert.Empty(t, d.given())
	assert.ErrorIs(t, bots.Carries(t.Context()), message.ErrFilesUnsupported)

	require.NoError(t, bots.Give(t.Context(), "ann", "m2", "hello", nil), "control: a message with none is given")
	assert.Len(t, d.given(), 1)
}

func TestGive_GivesAgainAfterTheDaemonAnswersBusyWaitingAsLongAsItSaysUpToABound(t *testing.T) {
	d := startDaemon(t, "0.12.0")
	var waits []time.Duration
	sleep := func(_ context.Context, w time.Duration) error { waits = append(waits, w); return nil }
	bots := daemon.New(place.New(sleep), nil)
	d.busy([]string{"2", "99", ""})

	require.NoError(t, bots.Give(t.Context(), "ann", "m1", "hello", nil))

	assert.Equal(t, []time.Duration{2 * time.Second, 10 * time.Second, time.Second}, waits,
		"as it says, no longer than the bound, and not none where it says nothing")
	assert.Len(t, d.given(), 1)
}

func TestGive_GivesUpWhereTheDaemonStaysBusy(t *testing.T) {
	d := startDaemon(t, "0.12.0")
	var waits int
	sleep := func(context.Context, time.Duration) error { waits++; return nil }
	bots := daemon.New(place.New(sleep), nil)
	d.busy([]string{"1", "1", "1", "1", "1", "1"})

	err := bots.Give(t.Context(), "ann", "m1", "hello", nil)

	require.Error(t, err)
	assert.NotErrorIs(t, err, message.ErrRefused, "a busy daemon is tried again at the next pass")
	assert.Equal(t, 3, waits)
	assert.Empty(t, d.given())
}

func TestGive_RefusesFilesTheDaemonWouldRefuse(t *testing.T) {
	d := startDaemon(t, "0.12.0")
	bots := daemon.New(place.New(nil), nil)

	err := bots.Give(t.Context(), "ann", "m1", "hello", []message.Upload{{Name: "../x", Data: []byte("alpha")}})

	require.ErrorIs(t, err, message.ErrRefused)
	assert.Empty(t, d.given())
}
