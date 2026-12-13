package naruworkspace_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/mvmd/lib/machineapi"
	"github.com/garamsh/mvmd/lib/machineapi/machineapifake"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
)

func workspaceSpec() v1alpha1.Spec {
	return v1alpha1.Spec{
		Image:     image,
		Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30},
		Env:       map[string]string{"GREETING": "hello"},
		Ports:     []uint16{7},
	}
}

// waitPhase waits for Get to answer phase.
func waitPhase(t *testing.T, p v1alpha1.Provider, name v1alpha1.Name, phase v1alpha1.Phase) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		ws, err := p.Get(t.Context(), name)
		require.NoError(c, err)
		assert.Equal(c, phase, ws.Status.Phase)
	}, 10*time.Second, 10*time.Millisecond)
}

func TestEstablish_RegistersOnceWithTheTokenAndKeepsThePair(t *testing.T) {
	f := newFleet(t)
	store := &memoryStore{}
	run(t, f.config(store, nil))

	require.NotEmpty(t, store.saves)
	first := store.saves[0]
	assert.NotEmpty(t, first.Attempted, "the attempt is recorded before the token is sent")
	assert.Empty(t, first.Certificate, "no certificate is held while the token is out")
	kept := store.stored()
	require.NotNil(t, kept.Key)
	cert, err := x509.ParseCertificate(kept.Certificate)
	require.NoError(t, err)
	assert.Equal(t, callerName, cert.Subject.CommonName, "the token names the caller")
	assert.True(t, cert.PublicKey.(*ecdsa.PublicKey).Equal(&kept.Key.PublicKey), "the certificate is of the key made here")
	assert.Same(t, first.Key, kept.Key, "the key recorded with the attempt is the one registered")
	assert.Empty(t, kept.Attempted)
}

func TestEstablish_LoadsTheStoredPairWithoutReadingTheToken(t *testing.T) {
	f := newFleet(t)
	store := &memoryStore{}
	run(t, f.config(store, nil))

	cfg := f.config(store, nil)
	require.NoError(t, os.Remove(cfg.TokenFile))
	p, err := naruworkspace.New(cfg)
	require.NoError(t, err)
	require.NoError(t, p.Establish(t.Context()), "a stored pair needs no token")
	_, err = p.List(t.Context())
	require.NoError(t, err)
}

func TestEstablish_NeverPresentsATokenTwice(t *testing.T) {
	f := newFleet(t)
	store := &memoryStore{}
	cfg := f.config(store, nil)
	p, err := naruworkspace.New(cfg)
	require.NoError(t, err)
	f.gate.close()
	require.Error(t, p.Establish(t.Context()), "orch is out of reach, so the registration has no answer")
	require.NotEmpty(t, store.stored().Attempted)
	f.gate.open()

	p, err = naruworkspace.New(cfg)
	require.NoError(t, err)
	err = p.Establish(t.Context())
	require.ErrorContains(t, err, "presented already", "the same token after a lost answer")

	// control: a new token registers
	fresh := f.config(store, nil)
	p, err = naruworkspace.New(fresh)
	require.NoError(t, err)
	require.NoError(t, p.Establish(t.Context()))
	assert.NotEmpty(t, store.stored().Certificate)
}

func TestGet_AnswersFromTheRecordWithoutReachingOrch(t *testing.T) {
	f := newFleet(t)
	p := run(t, f.config(&memoryStore{}, nil))
	_, _, err := p.Create(t.Context(), "reads", workspaceSpec())
	require.NoError(t, err)
	waitPhase(t, p, "reads", v1alpha1.PhaseRunning)

	f.gate.close()
	defer f.gate.open()
	ws, err := p.Get(t.Context(), "reads")
	require.NoError(t, err, "Get calls nothing")
	assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase)
	assert.Equal(t, map[string]string{"GREETING": v1alpha1.Redacted}, ws.Spec.Env)
	list, err := p.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, list, 1)
	// control: a call that reaches orch fails while the gate is closed
	_, err = p.Start(t.Context(), "reads")
	require.Error(t, err)
}

func TestRun_FollowsStatusFromTheEventLog(t *testing.T) {
	f := newFleet(t)
	p := run(t, f.config(&memoryStore{}, nil))
	_, _, err := p.Create(t.Context(), "followed", workspaceSpec())
	require.NoError(t, err)
	waitPhase(t, p, "followed", v1alpha1.PhaseRunning)

	// Another client of the same caller stops it: only the event log tells the provider.
	other := f.server.Client(callerName)
	_, err = other.StopMachine(t.Context(), "followed", machineapi.StopRequest{})
	require.NoError(t, err)
	waitPhase(t, p, "followed", v1alpha1.PhaseStopped)

	// A cursor the log no longer holds is answered by listing again: the provider is cut off while
	// the Machine starts and the log drops those events.
	f.gate.close()
	_, err = other.StartMachine(t.Context(), "followed")
	require.NoError(t, err)
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		m, err := other.Machine(t.Context(), "followed")
		require.NoError(c, err)
		assert.Equal(c, machineapi.PhaseRunning, m.Status.Phase)
	}, 10*time.Second, 10*time.Millisecond)
	f.server.ExpireLog(callerName)
	f.gate.open()
	waitPhase(t, p, "followed", v1alpha1.PhaseRunning)

	require.NoError(t, other.DeleteMachine(t.Context(), "followed"))
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		_, err := p.Get(t.Context(), "followed")
		assert.ErrorIs(c, err, v1alpha1.ErrNotFound)
	}, 10*time.Second, 10*time.Millisecond)
}

func TestEstablish_RebuildsTheRecordFromTheMachines(t *testing.T) {
	f := newFleet(t)
	store := &memoryStore{}
	first := run(t, f.config(store, nil))
	spec := workspaceSpec()
	_, _, err := first.Create(t.Context(), "kept", spec)
	require.NoError(t, err)
	waitPhase(t, first, "kept", v1alpha1.PhaseRunning)

	second, err := naruworkspace.New(f.config(store, nil))
	require.NoError(t, err)
	require.NoError(t, second.Establish(t.Context()))
	ws, err := second.Get(t.Context(), "kept")
	require.NoError(t, err)
	want := spec
	want.Env = map[string]string{"GREETING": v1alpha1.Redacted}
	assert.True(t, v1alpha1.SameSpec(want, ws.Spec), "the spec as created, its env redacted: %+v", ws.Spec)
	assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase)
}

func TestRun_RenewsAPairInItsLastThirtyDays(t *testing.T) {
	f := newFleet(t)
	_, key, cert := f.server.ClientWithPair(callerName, machineapifake.CallerRole)
	store := &memoryStore{cred: naruworkspace.Credential{Key: key, Certificate: cert.Raw}}
	var warnings warnings
	p := run(t, f.config(store, warnings.add))

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.NotEqual(c, cert.Raw, store.stored().Certificate)
	}, 10*time.Second, 10*time.Millisecond)
	renewed := store.stored()
	assert.False(t, renewed.Key.Equal(key), "the renewal is for a new key")
	next, err := x509.ParseCertificate(renewed.Certificate)
	require.NoError(t, err)
	assert.Equal(t, callerName, next.Subject.CommonName)
	_, _, err = p.Create(t.Context(), "after-renewal", workspaceSpec())
	require.NoError(t, err, "the renewed pair is presented")
	assert.Empty(t, warnings.all())
}

func TestRun_WarnsWhenThePairRenewsNoMore(t *testing.T) {
	f := newFleet(t)
	caller, key, cert := f.server.ClientWithPair(callerName, machineapifake.CallerRole)
	// The pair renews once, here: the provider's renewal then answers as after a lost answer.
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, other)
	require.NoError(t, err)
	_, err = caller.Renew(t.Context(), key, cert, csr)
	require.NoError(t, err)

	store := &memoryStore{cred: naruworkspace.Credential{Key: key, Certificate: cert.Raw}}
	var warnings warnings
	run(t, f.config(store, warnings.add))
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.Len(c, warnings.all(), 1)
	}, 10*time.Second, 10*time.Millisecond)
	assert.Contains(t, warnings.all()[0], "renews no more")
	assert.Equal(t, cert.Raw, store.stored().Certificate, "the pair stays until it expires")
}

func TestNew_RefusesAnIncompleteConfiguration(t *testing.T) {
	f := newFleet(t)
	complete := f.config(&memoryStore{}, nil)
	_, err := naruworkspace.New(complete)
	require.NoError(t, err, "control: the complete configuration")
	for name, breakIt := range map[string]func(*naruworkspace.Config){
		"no URL":           func(c *naruworkspace.Config) { c.URL = "" },
		"an http URL":      func(c *naruworkspace.Config) { c.URL = "http://" + f.gate.addr },
		"no roots":         func(c *naruworkspace.Config) { c.Roots = nil },
		"no token file":    func(c *naruworkspace.Config) { c.TokenFile = "" },
		"no store":         func(c *naruworkspace.Config) { c.Store = nil },
		"no proxy address": func(c *naruworkspace.Config) { c.ProxyAddress = "" },
		"no root disk":     func(c *naruworkspace.Config) { c.RootDiskBytes = 0 },
		"no warning hook":  func(c *naruworkspace.Config) { c.Warn = nil },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := complete
			breakIt(&cfg)
			_, err := naruworkspace.New(cfg)
			require.Error(t, err)
		})
	}
}

func TestDial_SendsTheServiceNameOfThePort(t *testing.T) {
	f := newFleet(t)
	p := run(t, f.config(&memoryStore{}, nil))
	spec := workspaceSpec()
	spec.Ports = []uint16{7, 8}
	_, _, err := p.Create(t.Context(), "dialled", spec)
	require.NoError(t, err)
	waitPhase(t, p, "dialled", v1alpha1.PhaseRunning)
	m, err := f.server.Client(callerName).Machine(t.Context(), "dialled")
	require.NoError(t, err)

	for _, port := range []uint16{7, 8} {
		conn, err := p.Dial(t.Context(), "dialled", port)
		require.NoError(t, err)
		tlsConn, ok := conn.(*tls.Conn)
		require.True(t, ok, "Dial answers the TLS connection to mvm-proxy")
		want := fmt.Sprintf("m-p%d--%s.%s", port, m.ID, zone)
		if port == spec.Ports[0] {
			want = fmt.Sprintf("m-%s.%s", m.ID, zone)
		}
		assert.Equal(t, want, tlsConn.ConnectionState().ServerName)
		_ = conn.Close()
	}
}

// A single host's proxy routes a Machine's services to its caller alone, so Dial presents the
// caller's certificate there (garamsh/garam#2813, mvmd ADR 0108), and a connection without it reaches
// nothing.
func TestDial_ReachesASingleHostsProxyWithTheCallersCertificate(t *testing.T) {
	f := newFleet(t)
	f.singleHost()
	p := run(t, f.config(&memoryStore{}, nil))
	_, _, err := p.Create(t.Context(), "single", workspaceSpec())
	require.NoError(t, err)
	waitPhase(t, p, "single", v1alpha1.PhaseRunning)

	conn, err := p.Dial(t.Context(), "single", workspaceSpec().Ports[0])
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	assertEchoes(t, conn)

	m, err := f.server.Client(callerName).Machine(t.Context(), "single")
	require.NoError(t, err)
	anonymous, err := tls.Dial("tcp", f.proxy.addr, &tls.Config{
		ServerName: fmt.Sprintf("m-%s.%s", m.ID, zone), RootCAs: f.proxy.roots, MinVersion: tls.VersionTLS12,
	})
	if err == nil {
		defer func() { _ = anonymous.Close() }()
		_, _ = anonymous.Write([]byte("x"))
		_ = anonymous.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, err = anonymous.Read(make([]byte, 1))
	}
	assert.Error(t, err, "control: the single host's proxy echoes nothing to a client without the caller's certificate")
}

// assertEchoes writes to conn and reads the same back, as the conformance image's port answers.
func assertEchoes(t *testing.T, conn net.Conn) {
	t.Helper()
	_, err := conn.Write([]byte("ping"))
	require.NoError(t, err)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	got := make([]byte, 4)
	_, err = io.ReadFull(conn, got)
	require.NoError(t, err)
	assert.Equal(t, "ping", string(got))
}

type warnings struct {
	mu   sync.Mutex
	list []string
}

func (w *warnings) add(msg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.list = append(w.list, msg)
}

func (w *warnings) all() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return append([]string(nil), w.list...)
}

func TestReadFileBounded_ServesOnlyWhereThePlaceStatesNoLinkIsFollowed(t *testing.T) {
	f := newFleet(t)
	off := run(t, f.config(&memoryStore{}, nil))
	_, _, err := off.Create(t.Context(), "ws", v1alpha1.Spec{Image: image, Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30}})
	require.NoError(t, err)

	caps, err := off.Capabilities(t.Context())
	require.NoError(t, err)
	assert.False(t, caps.BoundedRead, "the default: the Machine API's read follows links")
	_, err = off.ReadFileBounded(t.Context(), "ws", v1alpha1.DataPath+"/a", 10)
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)
}

func TestReadFileBounded_ClosesTheResponseAtTheBound(t *testing.T) {
	ended := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") == v1alpha1.DataPath+"/small" {
			_, _ = w.Write([]byte("abc"))
			return
		}
		// A file that never ends: only the client's close stops the handler.
		defer close(ended)
		chunk := make([]byte, 4096)
		for r.Context().Err() == nil {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	p, err := naruworkspace.New(naruworkspace.Config{
		URL: srv.URL, Roots: roots, TokenFile: "token", Store: &memoryStore{}, ProxyAddress: "proxy.example:443",
		RootDiskBytes: 1 << 30, BoundedRead: true, Warn: func(string) {}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)

	got, err := p.ReadFileBounded(t.Context(), "ws", v1alpha1.DataPath+"/small", 3)
	require.NoError(t, err, "control: a file of exactly the bound is read whole")
	assert.Equal(t, "abc", string(got))

	got, err = p.ReadFileBounded(t.Context(), "ws", v1alpha1.DataPath+"/endless", 10)
	assert.ErrorIs(t, err, v1alpha1.ErrFileTooLarge)
	assert.Empty(t, got)
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the server was still sending after the read passed its bound")
	}
}

// TestCreate_BindsOnlyASecretTheCallerHolds holds GATE-2 over naru: a binding to a secret the
// caller does not hold is ErrInvalid, and once it holds it the Machine binds it and a read answers
// the binding as written.
func TestCreate_BindsOnlyASecretTheCallerHolds(t *testing.T) {
	f := newFleet(t)
	p := run(t, f.config(&memoryStore{}, nil))
	caps, err := p.Capabilities(t.Context())
	require.NoError(t, err)
	assert.True(t, caps.SecretBindings)
	spec := workspaceSpec()
	spec.GatewayHosts = []string{"api.github.com:443"}
	spec.SecretBindings = []v1alpha1.SecretBinding{{Placeholder: "garam-stand-in-0123456789abcdef", Secret: "s-github"}}

	_, _, err = p.Create(t.Context(), "bound", spec)
	require.ErrorIs(t, err, v1alpha1.ErrInvalid, "the caller holds no secret s-github")

	_, _, err = f.server.Client(callerName).PutSecret(t.Context(), "s-github",
		machineapi.SecretRequest{Value: "the value", Hosts: []string{"api.github.com"}})
	require.NoError(t, err)
	_, created, err := p.Create(t.Context(), "bound", spec)
	require.NoError(t, err)
	assert.True(t, created)
	ws, err := p.Get(t.Context(), "bound")
	require.NoError(t, err)
	assert.Equal(t, spec.SecretBindings, ws.Spec.SecretBindings)
	m, err := f.server.Client(callerName).Machine(t.Context(), "bound")
	require.NoError(t, err)
	assert.Equal(t, []machineapi.SecretBinding{{Placeholder: "garam-stand-in-0123456789abcdef", Secret: "s-github"}}, m.Spec.SecretBindings)
}

// A certificate the desktop hub holds is handed to the provider, which registers and keeps nothing
// and answers ErrNoCredential until it has one (garamsh/garam#2485, decision (a)).
func TestExternal_ServesOnlyWithTheHandedPair(t *testing.T) {
	f := newFleet(t)
	cfg := f.config(nil, nil)
	cfg.TokenFile, cfg.External = "", true
	p, err := naruworkspace.New(cfg)
	require.NoError(t, err)
	require.ErrorIs(t, p.Establish(t.Context()), naruworkspace.ErrNoCredential, "no pair is handed yet")

	_, key, cert := f.server.ClientWithPair(callerName, machineapifake.CallerRole)
	_, otherKey, _ := f.server.ClientWithPair(callerName, machineapifake.CallerRole)
	require.Error(t, p.SetCredential(naruworkspace.Credential{Key: otherKey, Certificate: cert.Raw}),
		"a key that is not the certificate's is refused")
	require.ErrorIs(t, p.Establish(t.Context()), naruworkspace.ErrNoCredential, "a refused pair is not taken")

	require.NoError(t, p.SetCredential(naruworkspace.Credential{Key: key, Certificate: cert.Raw}))
	require.NoError(t, p.Establish(t.Context()))
	_, _, err = p.Create(t.Context(), "handed", workspaceSpec())
	require.NoError(t, err, "the handed pair calls the Machine API")
}

func TestExternal_TakesNoTokenFileAndNoStore(t *testing.T) {
	f := newFleet(t)
	cfg := f.config(&memoryStore{}, nil)
	cfg.External = true
	_, err := naruworkspace.New(cfg)
	require.Error(t, err)

	own, err := naruworkspace.New(f.config(&memoryStore{}, nil))
	require.NoError(t, err)
	_, key, cert := f.server.ClientWithPair(callerName, machineapifake.CallerRole)
	require.ErrorIs(t, own.SetCredential(naruworkspace.Credential{Key: key, Certificate: cert.Raw}), naruworkspace.ErrNotExternal)
}
