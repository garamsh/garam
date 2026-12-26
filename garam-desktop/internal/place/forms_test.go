package place_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveWrapped is serve with wrap in front of the reference daemon.
func serveWrapped(t *testing.T, wrap func(http.Handler) http.Handler) *reference.Server {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}})
	server := &http.Server{Handler: wrap(daemon.Handler()), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return daemon
}

// The daemon of 0.1.4 admits none of the members a later release added,
// so what the app writes names a class and states none of them.
func TestWritesTheFormTheReleaseBeforeReads(t *testing.T) {
	var mu sync.Mutex
	var written [][]byte
	serveWrapped(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/objects/Bot/") {
				body, _ := io.ReadAll(r.Body)
				r.Body = io.NopCloser(bytes.NewReader(body))
				mu.Lock()
				written = append(written, body)
				mu.Unlock()
			}
			next.ServeHTTP(w, r)
		})
	})
	client := place.New(nil)

	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, client.UpdateBot(t.Context(), "mira", settings("Art Director")))

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, written, 2)
	for _, body := range written {
		var bot struct {
			Spec struct {
				Workspaces []struct {
					Template map[string]any `json:"template"`
				} `json:"workspaces"`
				Permissions map[string]any `json:"permissions"`
			} `json:"spec"`
		}
		require.NoError(t, json.Unmarshal(body, &bot))
		require.Len(t, bot.Spec.Workspaces, 1)
		assert.Equal(t, map[string]any{"class": "standard", "lifetime": "Bot"}, bot.Spec.Workspaces[0].Template)
		assert.NotContains(t, bot.Spec.Permissions, "internet")
	}
}

// A daemon that holds no WorkspaceClass kind answers that it knows
// none, and a Bot is made and changed all the same.
func TestADaemonWithNoClassKindStillTakesABot(t *testing.T) {
	serveWrapped(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, "/objects/"+v1alpha1.KindWorkspaceClass) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(v1alpha1.Error{Error: v1alpha1.ErrNotFound, Message: "no such kind"})
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	client := place.New(nil)

	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, client.UpdateBot(t.Context(), "mira", settings("Art Director")))

	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "Art Director", described.Settings.Definition.Role)
}

// A Bot that names no class runs where the daemon answers, not where
// the app would have guessed, and a change keeps what it states.
func TestABotThatNamesNoClass(t *testing.T) {
	daemon := serveProviders(t, v1alpha1.Provider{Name: "host-sandbox", Ready: true})
	client := place.New(nil)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPut,
		"http://daemon"+v1alpha1.Prefix+"/objects/Bot/mira", strings.NewReader(
			`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira"},"spec":{`+
				`"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},`+
				`"permissions":{"internet":"Listed","egress":[{"host":"github.com"},{"host":"example.com"}]},`+
				`"workspaces":[{"name":"home","template":{"lifetime":"Bot","resources":{"cpu":"4"}}}]}}`))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	response, err := overSocket().Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, http.StatusCreated, response.StatusCode)

	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Empty(t, described.Settings.Environment.Size)
	assert.Empty(t, described.Settings.Environment.Kind, "no workspace says where yet")

	require.NoError(t, daemon.PutWorkspace(v1alpha1.Workspace{
		Name: "gb-mira", Provider: "container", Phase: "running", For: v1alpha1.Ref{Kind: v1alpha1.KindBot, Name: "mira"},
	}))
	gateway, err := client.ThroughGateway(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, gateway, "a container is not the host sandbox")

	require.NoError(t, daemon.PutWorkspace(v1alpha1.Workspace{
		Name: "gb-mira", Provider: "host-sandbox", Phase: "running", For: v1alpha1.Ref{Kind: v1alpha1.KindBot, Name: "mira"},
	}))
	described, err = client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, place.KindHostSandbox, described.Settings.Environment.Kind)
	gateway, err = client.ThroughGateway(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, gateway)

	revision := described.Revision
	require.NoError(t, client.SetKind(t.Context(), "mira", place.KindHostSandbox))
	described, err = client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, revision, described.Revision, "a bot already there is left alone")

	form := described.Settings
	form.Definition.Role = "Art Director"
	require.NoError(t, client.UpdateBot(t.Context(), "mira", form))
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"example.com"}))

	bot := rawBot(t, "mira")
	assert.Equal(t, "Art Director", bot.Spec.Persona.Role)
	require.Len(t, bot.Spec.Workspaces, 1)
	assert.Empty(t, bot.Spec.Workspaces[0].Template.Class)
	cpu := bot.Spec.Workspaces[0].Template.Resources.CPU
	require.NotNil(t, cpu)
	assert.Equal(t, "4", cpu.String())
	assert.Equal(t, declared.InternetListed, bot.Spec.Permissions.Internet)
	assert.Equal(t, []declared.EgressPermission{{Host: "github.com"}}, bot.Spec.Permissions.Egress)
}
