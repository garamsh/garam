package llmfake_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1/llmfake"
)

func post(t *testing.T, url, path string, header http.Header) int {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url+path, strings.NewReader(`{"model":"m"}`))
	require.NoError(t, err)
	request.Header = header
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	_ = response.Body.Close()
	return response.StatusCode
}

func TestListener_TakesABoundPlaceholderAndRecordsItsWorkspace(t *testing.T) {
	listener := &llmfake.Listener{}
	server := httptest.NewServer(listener)
	t.Cleanup(server.Close)
	first, second := listener.Bind("first"), listener.Bind("second")
	require.NotEqual(t, first, second, "each binding draws its own placeholder")

	assert.Equal(t, http.StatusOK, post(t, server.URL, "/v1/messages", http.Header{"Authorization": {"Bearer " + first}}))
	assert.Equal(t, http.StatusOK, post(t, server.URL, "/llm/v1/messages", http.Header{"X-Api-Key": {second}}))
	assert.Equal(t, []llmfake.Request{
		{Workspace: "first", Path: "/v1/messages"}, {Workspace: "second", Path: "/llm/v1/messages"},
	}, listener.Requests())
	assert.Zero(t, listener.Refused())
}

func TestListener_RefusesAKeyItDidNotBind(t *testing.T) {
	listener := &llmfake.Listener{}
	server := httptest.NewServer(listener)
	t.Cleanup(server.Close)
	listener.Bind("bound")

	assert.Equal(t, http.StatusUnauthorized, post(t, server.URL, "/v1/messages", http.Header{"Authorization": {"Bearer sk-real-key"}}))
	assert.Equal(t, http.StatusUnauthorized, post(t, server.URL, "/v1/messages", nil))
	assert.Empty(t, listener.Requests())
	assert.Equal(t, 2, listener.Refused())
}

func TestListener_AnswersAMessagesRequestAlone(t *testing.T) {
	listener := &llmfake.Listener{}
	server := httptest.NewServer(listener)
	t.Cleanup(server.Close)
	key := listener.Bind("w")

	assert.Equal(t, http.StatusNotFound, post(t, server.URL, "/v1/complete", http.Header{"Authorization": {"Bearer " + key}}))
	assert.Empty(t, listener.Requests())
	assert.Zero(t, listener.Refused(), "a bound key is no refusal, whatever the path")
}
