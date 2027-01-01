package claudeadapter_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
)

// TestEngine_SaysWhatItsProviderRefusedItFor holds the Claude Code GARAM_BOT_CLAUDE names to the kinds
// the adapter reads the cause of a failed task off, against a stand-in of its provider.
func TestEngine_SaysWhatItsProviderRefusedItFor(t *testing.T) {
	command := os.Getenv("GARAM_BOT_CLAUDE")
	if command == "" {
		t.Skip("GARAM_BOT_CLAUDE names the Claude Code to run; `make test-login-engine` installs it")
	}
	for name, c := range map[string]struct {
		status int
		body   string
		cause  v1alpha1.Cause
	}{
		"a spent credit": {
			http.StatusBadRequest,
			`{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the Anthropic API. Please go to Plans & Billing to upgrade or purchase credits."}}`,
			v1alpha1.CauseBalanceEmpty,
		},
		"a refused key": {
			http.StatusUnauthorized,
			`{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`,
			v1alpha1.CauseCredentialRefused,
		},
		"a limit": {
			http.StatusTooManyRequests,
			`{"type":"error","error":{"type":"rate_limit_error","message":"This request would exceed your account's rate limit."}}`,
			v1alpha1.CauseUsageLimit,
		},
		"a request it does not take": {
			http.StatusBadRequest,
			`{"type":"error","error":{"type":"invalid_request_error","message":"messages: at least one message is required"}}`,
			"",
		},
	} {
		t.Run(name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				// The provider says so of a request that is not to be sent again.
				w.Header().Set("x-should-retry", "false")
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			t.Cleanup(provider.Close)
			key := filepath.Join(t.TempDir(), "model")
			require.NoError(t, os.WriteFile(key, []byte("model-key"), 0o600))
			adapter := httptest.NewServer(claudeadapter.New(claudeadapter.Config{
				Command: command, DefaultDir: t.TempDir(), StateDir: t.TempDir(),
				Token: func() ([]byte, error) { return []byte("adapter-token"), nil },
			}))
			t.Cleanup(adapter.Close)
			r := &rig{t: t, url: adapter.URL, token: "adapter-token", spec: v1alpha1.SessionSpec{
				Bot:   v1alpha1.Bot{Name: "bot"},
				Home:  &v1alpha1.Home{Soul: "I am Mira."},
				Model: v1alpha1.Model{BaseURL: provider.URL, KeyFile: key, Name: "claude-haiku-4-5"},
			}}
			r.start("s")

			events := r.runWith("s", v1alpha1.TaskRequest{
				ID: "one", Conversation: "a-conversation-of-its-own", Input: []v1alpha1.Input{{Text: "hello"}},
			})

			assert.Equal(t, v1alpha1.OutcomeFailed, done(t, events).Outcome)
			assert.Equal(t, c.cause, done(t, events).Cause)
			for _, e := range events {
				if e.Type == v1alpha1.EventMessage {
					assert.True(t, e.Notice, "the engine's own words are not marked: %q", e.Text)
				}
			}
		})
	}
}
