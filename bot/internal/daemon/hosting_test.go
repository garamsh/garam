package daemon_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// The conformance run reads the server through a fixture's own instances and key, so this is what
// proves the daemon's own: its listener, and the credential it signs for its host child.
func TestTheDaemonsHostChildReadsItsAssignment(t *testing.T) {
	f := newFixture(t)
	// The certificate and the credential are read against the real clock.
	f.opts.Now = time.Now
	f.opts.Kind = v1alpha1.PlacePC
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")

	listener, origin, trust, err := daemon.ListenHosting(time.Now())
	require.NoError(t, err)
	handler, err := daemon.NewHostingHandler(daemon.HostingOptions{
		Places: daemon.HostChild(svc), Origin: origin, Logger: f.opts.Logger,
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- daemon.Serve(ctx, listener, handler) }()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-served)
	})
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(trust))
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key},
		(&jose.SignerOptions{EmbedJWK: true}).WithType("dpop+jwt"))
	require.NoError(t, err)
	call := func(method, credential, path string, body io.Reader, out any) (int, http.Header) {
		digest := sha256.Sum256([]byte(credential))
		claims, err := json.Marshal(map[string]any{
			"htm": method, "htu": origin + path, "iat": time.Now().Unix(),
			"jti": rand.Text(), "ath": base64.RawURLEncoding.EncodeToString(digest[:]),
		})
		require.NoError(t, err)
		signed, err := signer.Sign(claims)
		require.NoError(t, err)
		proof, err := signed.CompactSerialize()
		require.NoError(t, err)
		request, err := http.NewRequestWithContext(ctx, method, origin+path, body)
		require.NoError(t, err)
		request.Header.Set("Authorization", "Bearer "+credential)
		request.Header.Set(hosting.HeaderProof, proof)
		response, err := client.Do(request)
		require.NoError(t, err)
		defer func() { assert.NoError(t, response.Body.Close()) }()
		if out != nil {
			require.NoError(t, json.NewDecoder(response.Body).Decode(out))
		}
		return response.StatusCode, response.Header
	}
	get := func(credential, path string, out any) (int, http.Header) {
		return call(http.MethodGet, credential, path, nil, out)
	}
	read := func(credential string) (int, hosting.Assignment) {
		var assignment hosting.Assignment
		status, _ := get(credential, hosting.AssignmentPath, &assignment)
		return status, assignment
	}
	credential := func(audience string) string {
		c, err := svc.Credential(audience, time.Minute)
		require.NoError(t, err)
		return c
	}
	// The server takes no credential issued before its start, and both are read in whole seconds.
	ours := credential(daemon.HostingAudience)

	status, assignment := read(ours)
	require.Equal(t, http.StatusOK, status)
	require.Len(t, assignment.Bots, 1)
	assert.True(t, assignment.PC)

	// The host child reads a message's environment for its task, and no other message's (interface 9's ENV-1).
	_, err = svc.GiveMessage("reviewer", "task-1", v1alpha1.NewMessage{Content: "hello", Environment: map[string]string{"API_KEY": "granted-value"}})
	require.NoError(t, err)
	environment := func(id string) (int, http.Header, map[string]string) {
		var answer hosting.MessageEnvironment
		status, header := get(ours, hosting.BotsPath+"reviewer"+hosting.MessagesSegment+id+hosting.EnvironmentSuffix, &answer)
		return status, header, answer.Environment
	}
	status, header, env := environment("task-1")
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, map[string]string{"API_KEY": "granted-value"}, env)
	assert.Equal(t, "no-store", header.Get("Cache-Control"))
	status, _, env = environment("task-2")
	require.Equal(t, http.StatusOK, status)
	assert.Empty(t, env, "a message given no variables")
	assert.NotContains(t, f.logs.String(), "granted-value", "the call's log holds no value")

	// The host child hands on the suggestion after a message (SUGGEST-1).
	_, err = svc.GiveMessage("reviewer", "task-3", v1alpha1.NewMessage{Content: "hello", Suggest: true})
	require.NoError(t, err)
	status, _ = call(http.MethodPut, ours, hosting.BotsPath+"reviewer"+hosting.MessagesSegment+"task-3"+hosting.SuggestionSuffix,
		strings.NewReader(`{"text":"suggested-words"}`), nil)
	assert.Equal(t, http.StatusNoContent, status)
	assert.NotContains(t, f.logs.String(), "suggested-words", "the call's log holds no text")
	_, err = svc.EndForgottenMessages("reviewer", []string{"task-1"})
	require.NoError(t, err)
	status, _, env = environment("task-1")
	assert.Equal(t, http.StatusConflict, status, "a forgotten message is given to no adapter (ENV-4)")
	assert.Empty(t, env)

	status, _ = read(credential("garam-workspace"))
	assert.Equal(t, http.StatusUnauthorized, status, "a credential for another interface")

	svc.SetHost(v1alpha1.HostStopped, "", "ended")
	status, _ = read(ours)
	assert.Equal(t, http.StatusUnauthorized, status, "the credential of an ended instance")
}
