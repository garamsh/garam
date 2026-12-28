package harnessproxy

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The environment's proxy is read once a process, so this is the package's one test that sets it.
func TestStart_ReachesTheEgressGatewaysLLMListenerThroughTheEnvironmentsProxy(t *testing.T) {
	var got *http.Request
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		_, _ = io.WriteString(w, "listened")
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("http_proxy", proxy.URL)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
	key := filepath.Join(t.TempDir(), "key")
	require.NoError(t, os.WriteFile(key, []byte("garam-secret-placeholder\n"), 0o600))

	p, err := Start("http://egress/llm/gabc/", key, "", false, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(p.Close)
	req, err := http.NewRequest(http.MethodPost, p.URL()+"/v1/messages", strings.NewReader("{}"))
	require.NoError(t, err)
	req.Header.Set("X-Api-Key", "what the harness sent")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	assert.Equal(t, "listened", string(body))
	require.NotNil(t, got, "the request went through the environment's proxy")
	assert.Equal(t, "http://egress/llm/gabc/v1/messages", got.RequestURI)
	assert.Equal(t, "Bearer garam-secret-placeholder", got.Header.Get("Authorization"))
	assert.Empty(t, got.Header.Get("X-Api-Key"))
}

func TestEgressEnv_PassesOnTheProxyAndTheTrustedRoots(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:3128")
	t.Setenv("ALL_PROXY", "http://user:secret@127.0.0.1:3128")
	t.Setenv("SSL_CERT_FILE", "/run/garam-sandbox/ca-bundle.pem")
	t.Setenv("NODE_EXTRA_CA_CERTS", "/run/garam-sandbox/ca-bundle.pem")

	env := EgressEnv()

	assert.Contains(t, env, "HTTPS_PROXY=http://127.0.0.1:3128")
	assert.Contains(t, env, "SSL_CERT_FILE=/run/garam-sandbox/ca-bundle.pem")
	assert.Contains(t, env, "NODE_EXTRA_CA_CERTS=/run/garam-sandbox/ca-bundle.pem")
	for _, entry := range env {
		assert.NotContains(t, entry, "secret", "a proxy address with a password is not passed on")
	}
}

func TestEgressEnv_PassesOnTheRunsOwnWordWhereItsProxyAsksForOne(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://garam:word@127.0.0.1:40000")
	t.Setenv("GARAM_BOT_PROXY_ASKS", "1")

	env := EgressEnv()

	assert.Contains(t, env, "HTTPS_PROXY=http://garam:word@127.0.0.1:40000")
}

func TestProxy_AnswersOnlyARequestThatBeginsWithItsWord(t *testing.T) {
	var reached []string
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		reached = append(reached, r.RequestURI)
	}))
	t.Cleanup(upstream.Close)
	token := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(token, []byte("garam-secret-token"), 0o600))
	p, err := Start(upstream.URL+"/base", token, "", false, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(p.Close)
	other, err := Start(upstream.URL, token, "", false, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(other.Close)
	post := func(to string) int {
		resp, err := http.Post(to, "application/json", http.NoBody)
		require.NoError(t, err)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	address := "http://" + p.listener.Addr().String()

	for name, to := range map[string]string{
		"no word":              address + "/v1/messages",
		"the root":             address + "/",
		"another proxy's word": address + "/" + other.word + "/v1/messages",
		"the word and more":    address + "/" + p.word + "x/v1/messages",
	} {
		assert.Equal(t, http.StatusForbidden, post(to), name)
	}
	assert.Empty(t, reached, "nothing was forwarded")

	assert.Equal(t, http.StatusOK, post(p.URL()+"/v1/a%2Fb"), "control: its own URL")
	assert.Equal(t, []string{"/base/v1/a%2Fb"}, reached, "the word is not sent on")
}
