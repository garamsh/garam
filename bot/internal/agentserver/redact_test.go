package agentserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agentserver"
)

// failing is a harness whose errors hold the word of the run's proxy, as what its program printed may.
type failing struct {
	stepped
	starts bool
}

func (h *failing) Start(v1alpha1.SessionSpec) (agentserver.Session, error) {
	if !h.starts {
		return nil, errors.New("it printed w0rd-of-the-run")
	}

	return h, nil
}

func (h *failing) Forget(context.Context, string) error {
	return errors.New("it printed w0rd-of-the-run")
}

func TestServer_StarsTheProxysWordOutOfAHarnesssErrors(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://garam:w0rd-of-the-run@127.0.0.1:40000")
	t.Setenv("GARAM_BOT_PROXY_ASKS", "1")
	for name, starts := range map[string]bool{"a session that cannot start": false, "a conversation not forgotten": true} {
		t.Run(name, func(t *testing.T) {
			var logged strings.Builder
			server := agentserver.New(&failing{starts: starts}, agentserver.Config{
				Token: func() ([]byte, error) { return []byte("token"), nil },
				Log:   slog.New(slog.NewTextHandler(&logged, nil)),
			})
			do := func(method, path string, body any) *httptest.ResponseRecorder {
				raw, err := json.Marshal(body)
				require.NoError(t, err)
				r := httptest.NewRequest(method, v1alpha1.PathPrefix+path, strings.NewReader(string(raw)))
				r.Header.Set("Authorization", "Bearer token")
				w := httptest.NewRecorder()
				server.ServeHTTP(w, r)

				return w
			}
			spec := v1alpha1.SessionSpec{Bot: v1alpha1.Bot{Name: "mira"}, Home: &v1alpha1.Home{}, Model: v1alpha1.Model{UserLogin: true}}

			answered := do(http.MethodPut, "sessions/s", spec)
			if starts {
				answered = do(http.MethodPost, "sessions/s/conversations/"+conversation+"/forget", nil)
			}

			require.Equal(t, http.StatusInternalServerError, answered.Code, answered.Body.String())
			for _, said := range []string{answered.Body.String(), logged.String()} {
				assert.Contains(t, said, "it printed ***", "control: the error is said")
				assert.NotContains(t, said, "w0rd-of-the-run")
			}
		})
	}
}
