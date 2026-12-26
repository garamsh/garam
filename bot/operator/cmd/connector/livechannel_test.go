package main

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/rest"
)

func TestLiveChannel_IsOffWithoutTheNodeAPIsFilesAndRefusesOneAlone(t *testing.T) {
	node := serve(t, tls.VersionTLS13, ok)
	garam, err := garamClient(rootOf(t, node))
	require.NoError(t, err)
	env := liveChannelEnv{rest: &rest.Config{Host: "https://127.0.0.1:6443"}, garam: garam, baseURL: node.URL}
	on := workspaceOptions{sandboxNamespace: "garam-sandboxes", sandboxRuntimeClass: testRuntimeClass,
		sandboxNodeCredentialFile: "/var/run/token",
		sandboxNodeCAFile:         rootOf(t, node),
		sandboxNodeAudience:       nodeAudience}

	channel, err := liveChannel(on, env)
	require.NoError(t, err)
	assert.NotNil(t, channel, "control: with both files, the audience and the place, the channel is on")

	off := on
	off.sandboxNodeCredentialFile, off.sandboxNodeCAFile, off.sandboxNodeAudience = "", "", ""
	channel, err = liveChannel(off, env)
	require.NoError(t, err)
	assert.Nil(t, channel, "with no node API files the channel is off")

	alone := on
	alone.sandboxNodeCAFile = ""
	_, err = liveChannel(alone, env)
	assert.Error(t, err, "one node API file without the other is refused")

	unnamed := on
	unnamed.sandboxNodeAudience = ""
	_, err = liveChannel(unnamed, env)
	assert.Error(t, err, "the files without the audience are refused, as a Bot's service could then name it")
}

func TestNodeTransport_VerifiesTheNodeAgainstItsRootsAndUsesNoProxy(t *testing.T) {
	node := serve(t, tls.VersionTLS13, ok)
	transport, err := nodeTransport(rootOf(t, node))
	require.NoError(t, err)
	// Go's environment proxy passes a loopback address by, so the test asks the transport itself: a
	// node's private address must never be sent to the proxy the connector reaches garam through.
	assert.Nil(t, transport.Proxy, "the node API is reached through no proxy")

	resp, err := (&http.Client{Transport: transport}).Get(node.URL)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)

	other := httptest.NewUnstartedServer(http.HandlerFunc(ok))
	other.TLS = &tls.Config{Certificates: []tls.Certificate{selfSigned(t)}}
	other.StartTLS()
	t.Cleanup(other.Close)
	_, err = (&http.Client{Transport: transport}).Get(other.URL)
	assert.Error(t, err, "a node whose certificate the roots do not hold is refused")
}

func TestReadCredential_RefusesAnEmptyFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(file, []byte("  token\n"), 0o600))
	token, err := readCredential(file)
	require.NoError(t, err)
	assert.Equal(t, "token", token)

	require.NoError(t, os.WriteFile(file, []byte("\n"), 0o600))
	_, err = readCredential(file)
	assert.Error(t, err)
}

func TestNodeAPIAnnounced_AnswersUnknownCallWhereTheClusterDoesNotAnnounceNodeAPI(t *testing.T) {
	passed := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { passed = true })
	for name, announced := range map[string]func(string) bool{
		"no reader":     nil,
		"announced":     func(c string) bool { return c == "node-api" },
		"other present": func(c string) bool { return c != "plugins" },
	} {
		passed = false
		w := httptest.NewRecorder()
		nodeAPIAnnounced(announced, next).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		assert.True(t, passed, name)
	}

	passed = false
	w := httptest.NewRecorder()
	nodeAPIAnnounced(func(string) bool { return false }, next).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.False(t, passed, "a call reached the node API of a cluster that does not announce it")
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "node-api/v1")
}

func TestAnnouncedCapabilities_ReadsNothingUntilTheClassWasRead(t *testing.T) {
	_, read := (&announcedCapabilities{}).read()
	assert.False(t, read)
}
