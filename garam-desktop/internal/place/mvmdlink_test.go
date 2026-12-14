package place_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// A link with a model key's binding is handed only to a daemon of
// release 0.20.0 or later, as an earlier one refuses a binding with no
// placeholder (LINK-6); a link of HTTP secrets alone still goes to one
// of 0.18.0.
func TestLinkMvmd_HandsAModelKeysBindingToADaemonOfItsReleaseAlone(t *testing.T) {
	linked := 0
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			linked++
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.19.0"}]}`))
	}))
	site := v1alpha1.SecretBinding{Placeholder: "garam-stand-in", Secret: "github-ann", Hosts: []string{"api.github.com:443"}}
	model := v1alpha1.SecretBinding{Secret: "claude-ann", Hosts: []string{"api.anthropic.com:443"}, Model: v1alpha1.ModelAnthropic}

	err := place.New(nil).LinkMvmd(t.Context(), v1alpha1.MvmdLink{Bindings: map[string][]v1alpha1.SecretBinding{"ann": {site, model}}})
	require.ErrorIs(t, err, place.ErrUnsupported)
	assert.Zero(t, linked, "nothing is handed to a daemon that would refuse it")

	require.NoError(t, place.New(nil).LinkMvmd(t.Context(), v1alpha1.MvmdLink{Bindings: map[string][]v1alpha1.SecretBinding{"ann": {site}}}))
	assert.Equal(t, 1, linked, "control: HTTP secrets' bindings alone go to a daemon of 0.19.0")
}
