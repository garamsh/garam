package harnessproxy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// environmentsProxy is the proxy the environment of this package's
// tests names, which is read once a process. A test says what it
// serves.
var environmentsProxy struct {
	serve http.HandlerFunc
}

func TestMain(m *testing.M) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { environmentsProxy.serve(w, r) }))
	for name, value := range map[string]string{
		"HTTP_PROXY": proxy.URL, "http_proxy": proxy.URL, "HTTPS_PROXY": proxy.URL, "https_proxy": proxy.URL, "NO_PROXY": "", "no_proxy": "",
	} {
		_ = os.Setenv(name, value)
	}
	code := m.Run()
	proxy.Close()
	os.Exit(code)
}

func TestStart_ReachesTheEgressGatewaysLLMListenerThroughTheEnvironmentsProxy(t *testing.T) {
	var got *http.Request
	environmentsProxy.serve = func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		_, _ = io.WriteString(w, "listened")
	}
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

// The gateway opens the connection to put the key in, with a
// certificate of the CA it made for the Bot, which may be written after
// the workspace started.
func TestStartCloud_GoesThroughTheEnvironmentsProxyAndTrustsItsRoots(t *testing.T) {
	var got *http.Request
	gateway := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		_, _ = io.WriteString(w, "answered")
	}))
	t.Cleanup(gateway.Close)
	asked := ""
	environmentsProxy.serve = func(w http.ResponseWriter, r *http.Request) {
		asked = r.Method + " " + r.Host
		up, err := net.Dial("tcp", gateway.Listener.Addr().String())
		if !assert.NoError(t, err) {
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if !assert.NoError(t, err) {
			return
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
		go func() { _, _ = io.Copy(up, conn); _ = up.Close() }()
		go func() { _, _ = io.Copy(conn, up); _ = conn.Close() }()
	}
	dir := t.TempDir()
	key, roots := filepath.Join(dir, "key"), filepath.Join(dir, "roots")
	require.NoError(t, os.WriteFile(key, []byte("garam-secret-placeholder\n"), 0o600))
	other := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: unrelatedRoot(t)})
	require.NoError(t, os.WriteFile(roots, other, 0o600))
	t.Setenv("SSL_CERT_FILE", roots)

	// The certificate of httptest's server names example.com.
	p, err := StartCloud("https://example.com/v1", key, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(p.Close)
	ask := func() (int, string) {
		req, err := http.NewRequest(http.MethodPost, p.URL()+"/projects/p/models/m@1:streamRawPredict", strings.NewReader("{}"))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer what the harness sent")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)

		return resp.StatusCode, string(body)
	}

	code, _ := ask()
	assert.Equal(t, http.StatusBadGateway, code, "the workspace does not trust the gateway's CA yet")
	require.Nil(t, got)

	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: gateway.Certificate().Raw})
	require.NoError(t, os.WriteFile(roots, append(other, ca...), 0o600))
	code, body := ask()

	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "answered", body)
	assert.Equal(t, "CONNECT example.com:443", asked)
	require.NotNil(t, got)
	assert.Equal(t, "/v1/projects/p/models/m@1:streamRawPredict", got.RequestURI)
	assert.Equal(t, "Bearer garam-secret-placeholder", got.Header.Get("Authorization"))

	// A workspace that names no roots of its own goes the same way.
	t.Setenv("SSL_CERT_FILE", "")
	asked = ""
	p, err = StartCloud("https://example.com/v1", key, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(p.Close)
	code, _ = ask()
	assert.Equal(t, http.StatusBadGateway, code, "the system's roots do not vouch for it")
	assert.Equal(t, "CONNECT example.com:443", asked)
}

// unrelatedRoot is the certificate of a CA of no server here.
func unrelatedRoot(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	of := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, of, of, &key.PublicKey, key)
	require.NoError(t, err)

	return der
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
