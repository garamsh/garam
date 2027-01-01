package nodeapi_test

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/bodyadapter/nodeapi"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

const placeholder = "the-computer-placeholder"

// gateway answers on a socket as a container's gateway does, and returns it and the computer
// reached through it.
func gateway(t *testing.T, answer http.HandlerFunc) nodeapi.Computer {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "g.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: answer}}
	server.Start()
	t.Cleanup(server.Close)

	return nodeapi.Computer{URL: "https://node.example", Namespace: "ns", Sandbox: "box", Token: placeholder, Gateway: socket}
}

// exits answers an exec as the node API does, with said on stderr and then the exit code.
func exits(code int, said string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"stream": "stderr", "data": []byte(said)})
		_ = json.NewEncoder(w).Encode(map[string]any{"exit": map[string]any{"code": code}})
	}
}

func TestHelperPath_IsWhereThePlacePutsTheHelper(t *testing.T) {
	assert.Equal(t, podguest.HelperPath, nodeapi.HelperPath)
}

func TestComputer_TellsTheGatewayTheWholeAddressAndRunsTheHelper(t *testing.T) {
	var method, address, authorization string
	var sent map[string][]string
	computer := gateway(t, func(w http.ResponseWriter, r *http.Request) {
		method, address, authorization = r.Method, r.RequestURI, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&sent)
		exits(0, "")(w, r)
	})

	err := computer.EndProcesses(t.Context())

	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, method)
	assert.Equal(t, "http://node.example:443/v1/namespaces/ns/sandboxes/box/exec", address)
	assert.Equal(t, "Bearer "+placeholder, authorization)
	assert.Equal(t, []string{nodeapi.HelperPath, "end"}, sent["command"])
}

func TestComputer_FailsWhereNothingSaysThatTheComputerIsEmpty(t *testing.T) {
	followed := false
	for name, tt := range map[string]struct {
		answer http.HandlerFunc
		says   string
	}{
		"a process is left": {exits(1, "left running: 9 sleep"), "left running: 9 sleep"},
		"no exit":           {func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"stream":"stdout"}`)) }, "broke off"},
		"refused":           {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, "403"},
		"redirected": {func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/elsewhere" {
				followed = true
				exits(0, "")(w, r)
				return
			}
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
		}, "307"},
	} {
		t.Run(name, func(t *testing.T) {
			err := gateway(t, tt.answer).EndProcesses(t.Context())

			require.ErrorContains(t, err, tt.says)
			assert.NotContains(t, err.Error(), placeholder)
		})
	}
	assert.False(t, followed)
}
