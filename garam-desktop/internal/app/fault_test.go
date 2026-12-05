package app_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestBots_ReadsEachBotsFault(t *testing.T) {
	entry := func(name string, stopped bool, status, reason string) string {
		return fmt.Sprintf(`{"stopped":%t,"object":{"kind":"Bot","metadata":{"name":%q},"status":{"conditions":[`+
			`{"type":"Available","status":%q,"reason":%q,"lastTransitionTime":"2026-12-05T14:02:00Z"}]}}}`,
			stopped, name, status, reason)
	}
	list := `{"items":[` + strings.Join([]string{
		entry("a", false, "False", "Unresponsive"),
		entry("b", false, "False", "Failed"),
		entry("c", false, "False", "BotInvalid"),
		entry("d", true, "False", "Failed"),
		entry("e", false, "True", "Available"),
		entry("f", false, "False", "Starting"),
	}, ",") + `]}`
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == v1alpha1.VersionsPath {
			_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.2.0"}]}`))
			return
		}
		_, _ = w.Write([]byte(list))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	faults := map[string]place.Fault{}
	for _, bot := range listing(t).Bots {
		faults[bot.Name] = bot.Fault
	}

	assert.Equal(t, map[string]place.Fault{
		"a": place.Unresponsive, "b": place.FailedStart, "c": place.FailedStart,
		"d": place.NoFault, "e": place.NoFault, "f": place.NoFault,
	}, faults)
}
