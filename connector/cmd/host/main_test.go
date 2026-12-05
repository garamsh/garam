package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	daemon "github.com/garamsh/garam-bot/api/daemon/v1alpha1"
	daemonreference "github.com/garamsh/garam-bot/api/daemon/v1alpha1/reference"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam-bot/api/cluster-connection/v1alpha1/reference"

	"github.com/garamsh/garam/connector"
)

// lockedBuffer is a log the connector writes while the test runs.
type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// startGaram serves interface 4's reference server over TLS, and writes
// its root to a file.
func startGaram(t *testing.T) (server *reference.Server, url, caFile string) {
	t.Helper()
	listening := httptest.NewUnstartedServer(nil)
	url = "https://" + listening.Listener.Addr().String()
	server = reference.New(reference.Config{BaseURL: url,
		PageSize: 10, RegistrationLimit: 100, Now: time.Now, Random: rand.Reader})
	listening.Config.Handler = server.Handler()
	listening.StartTLS()
	t.Cleanup(listening.Close)
	caFile = filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: listening.Certificate().Raw}), 0o600))
	return server, url, caFile
}

func mintToken(t *testing.T, server *reference.Server) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	server.Fixture().ServeHTTP(recorder, httptest.NewRequest(
		http.MethodPost, "/mint-token", bytes.NewBufferString("{}")))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var minted struct {
		RegistrationToken string `json:"registrationToken"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &minted))
	require.NotEmpty(t, minted.RegistrationToken)
	return minted.RegistrationToken
}

// startDaemon serves interface 12's reference daemon on a socket, and
// answers a client of it for what the desktop app does.
func startDaemon(t *testing.T) (socket string, app *http.Client,
	stop func()) {
	t.Helper()
	// A socket's path is short, which t.TempDir's is not.
	dir, err := os.MkdirTemp("", "d")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	socket = filepath.Join(dir, "run", "api.sock")
	listener, err := daemon.Listen(socket, -1)
	require.NoError(t, err)
	server := daemonreference.New(daemonreference.Options{
		Admitted: []int{os.Getuid()}})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() {
		served <- daemonreference.Serve(ctx, listener, server.Handler())
	}()
	stop = sync.OnceFunc(func() { cancel(); <-served })
	t.Cleanup(stop)
	app = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	return socket, app, stop
}

// hand gives the daemon a token, as the desktop app does (REG-1).
func hand(t *testing.T, app *http.Client, token string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"controller": "garam", "token": token})
	require.NoError(t, err)
	response, err := app.Post("http://localhost/daemon/v1alpha1/registrations",
		"application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer func() { assert.NoError(t, response.Body.Close()) }()
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var created daemon.Registration
	require.NoError(t, json.NewDecoder(response.Body).Decode(&created))
	return created.ID
}

// settled waits for a registration to reach a final state.
func settled(t *testing.T, app *http.Client, id string) daemon.Registration {
	t.Helper()
	var got daemon.Registration
	require.Eventually(t, func() bool {
		response, err := app.Get(
			"http://localhost/daemon/v1alpha1/registrations/" + id)
		if err != nil {
			return false
		}
		read, err := io.ReadAll(response.Body)
		if response.Body.Close() != nil || err != nil ||
			json.Unmarshal(read, &got) != nil {
			return false
		}
		return got.State == daemon.RegistrationRegistered ||
			got.State == daemon.RegistrationFailed
	}, time.Minute, 100*time.Millisecond)
	return got
}

// binding answers the identity file's record and key.
func binding(t *testing.T, file []byte) string {
	t.Helper()
	var read struct {
		Binding json.RawMessage `json:"binding"`
	}
	require.NoError(t, json.Unmarshal(file, &read))
	return string(read.Binding)
}

func TestHost_RegistersTheTokenTheDaemonHolds(t *testing.T) {
	garam, url, caFile := startGaram(t)
	socket, app, _ := startDaemon(t)
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv(connector.EnvServerURL, url)
	t.Setenv(connector.EnvCAFile, caFile)
	t.Setenv(connector.EnvStateDir, state)
	t.Setenv(daemon.SocketEnv, socket)
	log := &lockedBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	go func() {
		stopped <- run(ctx, slog.New(slog.NewJSONHandler(log, nil)))
	}()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-stopped)
	})

	token := mintToken(t, garam)
	registered := settled(t, app, hand(t, app, token))

	require.Equal(t, daemon.RegistrationRegistered, registered.State,
		registered.Message)
	identity := filepath.Join(state, "identity.json")
	info, err := os.Stat(identity)
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o600), info.Mode().Perm())
	kept, err := os.ReadFile(identity)
	require.NoError(t, err)
	assert.Contains(t, string(kept), "PRIVATE KEY")
	assert.NotContains(t, string(kept), token)
	assert.NotContains(t, log.String(), token)
	assert.NotContains(t, log.String(), "PRIVATE KEY")

	// A spent token is reported Failed, and the identity held stays.
	refused := settled(t, app, hand(t, app, token))
	assert.Equal(t, daemon.RegistrationFailed, refused.State)
	assert.NotEmpty(t, refused.Message)
	after, err := os.ReadFile(identity)
	require.NoError(t, err)
	assert.JSONEq(t, binding(t, kept), binding(t, after))
}

// putBot puts a cluster-owned Bot into the daemon (OBJ-5).
func putBot(t *testing.T, app *http.Client, name string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPut,
		"http://localhost/daemon/v1alpha1/objects/Bot/"+name,
		strings.NewReader(`{"apiVersion":"bot.garam.sh/v1alpha1",`+
			`"kind":"Bot","metadata":{"name":"`+name+`"},"spec":{`+
			`"persona":{"role":"Lead"},"agent":{"harness":"claude-code"}}}`))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-None-Match", "*")
	response, err := app.Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, http.StatusCreated, response.StatusCode)
}

// reported waits until the report garam keeps of record shows the Bot
// name with reason, and answers it.
func reported(t *testing.T, server *reference.Server,
	record, name, reason string) reference.Report {
	t.Helper()
	var got reference.Report
	require.Eventually(t, func() bool {
		recorder := httptest.NewRecorder()
		server.Fixture().ServeHTTP(recorder, httptest.NewRequest(
			http.MethodPost, "/latest-report",
			strings.NewReader(`{"cluster":"`+record+`"}`)))
		var latest reference.LatestReport
		if json.Unmarshal(recorder.Body.Bytes(), &latest) != nil ||
			latest.Report == nil {
			return false
		}
		got = *latest.Report
		for _, object := range got.Objects {
			var status struct {
				Conditions []struct{ Type, Reason string } `json:"conditions"`
			}
			if object.Name != name ||
				json.Unmarshal(object.Status, &status) != nil {
				continue
			}
			for _, condition := range status.Conditions {
				if condition.Type == "Available" && condition.Reason == reason {
					return true
				}
			}
		}
		return false
	}, 15*time.Second, 100*time.Millisecond)
	return got
}

func TestHost_ReportsThePlaceToGaram(t *testing.T) {
	garam, url, caFile := startGaram(t)
	socket, app, stopDaemon := startDaemon(t)
	t.Setenv(connector.EnvServerURL, url)
	t.Setenv(connector.EnvCAFile, caFile)
	t.Setenv(connector.EnvStateDir, filepath.Join(t.TempDir(), "state"))
	t.Setenv(daemon.SocketEnv, socket)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	go func() { stopped <- run(ctx, slog.New(slog.DiscardHandler)) }()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-stopped)
	})
	register := func() string {
		got := settled(t, app, hand(t, app, mintToken(t, garam)))
		require.Equal(t, daemon.RegistrationRegistered, got.State, got.Message)
		return strings.TrimPrefix(got.Message, "registered as ")
	}
	putBot(t, app, "lead")
	record := register()

	first := reported(t, garam, record, "lead", "Starting")

	assert.Equal(t, "apply", first.Connector.Mode)
	assert.Equal(t, []string{"default"}, first.Connector.Namespaces)
	require.NotNil(t, first.Connector.ContactInterval)
	assert.Equal(t, 60, *first.Connector.ContactInterval)
	require.Len(t, first.Objects, 1)
	assert.Equal(t, "cluster", first.Objects[0].Owner)
	assert.NotEmpty(t, first.Objects[0].Spec)

	// A change is reported (REP-4).
	putBot(t, app, "second")
	reported(t, garam, record, "second", "Starting")

	// A new registration is reported to at once.
	again := register()
	require.NotEqual(t, record, again)
	reported(t, garam, again, "lead", "Starting")

	stopDaemon()
	silent := reported(t, garam, again, "lead", "NotReady")
	assert.Len(t, silent.Objects, 2)
}

func TestHost_ReportsADeclarationsOutcome(t *testing.T) {
	garam, url, caFile := startGaram(t)
	socket, app, _ := startDaemon(t)
	t.Setenv(connector.EnvServerURL, url)
	t.Setenv(connector.EnvCAFile, caFile)
	t.Setenv(connector.EnvStateDir, filepath.Join(t.TempDir(), "state"))
	t.Setenv(daemon.SocketEnv, socket)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	go func() { stopped <- run(ctx, slog.New(slog.DiscardHandler)) }()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-stopped)
	})
	got := settled(t, app, hand(t, app, mintToken(t, garam)))
	require.Equal(t, daemon.RegistrationRegistered, got.State, got.Message)
	record := strings.TrimPrefix(got.Message, "registered as ")

	// A namespace the daemon does not hold has an outcome with no
	// binding in place.
	body, err := json.Marshal(map[string]any{"cluster": record,
		"object": map[string]any{
			"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Bot",
			"metadata": map[string]any{
				"namespace": "elsewhere", "name": "x"},
			"spec": map[string]any{
				"persona": map[string]any{"role": "Lead"},
				"agent":   map[string]any{"harness": "claude-code"}}}})
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	garam.Fixture().ServeHTTP(recorder, httptest.NewRequest(
		http.MethodPost, "/declare", bytes.NewReader(body)))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	// A change of the daemon's has the report sent at once.
	attempts := 0
	require.Eventually(t, func() bool {
		attempts++
		putBot(t, app, "lead-"+strconv.Itoa(attempts))
		recorder := httptest.NewRecorder()
		garam.Fixture().ServeHTTP(recorder, httptest.NewRequest(
			http.MethodPost, "/latest-report",
			strings.NewReader(`{"cluster":"`+record+`"}`)))
		return strings.Contains(recorder.Body.String(),
			"namespaceNotWatched")
	}, 30*time.Second, time.Second)
}
