package daemon

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/garamsh/mvmd/lib/machineapi/machineapifake"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
)

const linkCaller = "garam"

// reports keeps every readiness the mvmd provider reports.
type reports struct {
	mu   sync.Mutex
	list []v1alpha1.Provider
}

func (r *reports) add(p v1alpha1.Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, p)
}

func (r *reports) last() v1alpha1.Provider {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.list[len(r.list)-1]
}

// linkFleet is a Machine API on the loopback and the link of its caller, as the desktop app hands it.
type linkFleet struct {
	server *machineapifake.Server
	link   v1alpha1.MvmdLink
	now    atomic.Pointer[time.Time]
}

func newLinkFleet(t *testing.T) *linkFleet {
	t.Helper()
	server := machineapifake.Start(t, machineapifake.Options{Zone: "garam.run"})
	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	conn, err := tls.Dial("tcp", u.Host, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // reads the fake's certificate to trust it
	require.NoError(t, err)
	ca := pemOf("CERTIFICATE", conn.ConnectionState().PeerCertificates[0].Raw)
	_ = conn.Close()
	f := &linkFleet{server: server}
	now := time.Now()
	f.now.Store(&now)
	f.link = v1alpha1.MvmdLink{MachineAPI: server.URL, CA: ca, Proxy: "127.0.0.1:7643", ProxyCA: selfSigned(t)}
	f.pair(t)
	return f
}

// pair hands the link a new caller pair of the fake.
func (f *linkFleet) pair(t *testing.T) {
	t.Helper()
	_, key, cert := f.server.ClientWithPair(linkCaller, machineapifake.CallerRole)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	f.link.Certificate, f.link.Key = pemOf("CERTIFICATE", cert.Raw), pemOf("PRIVATE KEY", der)
}

func (f *linkFleet) clock() time.Time { return *f.now.Load() }

func pemOf(kind string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}))
}

func selfSigned(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "zone"}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	return pemOf("CERTIFICATE", der)
}

func newTestLink(t *testing.T, f *linkFleet, r *reports) *MvmdLink {
	t.Helper()
	l, err := NewMvmdLink(t.Context(), MvmdLinkOptions{RootDiskBytes: 1 << 30, Report: r.add, Logger: quiet, Now: f.clock})
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	return l
}

// Before a link the provider is not ready and serves nothing, and an acquire waits (LINK-3).
func TestMvmdLink_LINK3_ServesNothingBeforeALink(t *testing.T) {
	f := newLinkFleet(t)
	var r reports
	l := newTestLink(t, f, &r)

	assert.False(t, r.last().Ready)
	assert.Contains(t, r.last().Message, "caller certificate")
	_, err := l.List(t.Context())
	require.ErrorIs(t, err, ErrNotLinked)
	_, _, err = l.Create(t.Context(), "w", workspace.Spec{})
	require.ErrorIs(t, err, ErrNotLinked)
	var refused *accessRefusal
	require.True(t, errors.As(providerError(err), &refused))
	assert.Equal(t, http.StatusServiceUnavailable, refused.status)
	assert.Equal(t, access.CodeTemporarilyUnavailable, refused.code)
}

// A link makes the provider ready and its workspaces those of the handed caller, and a pair that
// expires makes it not ready again (LINK-2, LINK-3).
func TestMvmdLink_LINK2_ServesTheHandedCallerUntilItExpires(t *testing.T) {
	f := newLinkFleet(t)
	var r reports
	l := newTestLink(t, f, &r)

	require.NoError(t, l.Link(t.Context(), f.link))
	assert.True(t, r.last().Ready)
	_, err := l.List(t.Context())
	require.NoError(t, err)

	later := time.Now().Add(48 * time.Hour)
	f.now.Store(&later)
	_, err = l.List(t.Context())
	require.ErrorIs(t, err, ErrNotLinked, "the fake's caller certificate lasts 24 hours")
	assert.False(t, l.Readiness().Ready)
	assert.Contains(t, l.Readiness().Message, "expired")
}

// A renewal handed for the same Machine API keeps the provider and changes its pair alone.
func TestMvmdLink_LINK2_ARenewalKeepsTheProvider(t *testing.T) {
	f := newLinkFleet(t)
	var r reports
	l := newTestLink(t, f, &r)
	require.NoError(t, l.Link(t.Context(), f.link))
	first, err := l.current()
	require.NoError(t, err)

	f.pair(t)
	require.NoError(t, l.Link(t.Context(), f.link))
	second, err := l.current()
	require.NoError(t, err)
	assert.Same(t, first, second)
}

// A link that would send the caller's pair off the host, or that is not a pair, is refused and
// changes nothing (LINK-1).
func TestMvmdLink_LINK1_RefusesALinkOffTheLoopback(t *testing.T) {
	f := newLinkFleet(t)
	var r reports
	l := newTestLink(t, f, &r)

	for name, refusal := range map[string]struct {
		change func(*v1alpha1.MvmdLink)
		says   string
	}{
		"machine API elsewhere": {func(k *v1alpha1.MvmdLink) { k.MachineAPI = "https://192.0.2.1:7600" }, "loopback"},
		"proxy elsewhere":       {func(k *v1alpha1.MvmdLink) { k.Proxy = "192.0.2.1:7643" }, "loopback"},
		"no key":                {func(k *v1alpha1.MvmdLink) { k.Key = "" }, "PEM pair"},
		"binding with no hosts": {func(k *v1alpha1.MvmdLink) {
			k.Bindings = map[string][]v1alpha1.SecretBinding{"ada": {{Placeholder: "p", Secret: "s"}}}
		}, "binding"},
	} {
		link := f.link
		refusal.change(&link)
		err := l.Link(t.Context(), link)
		require.ErrorIs(t, err, ErrInvalidRequest, name)
		assert.ErrorContains(t, err, refusal.says, name)
	}
	assert.False(t, l.Readiness().Ready, "a refused link changes nothing")
	require.NoError(t, l.Link(t.Context(), f.link), "control: the link as handed is taken")
}

// A Bot's workspace is made with the bindings handed for it, their hosts added to its gateway's
// (LINK-4).
func TestMvmdLink_LINK4_BindsWhatWasHandedForTheBot(t *testing.T) {
	f := newLinkFleet(t)
	var r reports
	l := newTestLink(t, f, &r)
	link := f.link
	link.Bindings = map[string][]v1alpha1.SecretBinding{"ada": {
		{Placeholder: "garam-stand-in-1", Secret: "s1", Hosts: []string{"api.example.com:443", "claude.ai:443"}},
	}}
	require.NoError(t, l.Link(t.Context(), link))

	hosts, bound := l.BindingsOf("ada", []string{"claude.ai:443"})
	assert.Equal(t, []string{"claude.ai:443", "api.example.com:443"}, hosts)
	assert.Equal(t, []workspace.SecretBinding{{Placeholder: "garam-stand-in-1", Secret: "s1"}}, bound)
	hosts, bound = l.BindingsOf("grace", nil)
	assert.Empty(t, hosts)
	assert.Empty(t, bound, "a Bot the link names no bindings for binds none")
}

// The link is the place owner's, and a daemon that links no mvmd provider has none (LINK-1).
func TestMvmdLinkRoute_LINK1_IsTheOwnersAlone(t *testing.T) {
	f := newLinkFleet(t)
	var r reports
	l := newTestLink(t, f, &r)
	_, _, _, svc := memoryOf(t)
	body, err := json.Marshal(f.link)
	require.NoError(t, err)
	send := func(h http.Handler) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(peerContext(t), http.MethodPut, v1alpha1.Prefix+v1alpha1.MvmdLinkPath, bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	admitted := func() []int { return []int{os.Geteuid()} }

	got := send(NewHandler(svc, admitted, []int{os.Geteuid() + 1}, quiet, WithMvmdLink(l)))
	assert.Equal(t, http.StatusForbidden, got.Code)
	assert.Contains(t, got.Body.String(), v1alpha1.ErrLinkForbidden)
	assert.False(t, l.Readiness().Ready, "a refused peer links nothing")

	got = send(NewHandler(svc, admitted, []int{os.Geteuid()}, quiet))
	assert.Equal(t, http.StatusNotFound, got.Code, "a daemon that links no mvmd provider")

	got = send(NewHandler(svc, admitted, []int{os.Geteuid()}, quiet, WithMvmdLink(l)))
	assert.Equal(t, http.StatusNoContent, got.Code, got.Body.String())
	assert.True(t, l.Readiness().Ready)
}

// binding is a provider whose workspaces bind what bindings holds, as the mvmd provider's do.
type binding struct {
	workspace.Provider
	mu       sync.Mutex
	bindings []workspace.SecretBinding
	hosts    []string
}

func (b *binding) BindingsOf(_ string, hosts []string) ([]string, []workspace.SecretBinding) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append(hosts, b.hosts...), b.bindings
}

// A Bot's workspace is made with its bindings, and one made before they changed keeps those it was
// made with, and its data, rather than being refused or made again (LINK-4).
func TestAccessServer_LINK4_MakesAWorkspaceWithItsBindingsAndKeepsThem(t *testing.T) {
	s, place, _, _ := socketAccess(t, v1alpha1.PlacePC, hubBot)
	s.tools = nil
	fake := workspacefake.New(workspace.Capabilities{Labels: true, GatewayHosts: true, SecretBindings: true})
	first := []workspace.SecretBinding{{Placeholder: "garam-stand-in-1", Secret: "s1"}}
	b := &binding{Provider: fake, bindings: first, hosts: []string{"api.example.com:443"}}
	s.providers["container"].Provider = b
	key := newKey(t)

	acquired(t, s, place, key)
	made, err := fake.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1)
	assert.Equal(t, first, made[0].Spec.SecretBindings)
	assert.Equal(t, []string{"api.example.com:443"}, made[0].Spec.GatewayHosts)
	require.NoError(t, fake.WriteFile(t.Context(), made[0].Name, "/workspace/notes.txt", []byte("kept")))

	b.mu.Lock()
	b.bindings = append(slices.Clone(first), workspace.SecretBinding{Placeholder: "garam-stand-in-2", Secret: "s2"})
	b.hosts = append(b.hosts, "other.example.com:443")
	b.mu.Unlock()
	acquired(t, s, place, key)
	again, err := fake.List(t.Context())
	require.NoError(t, err)
	require.Len(t, again, 1)
	assert.Equal(t, first, again[0].Spec.SecretBindings, "the bindings a Machine was made with stand")
	content, err := fake.ReadFile(t.Context(), again[0].Name, "/workspace/notes.txt")
	require.NoError(t, err)
	assert.Equal(t, "kept", string(content))
}

// A binding of an llm secret names a model API, one host and no placeholder, and a Bot binds at most
// one of each model API (LINK-6).
func TestMvmdLink_LINK6_RefusesAModelBindingOfAnotherShape(t *testing.T) {
	f := newLinkFleet(t)
	var r reports
	l := newTestLink(t, f, &r)
	model := v1alpha1.SecretBinding{Secret: "llm-1", Hosts: []string{"api.anthropic.com:443"}, Model: v1alpha1.ModelAnthropic}

	for name, bindings := range map[string][]v1alpha1.SecretBinding{
		"a placeholder":            {func() v1alpha1.SecretBinding { b := model; b.Placeholder = "p"; return b }()},
		"two hosts":                {func() v1alpha1.SecretBinding { b := model; b.Hosts = append(b.Hosts, "x.example:443"); return b }()},
		"another model API":        {func() v1alpha1.SecretBinding { b := model; b.Model = "gemini"; return b }()},
		"two of one API":           {model, func() v1alpha1.SecretBinding { b := model; b.Secret = "llm-2"; return b }()},
		"HTTP with no placeholder": {{Secret: "s", Hosts: []string{"api.example.com:443"}}},
	} {
		link := f.link
		link.Bindings = map[string][]v1alpha1.SecretBinding{"ada": bindings}
		require.ErrorIs(t, l.Link(t.Context(), link), ErrInvalidRequest, name)
	}
	link := f.link
	link.Bindings = map[string][]v1alpha1.SecretBinding{"ada": {model,
		{Secret: "llm-2", Hosts: []string{"api.openai.com:443"}, Model: v1alpha1.ModelOpenAI}}}
	require.NoError(t, l.Link(t.Context(), link), "control: one binding of each model API is taken")
}

// Each workspace made with an llm secret's binding binds it with a placeholder of its own, drawn at
// random, and the Bot's harness that speaks its model API reaches it with the placeholder its
// workspace was made with (LINK-6).
func TestMvmdLink_LINK6_DrawsAPlaceholderForEachWorkspace(t *testing.T) {
	f := newLinkFleet(t)
	var r reports
	l := newTestLink(t, f, &r)
	link := f.link
	link.Bindings = map[string][]v1alpha1.SecretBinding{"ada": {
		{Placeholder: "garam-stand-in-1", Secret: "s1", Hosts: []string{"api.example.com:443"}},
		{Secret: "llm-1", Hosts: []string{"api.anthropic.com:443"}, Model: v1alpha1.ModelAnthropic},
	}}
	require.NoError(t, l.Link(t.Context(), link))

	hosts, first := l.BindingsOf("ada", nil)
	_, second := l.BindingsOf("ada", nil)
	assert.Equal(t, []string{"api.example.com:443", "api.anthropic.com:443"}, hosts, "the gateway forwards to the model API's host")
	require.Len(t, first, 2)
	assert.Equal(t, workspace.SecretBinding{Placeholder: "garam-stand-in-1", Secret: "s1"}, first[0])
	assert.Equal(t, "llm-1", first[1].Secret)
	assert.GreaterOrEqual(t, len(first[1].Placeholder), 26, "at least 128 random bits")
	assert.NotEqual(t, first[1].Placeholder, second[1].Placeholder, "drawn for each workspace")

	ws := workspace.Workspace{Spec: workspace.Spec{SecretBindings: first}}
	secret, placeholder, ok := l.ModelOf("ada", "claude-code", ws)
	require.True(t, ok)
	assert.Equal(t, "llm-1", secret)
	assert.Equal(t, first[1].Placeholder, placeholder, "the placeholder the workspace was made with")
	_, _, ok = l.ModelOf("ada", "codex", ws)
	assert.False(t, ok, "codex speaks the OpenAI API, which ada binds no key of")
	_, _, ok = l.ModelOf("ada", "claude-code", workspace.Workspace{Spec: workspace.Spec{SecretBindings: first[:1]}})
	assert.False(t, ok, "a workspace made before the binding binds none of it")
	_, _, ok = l.ModelOf("grace", "claude-code", ws)
	assert.False(t, ok, "the binding is ada's")
}

// The LLM gateway is at a workspace's default IPv4 gateway, read from its routes as procfs writes them.
func TestDefaultGateway(t *testing.T) {
	table := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"eth0\t0000FEA9\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0\n" +
		"eth0\t00000000\t0100FEA9\t0003\t0\t0\t0\t00000000\t0\t0\t0\n"
	gateway, err := defaultGateway([]byte(table))
	require.NoError(t, err)
	assert.Equal(t, "169.254.0.1", gateway.String())

	_, err = defaultGateway([]byte("Iface\tDestination\tGateway\tFlags\neth0\t0000FEA9\t00000000\t0001\n"))
	assert.Error(t, err, "a table with no default route")
}

// modelBinding is a provider whose workspaces bind an llm secret, ada's, with a placeholder drawn
// for each workspace, as the mvmd provider's do, and whose LLM gateway is at gateway.
type modelBinding struct {
	workspace.Provider
	gateway string
}

func (m *modelBinding) BindingsOf(_ string, hosts []string) ([]string, []workspace.SecretBinding) {
	return append(hosts, "api.anthropic.com:443"), []workspace.SecretBinding{{Placeholder: rand.Text(), Secret: "llm-1"}}
}

func (m *modelBinding) ModelOf(bot, harness string, ws workspace.Workspace) (string, string, bool) {
	for _, b := range ws.Spec.SecretBindings {
		if bot == "ada" && harness == "claude-code" && b.Secret == "llm-1" {
			return b.Secret, b.Placeholder, true
		}
	}
	return "", "", false
}

func (m *modelBinding) ModelURL(_ context.Context, _ workspace.Workspace, secret string) (string, error) {
	if m.gateway == "" {
		return "", errors.New("no route")
	}
	return "http://" + m.gateway + ":8090/llm/" + secret + "/", nil
}

// A PC's Bot whose workspace binds an llm secret reaches its model at the LLM gateway with the
// placeholder its workspace was made with as its model token, and waits while the daemon cannot find
// the gateway (LINK-6, WS-1, TOK-1).
func TestAccessServer_LINK6_NamesTheModelAtTheLLMGateway(t *testing.T) {
	s, place, _, _ := socketAccess(t, v1alpha1.PlacePC, "")
	s.tools = nil
	fake := workspacefake.New(workspace.Capabilities{Labels: true, GatewayHosts: true, SecretBindings: true})
	m := &modelBinding{Provider: fake, gateway: "169.254.0.1"}
	s.providers["container"].Provider = m
	key := newKey(t)

	ws := acquired(t, s, place, key)
	assert.Equal(t, "http://169.254.0.1:8090/llm/llm-1/", ws.Model.BaseURL)
	made, err := fake.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1)
	held := made[0].Spec.SecretBindings[0].Placeholder

	acquired(t, s, place, key)
	status, body := sessionTokens(t, s, place, key)
	require.Equal(t, http.StatusOK, status, "tokens: %s", body)
	var tokens access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &tokens))
	assert.Equal(t, held, tokens.Model.Token, "the placeholder the workspace was made with, not one drawn again")
	assert.Positive(t, tokens.Model.ExpiresIn)

	m.gateway = ""
	response := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
	assert.Equal(t, http.StatusServiceUnavailable, response.Code, "no answer that would start the harness on the owner's login")
	assert.Contains(t, response.Body.String(), access.CodeWaitingForGateway)
}
