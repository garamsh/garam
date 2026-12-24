package egress_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// sluice starts the gateway of the release the app ships in a folder of
// its own.
func sluice(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "tool", "-n", "sluice").Output()
	require.NoError(t, err)
	dir := gatewayDir(t)
	ctx, stop := context.WithCancel(context.Background())
	done, err := egress.NewProcess(strings.TrimSpace(string(out)), dir, slog.New(slog.DiscardHandler)).Run(ctx)
	if err != nil {
		stop()
	}
	require.NoError(t, err)
	t.Cleanup(func() { stop(); <-done })
	return dir
}

// by is a client of the gateway's at socket, whatever host is asked for.
func by(socket string) *http.Client {
	return &http.Client{Transport: &http.Transport{DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		}}}
}

// ask asks the model API of the gateway's secret named name at bot's LLM
// socket, and answers the status and what the gateway said.
func ask(t *testing.T, dir, bot, name, placeholder string) (int, string) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, egresssocket.LLMURL(name)+"v1/messages", strings.NewReader(`{"model":"m"}`))
	require.NoError(t, err)
	r.Header.Set("X-Api-Key", placeholder)
	a, err := by(egresssocket.LLM(dir, bot)).Do(r)
	require.NoError(t, err)
	defer func() { _ = a.Body.Close() }()
	said, err := io.ReadAll(a.Body)
	require.NoError(t, err)
	return a.StatusCode, string(said)
}

// modelSite is a site no name server resolves, so that a request the
// gateway carries ends there.
const modelSite = "model.invalid"

func modelKey(bot string, limits secret.Limits) secret.Copy {
	return secret.Copy{Bot: bot, Value: "made-up", LLM: &secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"m"}, Limits: limits},
		Binding: secret.Binding{Secret: "claude", Gateway: secret.GatewayName("claude", bot), Model: secret.ProviderAnthropic,
			Placeholder: secret.StandIn("claude", bot), Sites: []string{modelSite}}}
}

func httpSecret(id, bot string, sites ...string) secret.Copy {
	return secret.Copy{Bot: bot, Value: "other", Binding: secret.Binding{Secret: id, Gateway: secret.GatewayName(id, bot),
		Placeholder: secret.StandIn(id, bot), Sites: sites}}
}

// The gateway carries a model key's request only to a host its workspace
// has, which the key's own is wherever no other secret is for it.
func TestSluice_CarriesAModelKeysRequestForABotWithNoOtherSecret(t *testing.T) {
	dir := sluice(t)
	key := modelKey("ann", secret.Limits{})
	setAll(t, egress.New(dir), []secret.Copy{key})

	status, said := ask(t, dir, "ann", key.Binding.Gateway, key.Binding.Placeholder)

	assert.Equal(t, http.StatusBadGateway, status, said)
	assert.Contains(t, said, "did not resolve", "it went on to the model API")
}

func TestSluice_TakesNoOtherSecretOfTheBotAtTheModelsListener(t *testing.T) {
	dir := sluice(t)
	key, same, other := modelKey("ann", secret.Limits{}), httpSecret("same", "ann", modelSite), httpSecret("other", "ann", "other.invalid")
	setAll(t, egress.New(dir), []secret.Copy{key, same, other})

	for _, s := range []secret.Copy{same, other} {
		status, _ := ask(t, dir, "ann", s.Binding.Gateway, s.Binding.Placeholder)
		assert.Equal(t, http.StatusNotFound, status, "a secret that is no model key")
		status, _ = ask(t, dir, "ann", key.Binding.Gateway, s.Binding.Placeholder)
		assert.Equal(t, http.StatusUnauthorized, status, "the stand-in of another secret")
	}
	status, said := ask(t, dir, "ann", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusBadGateway, status, said)
}
