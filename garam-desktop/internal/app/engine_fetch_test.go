package app_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveEngines serves a daemon of release whose engines route answers
// status and body, and returns the requests for a fetch it was asked.
func serveEngines(t *testing.T, release string, status int, body string) *[]string {
	t.Helper()
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	asked := &[]string{}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == v1alpha1.VersionsPath {
			_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"` + release + `"}]}`))
			return
		}
		if r.Method == http.MethodPost {
			*asked = append(*asked, r.URL.Path)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return asked
}

const enginesBody = `{"items":[
 {"harness":"claude-code","version":"2","installed":"1","downloadBytes":200,"maker":"Anthropic","license":"theirs","terms":"https://example.com/terms"},
 {"harness":"codex","version":"1","downloadBytes":120,"download":{"bytes":47}},
 {"harness":"opencode","version":"1","downloadBytes":60,"failure":"somethingNew"},
 {"harness":"other","version":"1","downloadBytes":1,"failure":"refused"}]}`

func TestEngineFetchService_SaysWhatThePlaceSays(t *testing.T) {
	asked := serveEngines(t, "0.68.0", http.StatusOK, enginesBody)
	service := app.NewEngineFetchService(place.New(nil))

	got, err := service.List(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []app.EngineFetch{
		{Harness: "claude-code", Installed: true, Size: 200, Maker: "Anthropic", License: "theirs", Terms: "https://example.com/terms"},
		{Harness: "codex", Size: 120, Fetching: true, Done: 47},
		{Harness: "opencode", Size: 60, Failure: v1alpha1.EngineFailureFailed},
		{Harness: "other", Size: 1, Failure: v1alpha1.EngineFailureRefused},
	}, got)
	assert.Empty(t, *asked, "a list starts no fetch")
	held, err := app.HeldEngines(place.New(nil))(t.Context())
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"claude-code": true, "codex": false, "opencode": false, "other": false}, held)
}

func TestEngineFetchService_AsksForAFetchAndItsEnd(t *testing.T) {
	asked := serveEngines(t, "0.68.0", http.StatusOK, `{}`)
	service := app.NewEngineFetchService(place.New(nil))

	require.NoError(t, service.Fetch(t.Context(), "codex"))
	require.NoError(t, service.Stop(t.Context(), "codex"))

	assert.Equal(t, []string{
		v1alpha1.Prefix + "/engines/codex/download", v1alpha1.Prefix + "/engines/codex/cancel",
	}, *asked)
}

// A place that fetches no engine serves no such route (ENGINE-1).
func TestEngineFetchService_HasNothingWhereThePlaceFetchesNone(t *testing.T) {
	serveEngines(t, "0.68.0", http.StatusNotFound, `{"error":{"code":"not_found"}}`)

	got, err := app.NewEngineFetchService(place.New(nil)).List(t.Context())

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestEngineFetchService_AsksNothingOfAPCThatInstallsItsOwn(t *testing.T) {
	asked := serveEngines(t, "0.68.0", http.StatusOK, enginesBody)
	service := app.NewEngineFetchService(nil)

	got, err := service.List(t.Context())
	require.NoError(t, err)
	require.NoError(t, service.Fetch(t.Context(), "codex"))

	assert.Empty(t, got)
	assert.Empty(t, *asked)
}

// A place of the release before has other routes or none: it is not
// asked to fetch.
func TestEngineFetchService_AsksNothingOfAnEarlierPlace(t *testing.T) {
	asked := serveEngines(t, "0.67.0", http.StatusOK, enginesBody)
	service := app.NewEngineFetchService(place.New(nil))

	require.Error(t, service.Fetch(t.Context(), "codex"))

	assert.Empty(t, *asked)
}

func TestHeldEngines_FailsWhereThePlaceDoesNotAnswer(t *testing.T) {
	serveEngines(t, "0.68.0", http.StatusInternalServerError, `{}`)

	_, err := app.HeldEngines(place.New(nil))(t.Context())

	require.Error(t, err)
}

// An earlier place holds none that it can fetch, which is an answer.
func TestHeldEngines_HasNoneOfAnEarlierPlace(t *testing.T) {
	serveEngines(t, "0.67.0", http.StatusOK, enginesBody)

	held, err := app.HeldEngines(place.New(nil))(t.Context())

	require.NoError(t, err)
	assert.Empty(t, held)
}
