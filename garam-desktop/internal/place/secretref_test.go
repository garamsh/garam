package place_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// requireReferencesAlone fails unless every secret bot declares is a
// reference of SEC-1, and every tool's secretRef is one of them.
func requireReferencesAlone(t *testing.T, bot v1alpha1.Bot) {
	t.Helper()
	for _, ref := range bot.Spec.Permissions.Secrets {
		_, _, err := declared.ParseSecretKeyRef(string(ref))
		require.NoError(t, err, "SEC-1: %q is a reference", ref)
	}
	for _, tool := range bot.Spec.Permissions.Tools {
		if tool.SecretRef != "" {
			assert.Contains(t, bot.Spec.Permissions.Secrets, tool.SecretRef, "TOOL-1: %s's secretRef is listed", tool.Name)
		}
	}
}

// The declaration the desktop writes for a bot names a secret by
// reference alone (SEC-1 of bot/api/declaration/v1alpha1): a bot of
// its forms declares none, as its secrets reach it as stand-ins bound
// outside the declaration (ADR-0324), and a form's change keeps the
// references another writer declared as they are.
func TestDeclaration_NamesASecretByReferenceAlone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	made := rawBot(t, "mira")
	assert.Empty(t, made.Spec.Permissions.Secrets, "a bot of the forms declares no secret")
	for _, tool := range made.Spec.Permissions.Tools {
		assert.Empty(t, tool.SecretRef, tool.Name)
	}
	requireReferencesAlone(t, made)

	made.Spec.Permissions.Secrets = []declared.SecretKeyRef{"deploy-key/token"}
	made.Spec.Permissions.Tools = append(made.Spec.Permissions.Tools, declared.ToolPermission{
		Name: "deploys", Server: "https://deploy.example.com/mcp", SecretRef: "deploy-key/token",
	})
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	_, err = client.Replace(t.Context(), place.OfBot(made), described.Revision)
	require.NoError(t, err)
	require.NoError(t, client.UpdateBot(t.Context(), "mira", settings("Engineer")))

	changed := rawBot(t, "mira")
	assert.Equal(t, []declared.SecretKeyRef{"deploy-key/token"}, changed.Spec.Permissions.Secrets)
	requireReferencesAlone(t, changed)
}
