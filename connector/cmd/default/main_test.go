package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/connector/internal/defaultcluster/clustertest"
	"github.com/garamsh/garam/connector/internal/report"
)

const (
	operatorGRN = "grn:garam/iam/operator/default"
	instance    = "grn:acme/iam/instance/1"
)

// garam answers the routes the connector calls: the operator's token,
// the list and the registration token of #2712, and the
// cluster-connection routes of one instance.
type garam struct {
	t        *testing.T
	mu       sync.Mutex
	reported []report.Report
	bearers  []string
}

func (g *garam) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	switch {
	case r.URL.Path == "/oauth/token":
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Garam-Contract-Version", "machine-token.v2")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access:" + r.PostForm.Get("client_id"),
			"token_type":   "Bearer", "expires_in": 3600})
	case r.URL.Path == "/default-cluster/instances":
		if bearer != "access:"+operatorGRN {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"instances": []map[string]string{
			{"grn": instance, "orgGrn": "grn:acme"}}})
	case strings.HasSuffix(r.URL.EscapedPath(), "/registration-token"):
		assert.Equal(g.t, "/default-cluster/instances/"+url.PathEscape(instance)+
			"/registration-token", r.URL.EscapedPath())
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"registrationToken": "one-time", "expiresAt": time.Now().Add(time.Hour)})
	case strings.HasSuffix(r.URL.Path, "/registrations"):
		_ = json.NewEncoder(w).Encode(map[string]string{"cluster": instance,
			"clientId": instance, "tokenUrl": "https://" + r.Host + "/oauth/token"})
	case strings.HasSuffix(r.URL.Path, "/declarations"):
		g.bearers = append(g.bearers, bearer)
		_ = json.NewEncoder(w).Encode(map[string]any{"cursor": "c1", "changes": []map[string]any{{
			"op": "apply", "id": "bot-1", "generation": 2,
			"object": map[string]any{"apiVersion": "bot.garam.sh/v1alpha1",
				"kind": "Bot", "metadata": map[string]string{"name": "bot-1",
					"namespace": "org-acme"},
				"spec": map[string]any{"persona": map[string]string{"role": "r"},
					"agent": map[string]string{"harness": "claude-code"}}}}}})
	case strings.HasSuffix(r.URL.Path, "/reports"):
		var got report.Report
		if assert.NoError(g.t, json.NewDecoder(r.Body).Decode(&got)) {
			g.reported = append(g.reported, got)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestRun_RegistersTheInstanceAndAppliesItsDeclarationInItsOrganizationsNamespace(t *testing.T) {
	fake := &garam{t: t}
	server := httptest.NewTLSServer(fake)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o700))
	root := filepath.Join(dir, "root.pem")
	require.NoError(t, os.WriteFile(root, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600))
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	keyFile := filepath.Join(dir, "operator.pem")
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(
		&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600))
	state := filepath.Join(dir, "state")
	t.Setenv(connector.EnvServerURL, server.URL)
	t.Setenv(connector.EnvCAFile, root)
	t.Setenv(connector.EnvStateDir, state)
	t.Setenv(connector.EnvOperator, operatorGRN)
	t.Setenv(connector.EnvOperatorKeyFile, keyFile)
	limits := filepath.Join(dir, "limits.json")
	require.NoError(t, os.WriteFile(limits, []byte(`{"workspaceProvider": "mvmd",
		"defaultPlan": "free", "plans": {"free": {"concurrentBots": 1,
		"cpu": "1", "memory": "2Gi", "disk": "10Gi"}}}`), 0o600))
	t.Setenv(connector.EnvLimitsFile, limits)
	t.Setenv(connector.EnvManagerRelease, "garam-system/garam")
	kube := clustertest.New()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), kube)
	}()

	require.Eventually(t, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.reported) > 0
	}, 30*time.Second, 10*time.Millisecond, "the instance reports")
	cancel()

	require.NoError(t, <-done)
	fake.mu.Lock()
	defer fake.mu.Unlock()
	assert.Equal(t, "access:"+instance, fake.bearers[0],
		"the instance is read under its own identity")
	got := fake.reported[0]
	require.Len(t, got.Declarations, 1)
	assert.Equal(t, "bot-1", got.Declarations[0].ID)
	assert.Equal(t, "applied", got.Declarations[0].Outcome)
	assert.Equal(t, "apply", got.Connector.Mode)
	assert.Equal(t, []string{"org-acme"}, got.Connector.Namespaces)
	assert.Equal(t, 1, kube.Count("org-acme", "Bot"))
	assert.Equal(t, "garam-system/garam", kube.Claim("org-acme"), "the namespace is claimed for the manager's release")
	info, err := os.Stat(filepath.Join(state, "default-cluster.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}
