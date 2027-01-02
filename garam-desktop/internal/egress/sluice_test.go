//go:build unix

// These tests run sluice, which is not built for Windows.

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
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// tomorrow is when a day ends whose tokens are used up.
var tomorrow = time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)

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
	return runIn(t, strings.TrimSpace(string(out)), dir)
}

// runIn is sluiceIn of the gateway's program at path.
func runIn(t *testing.T, path, dir string) (end func()) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	done, err := egress.NewProcess(path, dir, dir, slog.New(slog.DiscardHandler)).Run(ctx)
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

// The gateway carries a model key's request only to a host its workspace
// has, which the key's own is wherever no other secret is for it.
func TestSluice_CarriesAModelKeysRequestForABotWithNoOtherSecret(t *testing.T) {
	dir := sluice(t)
	key := modelKey("ann")
	setAll(t, egress.New(dir, confirmed), []secret.Copy{key})

	status, said := ask(t, dir, "ann", key.Binding.Gateway, key.Binding.Placeholder)

	assert.Equal(t, http.StatusBadGateway, status, said)
	assert.Contains(t, said, "did not resolve", "it went on to the model API")
}

// The key of a model API below a path is put in for that path alone, and
// for the models it is for.
func TestSluice_PutsInAKeyBelowItsBasePathAlone(t *testing.T) {
	dir := sluice(t)
	key := modelKey("ann")
	key.LLM.BasePath = "/anthropic"
	setAll(t, egress.New(dir, confirmed), []secret.Copy{key})

	for path, want := range map[string]int{"v1/messages": http.StatusBadGateway, "../openai/v1/messages": http.StatusForbidden} {
		for model, wanted := range map[string]int{"m": want, "other": http.StatusForbidden} {
			r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, egresssocket.LLMURL(key.Binding.Gateway),
				strings.NewReader(`{"model":"`+model+`"}`))
			require.NoError(t, err)
			r.URL.Path += path
			r.Header.Set("X-Api-Key", key.Binding.Placeholder)
			a, err := by(egresssocket.LLM(dir, "ann")).Do(r)
			require.NoError(t, err)
			said, err := io.ReadAll(a.Body)
			require.NoError(t, err)
			require.NoError(t, a.Body.Close())
			assert.Equal(t, wanted, a.StatusCode, "%s %s: %s", path, model, said)
		}
	}
}

func TestSluice_TakesNoOtherSecretOfTheBotAtTheModelsListener(t *testing.T) {
	dir := sluice(t)
	key, same, other := modelKey("ann"), httpSecret("same", "ann", modelSite), httpSecret("other", "ann", "other.invalid")
	setAll(t, egress.New(dir, confirmed), []secret.Copy{key, same, other})

	for _, s := range []secret.Copy{same, other} {
		status, _ := ask(t, dir, "ann", s.Binding.Gateway, s.Binding.Placeholder)
		assert.Equal(t, http.StatusNotFound, status, "a secret that is no model key")
		status, _ = ask(t, dir, "ann", key.Binding.Gateway, s.Binding.Placeholder)
		assert.Equal(t, http.StatusUnauthorized, status, "the stand-in of another secret")
	}
	status, said := ask(t, dir, "ann", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusBadGateway, status, said)
}

// A key that is spent for the day is put in for no request of the bot's
// nor of its errands', while the bot keeps the rest of what it has.
func TestSluice_PutsInNoModelKeyThatIsSpentForTheDay(t *testing.T) {
	dir := sluice(t)
	key, others, mail := modelKey("ann"), modelKey("bob"), httpSecret("mail", "ann", "mail.invalid")
	as := func(bot string, key secret.Copy) int {
		status, _ := ask(t, dir, bot, key.Binding.Gateway, key.Binding.Placeholder)
		return status
	}
	models := func() []egresssocket.Model {
		listed, err := egresssocket.ReadModels(dir, "ann")
		require.NoError(t, err)
		return listed
	}
	set := func() {
		left, err := egress.New(dir, confirmed).Set(t.Context(), []secret.Copy{key, others, mail}, map[string][]string{"ann": {"errand-1"}})
		require.NoError(t, err)
		require.Empty(t, left)
	}
	set()
	before := models()
	require.Len(t, before, 1)
	require.Equal(t, http.StatusBadGateway, as("ann", key), "control: the key is put in")
	require.Equal(t, http.StatusBadGateway, as("errand-1", key))

	key.SpentUntil = tomorrow
	set()

	assert.Equal(t, http.StatusTooManyRequests, as("ann", key))
	assert.Equal(t, http.StatusTooManyRequests, as("errand-1", key))
	_, said := ask(t, dir, "ann", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Contains(t, said, "used up the tokens a day")
	assert.Equal(t, http.StatusBadGateway, as("bob", others))
	assert.Equal(t, before, models(), "the daemon runs the bot as before")
	hosts, err := egresssocket.ReadHosts(dir, "ann")
	require.NoError(t, err)
	assert.Equal(t, []string{"mail.invalid"}, hosts)

	mail.Bot, mail.Binding = "bob", httpSecret("mail", "bob", "mail.invalid").Binding
	set()
	assert.Equal(t, http.StatusTooManyRequests, as("ann", key), "it is all the bot was given")

	key.SpentUntil = time.Time{}
	set()
	assert.Equal(t, http.StatusBadGateway, as("ann", key))
}

// Pause needs no value, so it holds with the keyring locked.
func TestSluice_PausesTheKeysThatSetGave(t *testing.T) {
	dir := sluice(t)
	g := egress.New(dir, confirmed)
	ann, bob := modelKey("ann"), modelKey("bob")
	require.NoError(t, g.Pause(t.Context(), map[string]time.Time{ann.Binding.Gateway: tomorrow}), "nothing was given yet")
	setAll(t, g, []secret.Copy{ann, bob})
	as := func(key secret.Copy) int {
		status, _ := ask(t, dir, key.Bot, key.Binding.Gateway, key.Binding.Placeholder)
		return status
	}

	require.NoError(t, g.Pause(t.Context(), map[string]time.Time{ann.Binding.Gateway: tomorrow}))
	assert.Equal(t, http.StatusTooManyRequests, as(ann))
	assert.Equal(t, http.StatusBadGateway, as(bob))
	listed, err := egresssocket.ReadModels(dir, "ann")
	require.NoError(t, err)
	assert.Len(t, listed, 1)
	require.NoError(t, g.SetApps(t.Context(), nil))
	assert.Equal(t, http.StatusTooManyRequests, as(ann), "a table of the apps keeps it")

	require.NoError(t, g.Pause(t.Context(), nil))
	assert.Equal(t, http.StatusBadGateway, as(ann))
}

func TestSluice_GivesAnErrandItsBotsModelKeyAndNothingElse(t *testing.T) {
	dir := sluice(t)
	key, same, other := modelKey("ann"), httpSecret("same", "ann", modelSite), httpSecret("other", "ann", "other.invalid")
	g := egress.New(dir, confirmed)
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

// The engine asks such a cloud itself, so the bot has the key at its
// proxy socket, for the cloud's host alone, and so has its errand's,
// which has nothing else of its.
func TestSluice_CarriesACloudsKeyToTheCloudAloneForABotAndItsErrands(t *testing.T) {
	dir := sluice(t)
	key, mail := modelKey("ann"), httpSecret("mail", "ann", "mail.invalid")
	key.LLM.Direct = &secret.Direct{API: secret.ProviderVertex, BaseURL: "https://" + modelSite + "/v1", PathPrefix: "/v1/projects/p/", Region: "global", Project: "p"}
	left, err := egress.New(dir, confirmed).Set(t.Context(), []secret.Copy{key, mail}, map[string][]string{"ann": {"errand-1"}})
	require.NoError(t, err)
	require.Empty(t, left)
	connect := func(bot, site string) int {
		conn, err := net.Dial("unix", egresssocket.Proxy(dir, bot))
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()
		_, err = io.WriteString(conn, "CONNECT "+site+":443 HTTP/1.1\r\nHost: "+site+":443\r\n\r\n")
		require.NoError(t, err)
		answer, err := http.ReadResponse(bufio.NewReader(conn), nil)
		require.NoError(t, err)
		return answer.StatusCode
	}

	listed := map[string][]egresssocket.Model{}
	for bot, others := range map[string]int{"ann": http.StatusBadGateway, "errand-1": http.StatusForbidden} {
		assert.Equal(t, http.StatusBadGateway, connect(bot, modelSite), "it went on to the cloud")
		assert.Equal(t, others, connect(bot, "mail.invalid"), bot)
		assert.Equal(t, http.StatusForbidden, connect(bot, "elsewhere.invalid"), bot)
		listed[bot], err = egresssocket.ReadModels(dir, bot)
		require.NoError(t, err)
	}
	status, _ := ask(t, dir, "ann", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusNotFound, status, "the LLM listener has no such key")
	assert.NoFileExists(t, egresssocket.LLM(dir, "errand-1"))
	require.Len(t, listed["ann"], 1)
	assert.Equal(t, &egresssocket.Cloud{API: "vertex", BaseURL: "https://" + modelSite + "/v1", Region: "global", Project: "p"}, listed["ann"][0].Cloud)
	assert.Equal(t, listed["ann"], listed["errand-1"])
	hosts, err := egresssocket.ReadHosts(dir, "errand-1")
	require.NoError(t, err)
	assert.Equal(t, []string{modelSite}, hosts)
}

// An errand's bot has a link to its bot's socket while the bot's key is
// one the LLM listener puts in, and a socket of its own while it is a
// cloud's. The key changes from either to the other with the errand
// there.
func TestSluice_AnErrandsBotFollowsItsBotsKeyToACloudAndBack(t *testing.T) {
	dir := sluice(t)
	g := egress.New(dir, confirmed)
	key, cloud := modelKey("ann"), modelKey("ann")
	cloud.LLM.Direct = &secret.Direct{API: secret.ProviderVertex, BaseURL: "https://" + modelSite + "/v1", PathPrefix: "/v1/projects/p/", Region: "global", Project: "p"}
	errands := map[string][]string{"ann": {"errand-1"}}

	for i, c := range []secret.Copy{key, cloud, key, cloud} {
		left, err := g.Set(t.Context(), []secret.Copy{c}, errands)
		require.NoError(t, err, "the change %d", i)
		require.Empty(t, left)
		// With a cloud it asks through its proxy socket, and has no LLM
		// socket.
		to, err := os.Readlink(egresssocket.LLM(dir, "errand-1"))
		if c.LLM.Direct == nil {
			require.NoError(t, err, "the change %d", i)
			assert.Equal(t, filepath.Base(egresssocket.LLM(dir, "ann")), to, "the change %d", i)
		} else {
			require.ErrorIs(t, err, os.ErrNotExist, "the change %d", i)
		}
		listed, err := egresssocket.ReadModels(dir, "errand-1")
		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, c.LLM.Direct != nil, listed[0].Cloud != nil, "the change %d", i)
	}
}

// A gateway that starts again makes its sockets anew, and an errand
// reaches its bot's by then or none.
func TestSluice_AnErrandFollowsItsBotsSocket(t *testing.T) {
	dir := gatewayDir(t)
	key := modelKey("ann")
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
			left, err := egress.New(dir, confirmed).Set(t.Context(), []secret.Copy{key, modelKey("bob")}, map[string][]string{"ann": {"errand-1"}})
			require.NoError(t, err)
			require.Empty(t, left)
			status, _ := ask(t, dir, "errand-1", key.Binding.Gateway, key.Binding.Placeholder)
			assert.Equal(t, http.StatusBadGateway, status)
			// The bot's key is taken back and given again.
			left, err = egress.New(dir, confirmed).Set(t.Context(), []secret.Copy{modelKey("bob")}, map[string][]string{"ann": {"errand-1"}})
			require.NoError(t, err)
			require.Empty(t, left)
			require.Error(t, reach("errand-1"))
			require.NoError(t, reach("bob"))
		}
		stop()
		require.Error(t, reach("errand-1"))
	}
}

// A worker has a secret of its own and its bot's model keys: its
// destination list keeps the secret's site, and its model requests come
// by its bot's socket, where its own workspace makes none.
func TestSluice_ASideWithASecretOfItsOwnReachesTheModelByItsBotsSocket(t *testing.T) {
	dir := sluice(t)
	key, mail := modelKey("ann"), httpSecret("mail", "w1", "mail.invalid")
	g := egress.New(dir, confirmed)
	// The link is there first, as where the gateway still holds it from a
	// turn before: a workspace that named an LLM socket at its path would
	// be refused.
	for _, copies := range [][]secret.Copy{{key}, {key, mail}, {key, mail}} {
		left, err := g.Set(t.Context(), copies, map[string][]string{"ann": {"w1"}})
		require.NoError(t, err)
		require.Empty(t, left)
	}

	status, said := ask(t, dir, "w1", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusBadGateway, status, said)
	to, err := os.Readlink(egresssocket.LLM(dir, "w1"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Base(egresssocket.LLM(dir, "ann")), to)
	hosts, err := egresssocket.ReadHosts(dir, "w1")
	require.NoError(t, err)
	assert.Equal(t, []string{"mail.invalid"}, hosts)
	own, err := egresssocket.ReadHosts(dir, "ann")
	require.NoError(t, err)
	assert.Empty(t, own, "the worker's secret is none of its bot's")

	// The turn over, neither is left.
	setAll(t, g, []secret.Copy{key})
	_, err = os.Lstat(egresssocket.LLM(dir, "w1"))
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.NoFileExists(t, egresssocket.HostsFile(dir, "w1"))
}

// A start of the app has the gateway of before forget all it holds, one
// that gave a worker a secret of its own among it: its workspace's LLM
// socket is the link to its bot's, which the table must not name.
func TestSluice_AStartOfTheAppForgetsAllWhereAWorkerHadASecret(t *testing.T) {
	for name, forget := range map[string]func(*egress.Gateway) error{
		"drop": func(g *egress.Gateway) error {
			_, err := g.Drop(t.Context(), "mail", "w1")
			return err
		},
		"leave": func(g *egress.Gateway) error { return g.Leave(t.Context(), nil, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := sluice(t)
			key, mail := modelKey("ann"), httpSecret("mail", "w1", "mail.invalid")
			_, err := egress.New(dir, confirmed).Set(t.Context(), []secret.Copy{key, mail}, map[string][]string{"ann": {"w1"}})
			require.NoError(t, err)
			status, said := ask(t, dir, "ann", key.Binding.Gateway, key.Binding.Placeholder)
			require.Equal(t, http.StatusBadGateway, status, "the control: the key is put in: %s", said)

			require.NoError(t, forget(egress.New(dir, confirmed)))

			assert.NoFileExists(t, egresssocket.LLM(dir, "ann"), "the key's workspace is gone from the table")
		})
	}
}
