package nodeapi_test

import (
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/bodyadapter/nodeapi"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

const placeholder = "the-computer-placeholder"

func tokenFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(path, []byte(placeholder+"\n"), 0o600))

	return path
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
	socket := filepath.Join(t.TempDir(), "g.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	var method, address, authorization string
	var sent map[string][]string
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, address, authorization = r.Method, r.RequestURI, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&sent)
		exits(0, "")(w, r)
	})}}
	server.Start()
	defer server.Close()

	err = nodeapi.Computer{URL: "https://node.example", Namespace: "ns", Sandbox: "box",
		TokenFile: tokenFile(t), Gateway: socket}.EndProcesses(t.Context())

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
			server := httptest.NewTLSServer(tt.answer)
			defer server.Close()
			authority := filepath.Join(t.TempDir(), "ca.pem")
			require.NoError(t, os.WriteFile(authority,
				pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600))

			err := nodeapi.Computer{URL: server.URL, Namespace: "ns", Sandbox: "box",
				TokenFile: tokenFile(t), CAFile: authority}.EndProcesses(t.Context())

			require.ErrorContains(t, err, tt.says)
			assert.NotContains(t, err.Error(), placeholder)
		})
	}
	assert.False(t, followed)
}
