package daemon

import (
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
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

// Ending a Bot's ways leaves those of another Bot of the same host, though they are named alike (WAY-2).
func TestAccessServer_EndsTheWaysOfTheCallersBotAlone(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, hubBot)
	_, _, err := svc.PutObject(v1alpha1.KindBot, "bob", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"bob"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]`+hubBot+`}}`), Precondition{})
	require.NoError(t, err)
	bob, ok, err := svc.AccessBot("bob")
	require.NoError(t, err)
	require.True(t, ok)
	place.uids = map[string]string{"ada": place.uid, "bob": bob.UID}
	key := newKey(t)
	// open acquires bot's workspace and opens a way of it, and answers whether its token is taken at the
	// socket of that workspace.
	open := func(bot string) func() int {
		_, err := svc.PutToolList(bot, "hub", v1alpha1.ToolList{Tools: []v1alpha1.Tool{{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}}})
		require.NoError(t, err)
		before, err := provider.List(t.Context())
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, sendFor(t, s, place, key, bot, http.MethodPut, access.WorkspacesPath+"main").Code)
		made, err := provider.List(t.Context())
		require.NoError(t, err)
		require.Len(t, made, len(before)+1)
		var socket string
		for _, ws := range made {
			if !slices.ContainsFunc(before, func(b workspace.Workspace) bool { return b.Name == ws.Name }) {
				socket = filepath.Join(ws.Spec.SocketDirs[0].Host, "hub")
			}
		}
		response := sendFor(t, s, place, key, bot, http.MethodPut, access.WorkspacesPath+"main"+access.WaysSuffix+"/run")
		require.Equal(t, http.StatusOK, response.Code)
		var tokens access.SessionTokens
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &tokens))
		return func() int {
			status, _ := rpc(t, socket, tokens.Tools["hub"].Token, "tools/list", map[string]any{})
			return status
		}
	}
	ada, other := open("ada"), open("bob")
	require.Equal(t, http.StatusOK, ada(), "control: an open way's token is taken")
	require.Equal(t, http.StatusOK, other(), "control: the other Bot's too")

	response := sendFor(t, s, place, key, "ada", http.MethodDelete, access.WorkspacesPath+"main"+access.WaysSuffix)
	require.Equal(t, http.StatusNoContent, response.Code)

	assert.Equal(t, http.StatusUnauthorized, ada())
	assert.Equal(t, http.StatusOK, other())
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

// The run an opening names is the way's: asking for it as another's is refused, and so is a name that
// is no run's.
func TestAccessServer_TiesAWayToTheRunItsOpeningNames(t *testing.T) {
	s, place, _, _ := socketAccess(t, v1alpha1.PlacePC, hubBot)
	key := newKey(t)
	acquired(t, s, place, key)
	open := func(way, body string) *httptest.ResponseRecorder {
		return sendFor(t, s, place, key, "ada", http.MethodPut, access.WorkspacesPath+"main"+access.WaysSuffix+way, body)
	}

	require.Equal(t, http.StatusOK, open("/one", `{"run":"first"}`).Code)
	assert.Equal(t, http.StatusOK, open("/one", `{"run":"first"}`).Code, "control: the same run keeps its way")
	for name, body := range map[string]string{"another run's": `{"run":"second"}`, "none's": ""} {
		refused := open("/one", body)
		assert.Equal(t, http.StatusBadRequest, refused.Code, name)
		assert.Contains(t, refused.Body.String(), access.CodeInvalid, name)
	}
	for name, body := range map[string]string{"no run's name": `{"run":"not a run"}`, "another member": `{"ran":"first"}`} {
		assert.Equal(t, http.StatusBadRequest, open("/two", body).Code, name)
	}
	assert.Equal(t, http.StatusOK, open("/two", `{}`).Code, "control: an opening may name no run")
}
