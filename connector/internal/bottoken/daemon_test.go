package bottoken_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	daemonreference "github.com/garamsh/garam-bot/api/daemon/v1alpha1/reference"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/bottoken"
	"github.com/garamsh/garam/connector/internal/bottoken/daemonapi"
)

// startDaemon serves interface 12's reference daemon on a socket.
func startDaemon(t *testing.T) (*daemonreference.Server, string) {
	t.Helper()
	// A socket's path is short, which t.TempDir's is not.
	dir, err := os.MkdirTemp("", "d")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	daemon := daemonreference.New(daemonreference.Options{
		Admitted: []int{os.Getuid()}})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() {
		served <- daemonreference.Serve(ctx, listener, daemon.Handler())
	}()
	t.Cleanup(func() { cancel(); <-served })
	return daemon, socket
}

func declare(t *testing.T, socket, name string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Bot",
		"metadata": map[string]any{"namespace": "default", "name": name,
			"labels": map[string]any{
				"bot.garam.sh/managed-by": "garam"}},
		"spec": map[string]any{
			"persona": map[string]any{"role": "dev"},
			"agent":   map[string]any{"harness": "claude-code"}}})
	require.NoError(t, err)
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context,
			_, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}}}
	request, err := http.NewRequest(http.MethodPut,
		"http://localhost/daemon/v1alpha1/objects/Bot/"+name,
		bytes.NewReader(body))
	require.NoError(t, err)
	response, err := client.Do(request)
	require.NoError(t, err)
	defer func() { assert.NoError(t, response.Body.Close()) }()
	require.Equal(t, http.StatusCreated, response.StatusCode)
}

func TestTheDaemonHoldsTheBinding(t *testing.T) {
	_, socket := startDaemon(t)
	daemon := daemonapi.New(socket)
	ctx := context.Background()
	want := bottoken.Binding{BotTokenURL: "https://127.0.0.1:8445",
		Trust: "pem"}

	require.NoError(t, bottoken.NewBinder(daemon, want).Ensure(ctx))
	require.NoError(t, bottoken.NewBinder(daemon, want).Ensure(ctx))
	got, ok, err := daemon.Binding(ctx, bottoken.BindingName)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, want, got)

	// A restarted server has another trust, which replaces the held.
	want.Trust = "another"
	require.NoError(t, bottoken.NewBinder(daemon, want).Ensure(ctx))
	got, _, err = daemon.Binding(ctx, bottoken.BindingName)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

// The daemon's own credential and objects are read as interface 12
// answers them.
func TestThePlaceIsReadFromTheDaemon(t *testing.T) {
	reference, socket := startDaemon(t)
	daemon := daemonapi.New(socket)
	ctx := context.Background()
	require.NoError(t, bottoken.NewBinder(daemon, bottoken.Binding{
		BotTokenURL: "https://127.0.0.1:8445", Trust: "pem"}).Ensure(ctx))
	declare(t, socket, "mira")
	credential, err := reference.Credential(bottoken.Audience, time.Hour)
	require.NoError(t, err)

	issuer, keys, err := daemon.Keys(ctx)
	require.NoError(t, err)
	token, err := jwt.ParseSigned(credential,
		[]jose.SignatureAlgorithm{jose.ES256})
	require.NoError(t, err)
	var claims jwt.Claims
	matched := keys.Key(token.Headers[0].KeyID)
	require.Len(t, matched, 1)
	require.NoError(t, token.Claims(matched[0].Key, &claims))
	assert.Equal(t, issuer, claims.Issuer)

	holder, ok, err := daemon.Holder(ctx, claims.Subject)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, bottoken.Holder{Namespace: "default"}, holder)
	_, ok, err = daemon.Holder(ctx, "another-instance")
	require.NoError(t, err)
	assert.False(t, ok)

	for name, want := range map[string]bool{
		"mira": true, "nobody": false} {
		runs, err := daemon.Runs(ctx, claims.Subject, "default", name)
		require.NoError(t, err)
		assert.Equal(t, want, runs, name)
	}
	runs, err := daemon.Runs(ctx, claims.Subject, "other", "mira")
	require.NoError(t, err)
	assert.False(t, runs)
}
