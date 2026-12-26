package egress_test

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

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
	dir := gatewayDir(t)
	sluiceIn(t, dir)
	return dir
}

// sluiceIn is sluice in dir, and answers what ends it.
func sluiceIn(t *testing.T, dir string) (end func()) {
	t.Helper()
	out, err := exec.Command("go", "tool", "-n", "sluice").Output()
	require.NoError(t, err)
	ctx, stop := context.WithCancel(context.Background())
	done, err := egress.NewProcess(strings.TrimSpace(string(out)), dir, dir, slog.New(slog.DiscardHandler)).Run(ctx)
	if err != nil {
		stop()
	}
	require.NoError(t, err)
	end = func() { stop(); <-done }
	t.Cleanup(end)
	return end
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

// What an errand uses is counted against its bot's limits: the gateway
// counts by the socket a request comes to.
func TestSluice_CountsAnErrandsRequestsAgainstItsBotsLimit(t *testing.T) {
	dir := sluice(t)
	key := modelKey("ann", secret.Limits{RequestsPerMinute: 2})
	others := modelKey("bob", secret.Limits{RequestsPerMinute: 2})
	set := func() {
		left, err := egress.New(dir).Set(t.Context(), []secret.Copy{key, others},
			map[string][]string{"ann": {"errand-1", "errand-2"}, "bob": {"errand-3"}})
		require.NoError(t, err)
		require.Empty(t, left)
	}
	as := func(bot string) int {
		status, _ := ask(t, dir, bot, key.Binding.Gateway, key.Binding.Placeholder)
		return status
	}
	// The gateway's minute is the clock's, and the requests are to be in
	// one.
	if left := time.Until(time.Now().Truncate(time.Minute).Add(time.Minute)); left < 5*time.Second {
		time.Sleep(left)
	}
	set()

	require.Equal(t, http.StatusBadGateway, as("ann"))
	require.Equal(t, http.StatusBadGateway, as("errand-1"))
	set()

	for _, bot := range []string{"errand-1", "errand-2", "ann"} {
		assert.Equal(t, http.StatusTooManyRequests, as(bot), bot)
	}
	assert.Equal(t, http.StatusNotFound, as("errand-3"), "the errand of another bot has nothing of this one's")
	status, _ := ask(t, dir, "errand-3", others.Binding.Gateway, others.Binding.Placeholder)
	assert.Equal(t, http.StatusBadGateway, status)
}

func TestSluice_GivesAnErrandItsBotsModelKeyAndNothingElse(t *testing.T) {
	dir := sluice(t)
	key, same, other := modelKey("ann", secret.Limits{}), httpSecret("same", "ann", modelSite), httpSecret("other", "ann", "other.invalid")
	g := egress.New(dir)
	require.NoError(t, g.SetApps(t.Context(), []egress.App{{Bot: "ann", Registration: "R", Organization: "acme", Connection: "mail",
		Hosts: []string{"mail.invalid"}}}))
	left, err := g.Set(t.Context(), []secret.Copy{key, same, other}, map[string][]string{"ann": {"errand-1"}})
	require.NoError(t, err)
	require.Empty(t, left)

	mail := egress.AppSecretName("acme", "mail")
	for name, standIn := range map[string]string{same.Binding.Gateway: same.Binding.Placeholder, other.Binding.Gateway: other.Binding.Placeholder,
		mail: egress.AppStandIn("mail")} {
		status, _ := ask(t, dir, "errand-1", name, standIn)
		assert.Equal(t, http.StatusNotFound, status, "%s is no model key", name)
		status, _ = ask(t, dir, "errand-1", key.Binding.Gateway, standIn)
		assert.Equal(t, http.StatusUnauthorized, status, "the stand-in of %s", name)
	}
	for _, site := range []string{"other.invalid", "mail.invalid", modelSite} {
		conn, err := net.Dial("unix", egresssocket.LLM(dir, "errand-1"))
		require.NoError(t, err)
		_, err = io.WriteString(conn, "CONNECT "+site+":443 HTTP/1.1\r\nHost: "+site+":443\r\n\r\n")
		require.NoError(t, err)
		answer, err := http.ReadResponse(bufio.NewReader(conn), nil)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, answer.StatusCode, "a way to %s by the model's socket", site)
		require.NoError(t, conn.Close())
	}
	_, err = os.Lstat(egresssocket.Proxy(dir, "errand-1"))
	require.ErrorIs(t, err, os.ErrNotExist, "it has no socket that puts a secret in on the way of a site")
	status, said := ask(t, dir, "errand-1", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusBadGateway, status, said)
}

// A gateway that starts again makes its sockets anew, and an errand
// reaches its bot's by then or none.
func TestSluice_AnErrandFollowsItsBotsSocket(t *testing.T) {
	dir := gatewayDir(t)
	key := modelKey("ann", secret.Limits{})
	reach := func(bot string) error {
		conn, err := net.Dial("unix", egresssocket.LLM(dir, bot))
		if err == nil {
			err = conn.Close()
		}
		return err
	}
	for range 2 {
		stop := sluiceIn(t, dir)
		for range 2 {
			left, err := egress.New(dir).Set(t.Context(), []secret.Copy{key, modelKey("bob", secret.Limits{})}, map[string][]string{"ann": {"errand-1"}})
			require.NoError(t, err)
			require.Empty(t, left)
			status, _ := ask(t, dir, "errand-1", key.Binding.Gateway, key.Binding.Placeholder)
			assert.Equal(t, http.StatusBadGateway, status)
			// The bot's key is taken back and given again.
			left, err = egress.New(dir).Set(t.Context(), []secret.Copy{modelKey("bob", secret.Limits{})}, map[string][]string{"ann": {"errand-1"}})
			require.NoError(t, err)
			require.Empty(t, left)
			require.Error(t, reach("errand-1"))
			require.NoError(t, reach("bob"))
		}
		stop()
		require.Error(t, reach("errand-1"))
	}
}
