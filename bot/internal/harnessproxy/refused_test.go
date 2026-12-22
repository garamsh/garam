package harnessproxy

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxy_AToolsRefusalOfItsTokenIsNoSignInForTheHarnessAndAModelsIs(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://tool.example"`)
		http.Error(w, "sign in", http.StatusUnauthorized)
	}))
	t.Cleanup(upstream.Close)
	token := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(token, []byte("t"), 0o600))
	for name, c := range map[string]struct {
		tool   bool
		status int
	}{"tool": {true, http.StatusBadGateway}, "model": {false, http.StatusUnauthorized}} {
		t.Run(name, func(t *testing.T) {
			p, err := Start(upstream.URL+"/", token, "", c.tool, slog.New(slog.DiscardHandler))
			require.NoError(t, err)
			t.Cleanup(p.Close)
			resp, err := http.Post(p.URL()+"/", "application/json", http.NoBody)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.Equal(t, c.status, resp.StatusCode, string(body))
			if c.tool {
				assert.Empty(t, resp.Header.Get("WWW-Authenticate"))
			}
		})
	}
}
