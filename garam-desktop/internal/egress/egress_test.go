package egress_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/sluice/egressapi"
	"github.com/garamsh/sluice/sealed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// control is a gateway's control API on its socket in dir: it answers
// key's public half, keeps the last table it took and answers records.
type control struct {
	// taking is called as it takes a table.
	taking  func()
	table   egressapi.Table
	records egressapi.Records
	forgot  string
	// cas are the CA of each workspace the gateway holds one for.
	cas map[string]string
}

// confirmed is an owner who confirmed no address inside a network.
func confirmed(context.Context, string) ([]netip.Addr, error) { return nil, nil }

func serve(t *testing.T, dir string, key *ecdh.PrivateKey) *control {
	t.Helper()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	l, err := net.Listen("unix", egresssocket.Control(dir))
	require.NoError(t, err)
	c := &control{cas: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/workspaces/{id}/ca", func(w http.ResponseWriter, r *http.Request) {
		ca, ok := c.cas[r.PathValue("id")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(egressapi.ErrorAnswer{Message: "no such workspace"})
			return
		}
		_ = json.NewEncoder(w).Encode(egressapi.Authority{Certificate: ca})
	})
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(egressapi.Health{Instance: "this"})
	})
	mux.HandleFunc("GET /v1/keys", func(w http.ResponseWriter, _ *http.Request) {
		pub := key.PublicKey().Bytes()
		_ = json.NewEncoder(w).Encode(egressapi.Keys{Keys: []egressapi.Key{{ID: sealed.KeyID(pub), PublicKey: pub}}})
	})
	mux.HandleFunc("PUT /v1/table", func(w http.ResponseWriter, r *http.Request) {
		var tb egressapi.Table
		if err := json.NewDecoder(r.Body).Decode(&tb); err != nil {
			http.Error(w, `{"message":"bad"}`, http.StatusBadRequest)
			return
		}
		if _, err := tb.Check(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(egressapi.ErrorAnswer{Message: err.Error()})
			return
		}
		if c.taking != nil {
			c.taking()
		}
		c.table = tb
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/records", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(c.records) })
	mux.HandleFunc("DELETE /v1/records", func(w http.ResponseWriter, r *http.Request) {
		c.forgot = r.URL.Query().Get("epoch") + "@" + r.URL.Query().Get("through")
		w.WriteHeader(http.StatusNoContent)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return c
}

// setAll sets copies, all of which the gateway takes.
func setAll(t *testing.T, g *egress.Gateway, copies []secret.Copy) {
	t.Helper()
	left, err := g.Set(t.Context(), copies, nil)
	require.NoError(t, err)
	require.Empty(t, left)
}

func gatewayDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "eg")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// modelSite is a site no name server resolves, so that a request the
// gateway carries ends there.
const modelSite = "model.invalid"

func modelKey(bot string) secret.Copy {
	return secret.Copy{Bot: bot, Value: "made-up", LLM: &secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"m"}},
		Binding: secret.Binding{Secret: "claude", Gateway: secret.GatewayName("claude", bot), Model: secret.ProviderAnthropic,
			Placeholder: secret.StandIn("claude", bot), Sites: []string{modelSite}}}
}

func httpSecret(id, bot string, sites ...string) secret.Copy {
	return secret.Copy{Bot: bot, Value: "other", Binding: secret.Binding{Secret: id, Gateway: secret.GatewayName(id, bot),
		Placeholder: secret.StandIn(id, bot), Sites: sites}}
}

func addresses(texts ...string) []netip.Addr {
	all := make([]netip.Addr, 0, len(texts))
	for _, a := range texts {
		all = append(all, netip.MustParseAddr(a))
	}
	return all
}

// An app that is cut off as it gives a table leaves a gateway that may
// have taken it, or may hold the one before.
func TestSet_WritesWhatTheGatewayMayGrantBeforeItTakesTheTable(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, dir, key)
	ann, bob := modelKey("ann"), modelKey("bob")
	held := func(file string) string {
		raw, _ := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // the test's folder
		return string(raw)
	}
	granted := func() string { return held("granted") }
	var then, thenAt string
	c.taking = func() { then, thenAt = granted(), held("addresses") }
	at := addresses("10.9.0.5")
	g := egress.New(dir, func(context.Context, string) ([]netip.Addr, error) { return at, nil })
	setAll(t, g, []secret.Copy{ann})
	at = addresses("10.9.0.6")
	require.NoError(t, g.Again(t.Context()))
	assert.JSONEq(t, `["model.invalid 10.9.0.5", "model.invalid 10.9.0.6"]`, thenAt)
	assert.JSONEq(t, `["model.invalid 10.9.0.6"]`, held("addresses"))
	assert.Contains(t, then, ann.Binding.Gateway)
	setAll(t, g, []secret.Copy{bob})
	assert.Contains(t, then, ann.Binding.Gateway)
	assert.Contains(t, then, bob.Binding.Gateway)
	assert.NotContains(t, granted(), ann.Binding.Gateway)
	assert.Contains(t, granted(), bob.Binding.Gateway)
}

func TestSet_SealsEachCopyAndSetsEachBotsWorkspaceAndDestinations(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, dir, key)
	g := egress.New(dir, confirmed)
	ready, err := g.Ready(t.Context())
	require.NoError(t, err)
	require.True(t, ready)
	require.NoError(t, egresssocket.WriteHosts(dir, "gone", []string{"old.example.com"}))
	require.NoError(t, egresssocket.WriteCA(dir, "gone", "old CA"))
	require.NoError(t, egresssocket.WriteModels(dir, "gone", []egresssocket.Model{{Provider: "anthropic", Secret: "g", Placeholder: "p"}}))
	c.cas[egresssocket.ID("ann")] = "-----BEGIN CERTIFICATE-----\nann\n-----END CERTIFICATE-----\n"

	gh := secret.Binding{Secret: "github", Gateway: secret.GatewayName("github", "ann"), Placeholder: secret.StandIn("github", "ann"), Sites: []string{"api.github.com"}}
	model := secret.Binding{Secret: "claude", Gateway: secret.GatewayName("claude", "ann"), Placeholder: secret.StandIn("claude", "ann"),
		Sites: []string{"api.anthropic.com"}, Model: secret.ProviderAnthropic}
	setAll(t, g, []secret.Copy{
		{Bot: "ann", Binding: gh, Value: "ghp_value"},
		{Bot: "ann", Binding: model, Value: "sk-ant", LLM: &secret.LLM{Provider: secret.ProviderAnthropic,
			AllowedModels: []string{"claude-sonnet", "claude-opus"}}},
	})

	require.Len(t, c.table.Workspaces, 1)
	w := c.table.Workspaces[0]
	assert.Equal(t, egresssocket.ID("ann"), w.ID)
	assert.Equal(t, egresssocket.Proxy(dir, "ann"), w.Socket)
	assert.Equal(t, egresssocket.LLM(dir, "ann"), w.LLMSocket)
	assert.Equal(t, []string{"api.github.com", "api.anthropic.com"}, w.Hosts, "the LLM listener refuses a host that is not here")
	rules, err := c.table.Check()
	require.NoError(t, err)
	for a := range rules.All() {
		assert.True(t, a.Intercepts("api.github.com", 443))
		assert.False(t, a.Intercepts("api.anthropic.com", 443), "no secret is put in on the way of a model key's host")
	}
	assert.Equal(t, []egressapi.Binding{
		{Placeholder: gh.Placeholder, Secret: egressapi.SecretRef{Caller: egress.Caller, Name: gh.Gateway}},
		{Placeholder: model.Placeholder, Secret: egressapi.SecretRef{Caller: egress.Caller, Name: model.Gateway}},
	}, w.Bindings)
	require.Len(t, c.table.Secrets, 2)
	for i, want := range []string{"ghp_value", "sk-ant"} {
		s := c.table.Secrets[i]
		info, err := s.Fields().Info(sealed.ValueLabel)
		require.NoError(t, err)
		opened, err := sealed.Open(key, info, s.Sealed)
		require.NoError(t, err)
		assert.Equal(t, want, string(opened))
	}
	llm := c.table.Secrets[1]
	assert.Equal(t, egressapi.ProviderLLM, llm.Provider)
	assert.Equal(t, []string{"claude-opus", "claude-sonnet"}, llm.LLM.AllowedModels)

	hosts, err := egresssocket.ReadHosts(dir, "ann")
	require.NoError(t, err)
	assert.Equal(t, []string{"api.github.com"}, hosts, "the daemon sends the bot's own requests to a model key's host as before")
	gone, err := egresssocket.ReadHosts(dir, "gone")
	require.NoError(t, err)
	assert.Empty(t, gone, "a bot the table no longer holds has no destination list")

	models, err := egresssocket.ReadModels(dir, "ann")
	require.NoError(t, err)
	assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Secret: model.Gateway, Placeholder: model.Placeholder}}, models,
		"the model key the daemon hands the bot's engine, by its placeholder alone")
	ca, err := egresssocket.ReadCA(dir, "ann")
	require.NoError(t, err)
	assert.Equal(t, c.cas[egresssocket.ID("ann")], ca)
	for _, path := range []string{egresssocket.CAFile(dir, "gone"), egresssocket.ModelsFile(dir, "gone")} {
		assert.NoFileExists(t, path, "a bot the table no longer holds has no files")
	}
}

func TestSet_RemovesTheCAOfABotTheGatewayHoldsNoneFor(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	serve(t, dir, key)
	require.NoError(t, egresssocket.WriteCA(dir, "ann", "an earlier CA"))

	setAll(t, egress.New(dir, confirmed), []secret.Copy{{Bot: "ann", Value: "v",
		Binding: secret.Binding{Gateway: "g1", Placeholder: "p1", Sites: []string{"api.github.com"}}}})

	assert.NoFileExists(t, egresssocket.CAFile(dir, "ann"))
	models, err := egresssocket.ReadModels(dir, "ann")
	require.NoError(t, err)
	assert.Empty(t, models, "a bot given no model key has none listed")
}

// The gateway takes a table whole or not at all, so what it would refuse
// is left out and the rest is set.
func TestSet_LeavesOutACopyTheGatewayWouldRefuseAndSetsTheRest(t *testing.T) {
	http := func(id, value string, sites ...string) secret.Copy {
		return secret.Copy{Bot: "ann", Value: secret.Value(value), Binding: secret.Binding{Secret: id,
			Gateway: secret.GatewayName(id, "ann"), Placeholder: secret.StandIn(id, "ann"), Sites: sites}}
	}
	model := http("bad", strings.Repeat("v", egressapi.MaxValue+1), "api.anthropic.com")
	model.LLM = &secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-sonnet"}}
	var many []secret.Copy
	for i := range egressapi.MaxBindings {
		many = append(many, http(fmt.Sprint("s", i), "v", "api.github.com"))
	}
	for name, tt := range map[string]struct {
		copies []secret.Copy
		err    error
		models []egresssocket.Model
	}{
		"a site that is an address":         {[]secret.Copy{http("bad", "v", "10.0.0.1:8123")}, egress.ErrSite, nil},
		"no site":                           {[]secret.Copy{http("bad", "v")}, egress.ErrRefused, nil},
		"a value longer than it takes":      {[]secret.Copy{http("bad", strings.Repeat("v", egressapi.MaxValue+1), "a.example.com")}, egress.ErrRefused, nil},
		"more secrets than it takes of one": {append(many, http("bad", "v", "api.github.com")), egress.ErrRefused, nil},
		"a model key": {[]secret.Copy{model}, egress.ErrRefused,
			[]egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingRefused}}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := gatewayDir(t)
			key, err := ecdh.X25519().GenerateKey(rand.Reader)
			require.NoError(t, err)
			c := serve(t, dir, key)
			g := egress.New(dir, confirmed)
			good := http("good", "v", "api.github.com")
			good.Bot = "bob"

			left, err := g.Set(t.Context(), append(slices.Clone(tt.copies), good), nil)

			require.NoError(t, err)
			require.Len(t, left, 1)
			require.ErrorIs(t, left["bad"], tt.err)
			assert.NotContains(t, left["bad"].Error(), "10.0.0.1", "a site is the owner's, and this goes to the log")
			assert.Len(t, c.table.Secrets, len(tt.copies), "all but the one left out")
			assert.Equal(t, egresssocket.ID("bob"), c.table.Workspaces[len(c.table.Workspaces)-1].ID)
			models, err := egresssocket.ReadModels(dir, "ann")
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.models, models)
			listed, err := egresssocket.ModelsListed(dir)
			require.NoError(t, err)
			assert.True(t, listed)
			require.NoError(t, g.SetApps(t.Context(), nil), "the apps are set beside it")
		})
	}
}

func TestUsage_ReadsTheModelRecordsOfGaramsSecretsAndForgets(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, dir, key)
	minute := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	ref := egressapi.SecretRef{Caller: egress.Caller, Name: "g1"}
	c.records = egressapi.Records{Epoch: "e1", Records: []egressapi.Record{
		{Seq: 4, LLMUsage: &egressapi.LLMUsage{Workspace: "w", Secret: ref, Model: "m", Minute: minute, Requests: 2, InputTokens: 10, OutputTokens: 5, UnreadRequests: 1}},
		{Seq: 6, SecretUse: &egressapi.SecretUse{Workspace: "w", Secret: ref, Host: "api.github.com", Minute: minute, Count: 1}},
		{Seq: 7, LLMUsage: &egressapi.LLMUsage{Workspace: "w", Secret: egressapi.SecretRef{Caller: "other", Name: "g1"}, Model: "m", Requests: 9}},
	}}
	g := egress.New(dir, confirmed)

	page, err := g.Usage(t.Context(), dir, "", 0)
	require.NoError(t, err)

	assert.Equal(t, "e1", page.Epoch)
	assert.Equal(t, int64(7), page.Through)
	assert.True(t, page.More)
	assert.Equal(t, []secret.UsageEvent{
		{Workspace: "w", At: minute, Binding: "g1", Model: "m", Requests: 2, InputTokens: 10, OutputTokens: 5, UnreadRequests: 1},
	}, page.Events)
	require.NoError(t, g.Forget(t.Context(), dir, page.Epoch, page.Through))
	assert.Equal(t, "e1@7", c.forgot)
}

// A bot's open connection stays with the gateway of before, whose
// records count too.
func TestUsage_ReadsEveryGatewayABotMayUse(t *testing.T) {
	home := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	now, before, gone := filepath.Join(home, "aaaaaa"), filepath.Join(home, "bbbbbb"), filepath.Join(home, "cccccc")
	require.NoError(t, os.MkdirAll(gone, 0o700))
	for dir, epoch := range map[string]string{now: "e1", before: "e0"} {
		serve(t, dir, key).records = egressapi.Records{Epoch: epoch, Records: []egressapi.Record{
			{Seq: 1, LLMUsage: &egressapi.LLMUsage{Secret: egressapi.SecretRef{Caller: egress.Caller, Name: "g1"}, Model: "m", Requests: 1}},
		}}
	}
	g := egress.New(now, confirmed)

	require.Equal(t, []string{now, before, gone}, g.Sources())
	for source, epoch := range map[string]string{now: "e1", before: "e0", gone: ""} {
		if source == gone && !endedIsKnown {
			continue
		}
		page, err := g.Usage(t.Context(), source, "", 0)
		require.NoError(t, err)
		assert.Equal(t, epoch, page.Epoch)
		assert.Equal(t, epoch != "", page.More, "a gateway that ended holds no record")
	}
	assert.Equal(t, []string{home}, egress.New(home, confirmed).Sources(), "a gateway with no generations is the one there is")
}

// What may be on the owner's own network is what the owner named, each
// site as it is written, and a model key's host, at the addresses the
// owner confirmed. A list with none is there, since the gateway takes
// every address where there is no list.
func TestSet_ListsAsInternalWhatTheOwnerNamedExactly(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, dir, key)
	at := map[string][]netip.Addr{"wiki.example": addresses("10.9.0.5", "fd12::5"), modelSite: addresses("10.9.0.7")}
	var unread error
	g := egress.New(dir, func(_ context.Context, host string) ([]netip.Addr, error) { return at[host], unread })
	require.NoError(t, g.SetApps(t.Context(), []egress.App{
		{Bot: "ann", Registration: "R", Organization: "root", Connection: "garam", Hosts: []string{"api.garam.example"}, OwnersHosts: true},
		{Bot: "ann", Registration: "R", Organization: "acme", Connection: "mail", Hosts: []string{"mail.example"}},
	}))
	setAll(t, g, []secret.Copy{
		httpSecret("wiki", "ann", "wiki.example:8443", "*.wild.example", "wiki.example"),
		modelKey("ann"),
		httpSecret("other", "bob", "other.example"),
	})

	require.Len(t, c.table.Workspaces, 2)
	ann, bob := c.table.Workspaces[0], c.table.Workspaces[1]
	assert.Equal(t, []string{"wiki.example:8443", "wiki.example:443", "api.garam.example:443"}, ann.Internal)
	assert.Contains(t, ann.Hosts, "*.wild.example")
	assert.Contains(t, ann.Hosts, "mail.example")
	assert.Equal(t, []string{"other.example:443"}, bob.Internal)
	assert.Equal(t, map[string][]string{
		"wiki.example:8443": {"10.9.0.5", "fd12::5"}, "wiki.example:443": {"10.9.0.5", "fd12::5"}, "api.garam.example:443": {},
	}, ann.InternalAddresses)
	assert.Equal(t, map[string][]string{"other.example:443": {}}, bob.InternalAddresses)
	// Every list there can be is there, whatever the owner confirmed.
	lists := func() (models, others [][]string) {
		for _, s := range c.table.Secrets {
			if s.Provider == egressapi.ProviderLLM {
				models = append(models, s.Addresses)
			} else {
				assert.Nil(t, s.Addresses, "the gateway refuses a table with them")
			}
		}
		for _, w := range c.table.Workspaces {
			for _, site := range w.Internal {
				list, ok := w.InternalAddresses[site]
				assert.True(t, ok, site)
				others = append(others, list)
			}
		}
		return models, others
	}
	models, _ := lists()
	assert.Equal(t, [][]string{{"10.9.0.7"}}, models)
	for _, failure := range []error{nil, errors.New("not read")} {
		at[modelSite], unread = nil, failure
		require.NoError(t, g.Again(t.Context()))
		models, others := lists()
		assert.Equal(t, [][]string{{}}, models, "an empty list and not none")
		assert.Len(t, others, 4)
		for _, list := range others {
			assert.NotNil(t, list)
			assert.True(t, failure == nil || len(list) == 0)
		}
	}
	assert.Empty(t, c.table.Forbidden, "the gateway itself refuses the networks of before")
	_, err = c.table.Check()
	require.NoError(t, err)
}

func TestSetApps_BindsABrokerSecretToEachRegisteredBotsWorkspaceUnderItsSandbox(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, dir, key)
	g := egress.New(dir, confirmed)
	mail := egress.App{Bot: "ann", Registration: "REG1", Organization: "acme", Connection: "mail", Hosts: []string{"gmail.googleapis.com"}}
	shared := egress.App{Bot: "ann", Registration: "REG1", Organization: "acme", Connection: "drive",
		Hosts: []string{"www.googleapis.com", "api.github.com"}}
	other := egress.App{Bot: "bea", Registration: "REG2", Organization: "acme", Connection: "drive", Hosts: shared.Hosts}

	require.NoError(t, g.SetApps(t.Context(), []egress.App{mail, shared, other}))
	assert.Empty(t, c.table.Workspaces, "the apps alone set no table before the hub gives its copies")

	gh := secret.Binding{Secret: "github", Gateway: secret.GatewayName("github", "ann"), Placeholder: secret.StandIn("github", "ann"),
		Sites: []string{"api.github.com"}}
	setAll(t, g, []secret.Copy{{Bot: "ann", Binding: gh, Value: "ghp_value"}})

	require.Len(t, c.table.Workspaces, 2)
	ann, bea := c.table.Workspaces[0], c.table.Workspaces[1]
	mailRef := egressapi.SecretRef{Caller: egress.Caller, Name: egress.AppSecretName("acme", "mail")}
	driveRef := egressapi.SecretRef{Caller: egress.Caller, Name: egress.AppSecretName("acme", "drive")}
	assert.Equal(t, &egressapi.Sandbox{Namespace: egress.SandboxNamespace, Name: egresssocket.ID("ann"), UID: "REG1"}, ann.Sandbox)
	assert.Empty(t, ann.Principal)
	assert.Equal(t, []egressapi.Binding{
		{Placeholder: gh.Placeholder, Secret: egressapi.SecretRef{Caller: egress.Caller, Name: gh.Gateway}},
		{Placeholder: "{{connection:mail}}", Secret: mailRef},
		{Placeholder: "{{connection:drive}}", Secret: driveRef},
	}, ann.Bindings)
	assert.Equal(t, []string{"api.github.com", "gmail.googleapis.com", "www.googleapis.com"}, ann.Hosts)
	assert.Equal(t, &egressapi.Sandbox{Namespace: egress.SandboxNamespace, Name: egresssocket.ID("bea"), UID: "REG2"}, bea.Sandbox)
	assert.Equal(t, []egressapi.Binding{{Placeholder: "{{connection:drive}}", Secret: driveRef}}, bea.Bindings)
	require.Len(t, c.table.Secrets, 3, "an organization's connection is one secret, whichever bots bind it")
	for _, s := range c.table.Secrets[1:] {
		assert.Equal(t, egressapi.ProviderBroker, s.Provider)
		assert.Empty(t, s.Sealed, "a broker secret holds no value")
		assert.Empty(t, s.KeyID)
	}
	assert.Equal(t, "mail", c.table.Secrets[1].Connection)
	hosts, err := egresssocket.ReadHosts(dir, "bea")
	require.NoError(t, err)
	assert.Equal(t, shared.Hosts, hosts, "a bot with apps alone has its destination list")

	require.NoError(t, g.SetApps(t.Context(), []egress.App{mail}))
	require.Len(t, c.table.Workspaces, 1, "an app left out is forgotten, the copies kept")
	assert.Len(t, c.table.Workspaces[0].Bindings, 2)
	gone, err := egresssocket.ReadHosts(dir, "bea")
	require.NoError(t, err)
	assert.Empty(t, gone)
}

func TestSetApps_BindsAPersonalBotsServiceUnderItsGRNAsTheSandboxUid(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, dir, key)
	g := egress.New(dir, confirmed)
	pat := egress.App{Bot: "pat", Registration: "grn:root/iam/bot/p1", Organization: "root", Connection: "garam",
		Hosts: []string{"api.garam.example"}}
	gh := secret.Binding{Secret: "github", Gateway: secret.GatewayName("github", "pat"), Placeholder: secret.StandIn("github", "pat"),
		Sites: []string{"api.github.com"}}
	require.NoError(t, g.SetApps(t.Context(), []egress.App{pat}))

	setAll(t, g, []secret.Copy{{Bot: "pat", Binding: gh, Value: "ghp_value"}})

	require.Len(t, c.table.Workspaces, 1)
	w := c.table.Workspaces[0]
	assert.Equal(t, &egressapi.Sandbox{Namespace: egress.SandboxNamespace, Name: egresssocket.ID("pat"), UID: "grn:root/iam/bot/p1"}, w.Sandbox,
		"a personal bot is in the table as a registered one is, by its GRN where it has no registration")
	assert.Contains(t, w.Bindings, egressapi.Binding{Placeholder: "{{connection:garam}}",
		Secret: egressapi.SecretRef{Caller: egress.Caller, Name: egress.AppSecretName("root", "garam")}})
	assert.Contains(t, w.Hosts, "api.garam.example")
}

func TestSetApps_LeavesOutAnAppTheGatewayWouldRefuseAndKeepsTheRest(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, dir, key)
	g := egress.New(dir, confirmed)
	setAll(t, g, nil)

	require.NoError(t, g.SetApps(t.Context(), []egress.App{
		{Bot: "ann", Registration: "REG1", Organization: "acme", Connection: "lan", Hosts: []string{"10.0.0.1"}},
		{Bot: "ann", Registration: "REG1", Organization: "acme", Connection: "none"},
		{Bot: "ann", Registration: "REG1", Organization: "acme", Connection: "mail", Hosts: []string{"gmail.googleapis.com"}},
	}))

	require.Len(t, c.table.Workspaces, 1)
	assert.Equal(t, []egressapi.Binding{{Placeholder: "{{connection:mail}}",
		Secret: egressapi.SecretRef{Caller: egress.Caller, Name: egress.AppSecretName("acme", "mail")}}}, c.table.Workspaces[0].Bindings)
}

func TestSet_MarksTheModelKeysListedOnceEveryListIsWritten(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	serve(t, dir, key)
	g := egress.New(dir, confirmed)
	listed := func() bool {
		ok, err := egresssocket.ModelsListed(dir)
		require.NoError(t, err)
		return ok
	}
	require.False(t, listed())

	setAll(t, g, nil)
	assert.True(t, listed())

	// A folder in the place of ann's list fails its write.
	require.NoError(t, os.MkdirAll(filepath.Join(egresssocket.ModelsFile(dir, "ann"), "in-the-way"), 0o700))
	_, err = g.Set(t.Context(), []secret.Copy{{Bot: "ann", Value: "v",
		Binding: secret.Binding{Secret: "s", Gateway: "g", Placeholder: "p", Sites: []string{"api.github.com"}}}}, nil)
	require.Error(t, err)
	assert.False(t, listed(), "a list that was not written")
}

func TestHoldNoModelKeys_MarksThemListedWhereTheGatewayNeverRan(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "egress")
	require.NoError(t, egress.New(dir, confirmed).HoldNoModelKeys(t.Context()))
	listed, err := egresssocket.ModelsListed(dir)
	require.NoError(t, err)
	assert.True(t, listed)
	if runtime.GOOS != "windows" { // which has no such modes
		info, err := os.Stat(egresssocket.Sockets(dir))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	}

	require.NoError(t, egresssocket.WriteModels(dir, "ann", []egresssocket.Model{{Provider: "anthropic", Secret: "g", Placeholder: "p"}}))
	require.NoError(t, egress.New(dir, confirmed).HoldNoModelKeys(t.Context()))
	models, err := egresssocket.ReadModels(dir, "ann")
	require.NoError(t, err)
	assert.Empty(t, models, "a key taken back while the gateway did not run")
}

// The apps are set apart from the secrets, and set no copy again that Set
// or Drop left out of the table before it failed.
func TestSetApps_PutsNoCopyBackThatWasTakenOut(t *testing.T) {
	copyOf := func(bot string) secret.Copy {
		return secret.Copy{Bot: bot, Value: "v", Binding: secret.Binding{Secret: "gh", Gateway: secret.GatewayName("gh", bot),
			Placeholder: secret.StandIn("gh", bot), Sites: []string{"api.github.com"}}}
	}
	for name, takeOut := range map[string]func(*egress.Gateway) error{
		"Set": func(g *egress.Gateway) error {
			_, err := g.Set(t.Context(), []secret.Copy{copyOf("bob")}, nil)
			return err
		},
		"Drop": func(g *egress.Gateway) error { _, err := g.Drop(t.Context(), "gh", "ann"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			dir := gatewayDir(t)
			key, err := ecdh.X25519().GenerateKey(rand.Reader)
			require.NoError(t, err)
			c := serve(t, dir, key)
			g := egress.New(dir, confirmed)
			setAll(t, g, []secret.Copy{copyOf("ann"), copyOf("bob")})
			require.Len(t, c.table.Secrets, 2)

			// A folder in the place of bob's CA fails its write.
			require.NoError(t, os.MkdirAll(filepath.Join(egresssocket.CAFile(dir, "bob"), "in-the-way"), 0o700))
			require.Error(t, takeOut(g))
			require.NoError(t, os.RemoveAll(egresssocket.CAFile(dir, "bob")))
			require.NoError(t, g.SetApps(t.Context(), nil))

			require.Len(t, c.table.Secrets, 1)
			assert.Equal(t, secret.GatewayName("gh", "bob"), c.table.Secrets[0].Name)
		})
	}
}

// endedIsKnown says whether a gateway of this PC that ended is told from
// one that does not answer. Windows says it in codes of its own, and on
// Windows the gateway runs in garam's Linux (ADR-0477).
const endedIsKnown = runtime.GOOS != "windows"

func TestReady_ASocketNobodyListensOnIsNoGateway(t *testing.T) {
	if !endedIsKnown {
		t.Skip("no gateway runs on this PC itself")
	}
	dir := gatewayDir(t)
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: egresssocket.Control(dir), Net: "unix"})
	require.NoError(t, err)
	l.SetUnlinkOnClose(false)
	require.NoError(t, l.Close())
	g := egress.New(dir, confirmed)

	ready, err := g.Ready(t.Context())
	require.NoError(t, err)
	assert.False(t, ready)
	_, err = g.Set(t.Context(), nil, nil)
	require.ErrorIs(t, err, egress.ErrUnreachable)
	assert.NotContains(t, err.Error(), dir, "it goes to the log")
}

// A gateway serves no socket whose path is too long for one, so bots with
// no key wait for none.
func TestReady_WhereTheSocketsPathIsTooLongNoGatewayRuns(t *testing.T) {
	dir := filepath.Join(gatewayDir(t), strings.Repeat("a", 110))
	ready, err := egress.New(dir, confirmed).Ready(t.Context())
	require.NoError(t, err)
	assert.False(t, ready)
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	ready, err = egress.New(dir, confirmed).Ready(t.Context())
	require.NoError(t, err)
	assert.False(t, ready)
}

// An errand's requests come to its bot's own socket, so the gateway
// counts them against that bot's limits.
func TestSet_AnErrandsBotReachesTheModelByItsBotsSocketAlone(t *testing.T) {
	dir := gatewayDir(t)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, dir, key)
	g := egress.New(dir, confirmed)
	copies := []secret.Copy{
		{Bot: "ann", Value: "ghp", Binding: secret.Binding{Secret: "gh", Gateway: secret.GatewayName("gh", "ann"),
			Placeholder: secret.StandIn("gh", "ann"), Sites: []string{"api.github.com"}}},
		{Bot: "ann", Value: "sk", LLM: &secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-opus"}},
			Binding: secret.Binding{Secret: "claude", Gateway: secret.GatewayName("claude", "ann"), Model: secret.ProviderAnthropic,
				Placeholder: secret.StandIn("claude", "ann"), Sites: []string{"api.anthropic.com"}}},
	}
	for range 2 {
		left, err := g.Set(t.Context(), copies, map[string][]string{"ann": {"errand-1"}, "bob": {"errand-2"}})
		require.NoError(t, err)
		require.Empty(t, left)
	}

	require.Len(t, c.table.Workspaces, 1, "an errand's bot has none of its own")
	require.Len(t, c.table.Secrets, 2)
	models, err := egresssocket.ReadModels(dir, "errand-1")
	require.NoError(t, err)
	require.Len(t, models, 1)
	own, err := egresssocket.ReadModels(dir, "ann")
	require.NoError(t, err)
	assert.Equal(t, own, models)
	hosts, err := egresssocket.ReadHosts(dir, "errand-1")
	require.NoError(t, err)
	assert.Empty(t, hosts, "its bot's other secret")
	assert.NoFileExists(t, egresssocket.ModelsFile(dir, "errand-2"), "its bot has no key")

	l, err := net.Listen("unix", egresssocket.LLM(dir, "ann"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	if runtime.GOOS != "windows" { // which connects to no socket by a link
		conn, err := net.Dial("unix", egresssocket.LLM(dir, "errand-1"))
		require.NoError(t, err)
		require.NoError(t, conn.Close())
	}

	setAll(t, g, copies)
	_, err = os.Lstat(egresssocket.LLM(dir, "errand-1"))
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.NoFileExists(t, egresssocket.ModelsFile(dir, "errand-1"))
	_, err = os.Stat(egresssocket.LLM(dir, "ann"))
	assert.NoError(t, err)
}
