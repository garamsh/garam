package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// factsFromDaemon is the fake PC with a bot's facts read from a daemon,
// over its socket.
type factsFromDaemon struct {
	*switching
	client *place.Client
}

func (f factsFromDaemon) SwitchFacts(ctx context.Context, bot string) (place.SwitchFacts, error) {
	if bot != "ada" {
		return f.switching.SwitchFacts(ctx, bot)
	}
	return f.client.SwitchFacts(ctx, bot)
}

// answers serves one Bot's entry, which holds fields beside its object.
func answers(t *testing.T, fields string) *place.Client {
	t.Helper()
	dir, err := os.MkdirTemp("", "switch-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == v1alpha1.VersionsPath:
			_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.61.0"}]}`))
		case strings.HasSuffix(r.URL.Path, "/ada"):
			_, _ = w.Write([]byte(`{"identity":"id-ada","authKind":"apiKey",` + fields +
				`"object":{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},"spec":{"agent":{"harness":"claude-code"}}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return place.New(nil)
}

// The daemon says of every bot why a confined one would do no work, so
// its word on what may run without isolation is read alone.
func TestIsolationSwitch_ReadsWhatMayRunWithoutFromTheDaemonsAnswer(t *testing.T) {
	cases := map[string]struct {
		fields string
		want   SwitchOutcome
	}{
		"a bot on a team plan":           {`"confinedReason":"` + v1alpha1.ReasonPlanNotPersonal + `","unisolatable":true,`, SwitchReady},
		"a bot whose login is not known": {`"confinedReason":"` + v1alpha1.ReasonSignInNeeded + `","unisolatable":true,`, SwitchReady},
		"a confined bot":                 {`"confinedReason":"` + v1alpha1.ReasonPlanNotPersonal + `",`, SwitchNotAllowed},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			pc, service := aSwitch()
			service.place = factsFromDaemon{pc, answers(t, c.fields)}

			assert.Equal(t, c.want, service.Preview(t.Context(), "ada").Outcome)
		})
	}
}
