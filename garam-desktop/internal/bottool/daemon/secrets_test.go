package daemon_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// value is the secret's value, which only its site may see.
const value = "sk-live-0123456789abcdef"

// values is the Secret Service as a map, for secrets.
type values struct {
	mu     sync.Mutex
	values map[string]string
}

func (v *values) Available(context.Context) error { return nil }

func (v *values) Get(_ context.Context, ref string) (secret.Value, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	got, ok := v.values[ref]
	if !ok {
		return "", secret.ErrValueGone
	}
	return secret.Value(got), nil
}

func (v *values) Set(_ context.Context, ref string, kept secret.Value) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.values[ref] = string(kept)
	return nil
}

func (v *values) Delete(_ context.Context, ref string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.values, ref)
	return nil
}

// RoundTrip sends a request with a secret over the transport the test
// points at its sites.
func (h *hub) RoundTrip(r *http.Request) (*http.Response, error) {
	return h.sites.RoundTrip(r)
}

// serveSite is an https site that answers with the Authorization
// header it was sent, and notes each one.
func serveSite(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var (
		mu   sync.Mutex
		seen []string
	)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = io.WriteString(w, "hello "+r.Header.Get("Authorization"))
	}))
	t.Cleanup(server.Close)
	return server, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

func TestServer_SendsWithAGivenSecretAndRefusesOneNotGiven(t *testing.T) {
	site, seen := serveSite(t)
	h := placeHub(t, "mira", "noor")
	h.sites = site.Client().Transport
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{
		Name: "API key", Value: value, Sites: []string{strings.TrimPrefix(site.URL, "https://")},
	})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), added.ID, "mira", ""))
	h.run(t, 0)
	h.ask(t, "mira", "call the API")
	h.ask(t, "noor", "call the API")
	request := map[string]any{
		"secret": added.ID, "url": site.URL + "/v1",
		"headers": map[string]string{"Authorization": "Bearer " + secret.Placeholder},
	}

	listed := h.call(t, "mira", bottool.ListSecrets, nil)
	sent := h.call(t, "mira", bottool.SendWithSecret, request)
	refused := h.call(t, "noor", bottool.SendWithSecret, request)

	require.False(t, listed.IsError, text(t, listed))
	assert.JSONEq(t, `{"secrets":[{"id":"api-key","name":"API key","sites":["`+
		strings.TrimPrefix(site.URL, "https://")+`"],"given":true}]}`, text(t, listed))
	require.False(t, sent.IsError, text(t, sent))
	var answer secret.Response
	require.NoError(t, json.Unmarshal([]byte(text(t, sent)), &answer))
	assert.Equal(t, http.StatusOK, answer.Status)
	assert.Equal(t, "hello Bearer [secret]", answer.Body)
	assert.True(t, refused.IsError)
	assert.Contains(t, text(t, refused), "needs-grant")
	assert.Equal(t, []string{"Bearer " + value}, seen(), "the site is sent the value once, for the bot given it")
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 1)
	assert.Equal(t, permission.ActionSecretUse, requests[0].Action)
	assert.Equal(t, "noor", requests[0].Principal)

	traffic := h.traffic.String()
	require.Contains(t, traffic, bottool.SendWithSecret, "the traffic is recorded")
	assert.NotContains(t, traffic, value, "no value passes to or from the daemon")
	for _, a := range []v1alpha1.ToolAnswer{listed, sent, refused} {
		data, err := json.Marshal(a)
		require.NoError(t, err)
		assert.NotContains(t, string(data), value, "no answer a bot reads holds the value")
	}
}
