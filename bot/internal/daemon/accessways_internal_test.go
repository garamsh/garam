package daemon

import (
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// wayTokens calls ada's way call at suffix, proven by key.
func wayTokens(t *testing.T, s *accessServer, place *onePlace, key *ecdsa.PrivateKey, method, suffix string) (int, access.SessionTokens) {
	t.Helper()
	response := send(t, s, place, key, method, access.WorkspacesPath+"main"+access.WaysSuffix+suffix)
	var tokens access.SessionTokens
	if response.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &tokens))
	}
	return response.Code, tokens
}

// A run's way answers a token of each tool marked way, which its socket takes until the way ends and
// never after, though none has expired; another way of the Bot stands (interface 7's WAY-1, WAY-2).
func TestAccessServer_TakesAWaysTokenUntilTheWayEnds(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, hubBot)
	_, err := svc.PutToolList("ada", "hub", v1alpha1.ToolList{Tools: []v1alpha1.Tool{{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}}})
	require.NoError(t, err)
	key := newKey(t)
	acquired(t, s, place, key)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	socket := filepath.Join(made[0].Spec.SocketDirs[0].Host, "hub")
	taken := func(token string) int {
		status, _ := rpc(t, socket, token, "tools/list", map[string]any{})
		return status
	}
	open := func(way string) string {
		status, tokens := wayTokens(t, s, place, key, http.MethodPut, "/"+way)
		require.Equal(t, http.StatusOK, status)
		require.Contains(t, tokens.Tools, "hub")
		return tokens.Tools["hub"].Token
	}

	first, second := open("first"), open("second")
	require.Equal(t, http.StatusOK, taken(first), "control: an open way's token is taken")

	status, _ := wayTokens(t, s, place, key, http.MethodDelete, "/first")
	require.Equal(t, http.StatusNoContent, status)
	assert.Equal(t, http.StatusUnauthorized, taken(first), "the ended way's token")
	assert.Equal(t, http.StatusOK, taken(second), "another way's token")

	reopened := open("first")
	assert.Equal(t, http.StatusOK, taken(reopened))
	assert.Equal(t, http.StatusUnauthorized, taken(first), "a name opened again takes nothing of before")

	status, _ = wayTokens(t, s, place, key, http.MethodDelete, "")
	require.Equal(t, http.StatusNoContent, status)
	assert.Equal(t, http.StatusUnauthorized, taken(second))
	assert.Equal(t, http.StatusUnauthorized, taken(reopened))
}

// A name that is no way's is refused, and a Bot holds no more than its ways allow.
func TestAccessServer_RefusesAWayItCannotHold(t *testing.T) {
	s, place, _, _ := socketAccess(t, v1alpha1.PlacePC, hubBot)
	key := newKey(t)
	acquired(t, s, place, key)

	status, _ := wayTokens(t, s, place, key, http.MethodPut, "/not_a_way")
	assert.Equal(t, http.StatusBadRequest, status)
	for i := range 16 {
		status, _ = wayTokens(t, s, place, key, http.MethodPut, fmt.Sprintf("/way-%d", i))
		require.Equal(t, http.StatusOK, status, "way %d", i)
	}
	status, _ = wayTokens(t, s, place, key, http.MethodPut, "/one-more")
	assert.Equal(t, http.StatusServiceUnavailable, status)
}
