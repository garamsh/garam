package place_test

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveEntry serves a daemon of the current release whose one answer to
// a Bot is answer, so each sign-in it can report is read as sent.
func serveEntry(t *testing.T, status int, answer *string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+v1alpha1.VersionsPath, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"versions":[{"version":"` + v1alpha1.Version +
			`","specRelease":"` + v1alpha1.SpecRelease + `"}]}`))
	})
	mux.HandleFunc("GET "+v1alpha1.Prefix+"/objects/Bot/{name}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(*answer))
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

func TestRunsUnattended_OnlyAnAPIKeyRunsAsTheDaemonReportsItNow(t *testing.T) {
	var answer string
	serveEntry(t, http.StatusOK, &answer)
	client := place.New(nil)

	for _, c := range []struct {
		entry string
		want  bool
	}{
		{`{"authKind":"apiKey"}`, true},
		{`{"authKind":"subscription"}`, false},
		{`{"authKind":""}`, false},
		{`{}`, false},
		{`{"authKind":"oauth-from-the-future"}`, false},
		{`{"authKind":"apiKey"}`, true},
	} {
		answer = c.entry
		got, err := client.RunsUnattended(t.Context(), "mira")
		require.NoError(t, err, c.entry)
		assert.Equal(t, c.want, got, c.entry)
	}
}

func TestRunsUnattended_ABotThePlaceDoesNotHoldDoesNotRun(t *testing.T) {
	answer := `{"code":"not_found"}`
	serveEntry(t, http.StatusNotFound, &answer)

	got, err := place.New(nil).RunsUnattended(t.Context(), "nobody")

	require.NoError(t, err)
	assert.False(t, got)
}
