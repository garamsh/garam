package account_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// An organization's keys are the model routes its clusters reported, read
// by name with their state, and never a value (ADR-0341).
func TestOrgKeys_ReadsEachModelRouteByNameWithItsState(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "GET /v1/orgs/acme/model-routes" {
			return false
		}
		return answer(w, 200, map[string]any{"routes": []any{
			map[string]any{"name": "claude", "instanceGrn": "grn:acme/iam/instance/1", "instanceName": "seoul-1",
				"hosts": []any{"api.anthropic.com"}, "provider": "anthropic", "allowedModels": []any{"claude-sonnet-5-5"},
				"ready": map[string]any{"status": "True", "reason": "Accepted"}},
			map[string]any{"name": "gpt", "instanceGrn": "grn:acme/iam/instance/1", "instanceName": "seoul-1",
				"hosts": []any{"api.openai.com"}, "provider": "openai", "allowedModels": []any{"gpt-5"},
				"ready": map[string]any{"status": "False", "reason": "KeyMissing", "message": "no Secret openai-key"}},
		}})
	}
	c, _ := signedIn(t, f)

	keys, err := c.OrgKeys(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, []account.OrgKey{
		{Name: "claude", Provider: "anthropic", Cluster: "seoul-1", AllowedModels: []string{"claude-sonnet-5-5"},
			Ready: "True", Reason: "Accepted"},
		{Name: "gpt", Provider: "openai", Cluster: "seoul-1", AllowedModels: []string{"gpt-5"},
			Ready: "False", Reason: "KeyMissing", Message: "no Secret openai-key"},
	}, keys)
}

func TestOrgKeys_AnswersARefusal(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		return path == "/v1/orgs/acme/model-routes" && answer(w, 503, map[string]any{"error": "down"})
	}
	c, _ := signedIn(t, f)
	_, err := c.OrgKeys(t.Context(), "acme")
	require.Error(t, err)
}
