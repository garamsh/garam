package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// onCodex resolves every bot as one on codex.
type onCodex struct{ participant.Service }

func (onCodex) Resolve(_ context.Context, id string) (participant.Participant, error) {
	return participant.Participant{ID: id, Kind: participant.KindBot, Harness: "codex"}, nil
}

// oneKey is a model key of OpenAI's that every bot was given.
type oneKey struct {
	secret.Repository
	models []string
}

func (k oneKey) List(context.Context) ([]secret.Secret, error) {
	return []secret.Secret{{
		ID: "k", Kind: secret.KindModel, Provider: secret.ProviderOpenAI, AllowedModels: k.models,
	}}, nil
}

type grantedToMira struct{ permission.Service }

func (grantedToMira) Principals(context.Context, permission.Action, string) ([]string, error) {
	return []string{"mira"}, nil
}

// declare starts a daemon holding the Bot name on codex.
func declare(t *testing.T, name string, auth declared.AgentAuth) {
	t.Helper()
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}})
	server := &http.Server{Handler: daemon.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	spec := `"harness":"codex"`
	if auth != "" {
		spec += `,"auth":"` + string(auth) + `"`
	}
	require.NoError(t, daemon.AddFile([]byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"`+name+`","namespace":"default"},`+
		`"spec":{"persona":{"role":"Writer"},"agent":{`+spec+`}}}`)))
}

// A request waits for a key only where its bot can come to run on it.
func TestRequestOwners_AKeyThatCannotRunTheBotIsNotOneToWaitFor(t *testing.T) {
	for name, c := range map[string]struct {
		models []string
		auth   declared.AgentAuth
		want   bool
	}{
		"a key with a model":      {models: []string{"gpt-6"}, want: true},
		"a key that allows none":  {},
		"declared a subscription": {models: []string{"gpt-6"}, auth: declared.AuthSubscription},
	} {
		t.Run(name, func(t *testing.T) {
			declare(t, "mira", c.auth)
			owners := requestOwners{engines: engines{
				Client: place.New(nil), participants: onCodex{}, keys: oneKey{models: c.models}, grants: grantedToMira{},
			}}

			got, err := owners.GivenKey(t.Context(), "mira")

			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}
