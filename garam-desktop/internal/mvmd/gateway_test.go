package mvmd_test

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/mvmd/lib/machineapi"
	"github.com/garamsh/mvmd/lib/machineapi/machineapifake"
	"github.com/garamsh/mvmd/lib/sealed"

	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	mvmdsqlite "github.com/garamsh/garam/garam-desktop/internal/mvmd/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// setUp is a PC whose setup issued garam's caller files for a Fake of
// the Machine API: a client of the Fake as the same caller, to read what
// the gateway keeps, the Host kept, and the private half of the gateway
// key the setup gave garam, which the Fake lists.
type setUp struct {
	fake       *machineapifake.Server
	caller     *machineapi.Client
	repository *mvmdsqlite.Repository
	host       mvmd.Host
	gatewayKey *ecdh.PrivateKey
	key        *ecdsa.PrivateKey
	cert       *x509.Certificate
}

// newSetUp serves a Fake and writes garam's caller key, its certificate,
// the authority the Fake's certificate is trusted by and the public half
// of the gateway key into a folder of the owner's, as mvmctl setup
// single-host does.
func newSetUp(t *testing.T) setUp {
	t.Helper()
	gatewayKey := newGatewayKey(t)
	fake := machineapifake.Start(t, machineapifake.Options{
		GatewayKeys: []machineapi.GatewayKey{machineapi.NewGatewayKey(gatewayKey.PublicKey().Bytes())},
	})
	_, key, cert := fake.ClientWithPair("garam", machineapifake.CallerRole)
	dir := filepath.Join(t.TempDir(), "callers", "garam")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	host := mvmd.Host{
		State: mvmd.StateReady, MachineAPI: fake.URL, NotAfter: cert.NotAfter, At: now,
		Certificate: filepath.Join(dir, "tls.crt"), Key: filepath.Join(dir, "tls.key"), CA: filepath.Join(dir, "ca.crt"),
		GatewayKey: filepath.Join(dir, "gateway-key.pem"),
	}
	writePEM(t, host.Key, "PRIVATE KEY", der)
	writePEM(t, host.Certificate, "CERTIFICATE", cert.Raw)
	writePEM(t, host.CA, "CERTIFICATE", serverCertificate(t, fake.URL).Raw)
	writeGatewayKey(t, host.GatewayKey, gatewayKey)
	repository := mvmdsqlite.New(openDB(t))
	require.NoError(t, repository.Put(t.Context(), host))
	return setUp{fake: fake, caller: fake.Client("garam"), repository: repository, host: host, gatewayKey: gatewayKey, key: key, cert: cert}
}

func newGatewayKey(t *testing.T) *ecdh.PrivateKey {
	t.Helper()
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	return k
}

// writeGatewayKey writes the public half of k as the setup writes
// gateway-key.pem: a PUBLIC KEY block of PKIX.
func writeGatewayKey(t *testing.T, path string, k *ecdh.PrivateKey) {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(k.PublicKey())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o644)) //nolint:gosec // a public key, as the setup writes it
}

// wire stands between the gateway and the Fake and keeps each body the
// gateway sends to put a secret. With release set, it answers that spec
// release and takes a put itself, as a Machine API of that release
// would, without the Fake's checks of a later one.
type wire struct {
	mu      sync.Mutex
	puts    [][]byte
	release uint32
}

func (w *wire) bodies() [][]byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.puts)
}

// newWire serves w in front of pc's Fake and points the Host kept at it.
func newWire(t *testing.T, pc *setUp, release uint32) *wire {
	t.Helper()
	w := &wire{release: release}
	upstream := pc.fake.HTTPClient(pc.key, pc.cert)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(rw, err.Error(), http.StatusBadRequest)
			return
		}
		secretPut := r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, machineapi.PathPrefix+"secrets/")
		if secretPut {
			w.mu.Lock()
			w.puts = append(w.puts, body)
			w.mu.Unlock()
		}
		if w.release != 0 {
			switch {
			case r.URL.Path == machineapi.PathPrefix+"info":
				writeJSON(rw, http.StatusOK, machineapi.Info{Version: machineapi.Version, SpecRelease: w.release})
				return
			case secretPut:
				var put machineapi.SecretRequest
				if err := json.Unmarshal(body, &put); err != nil {
					http.Error(rw, err.Error(), http.StatusBadRequest)
					return
				}
				writeJSON(rw, http.StatusCreated, put.Answer(path.Base(r.URL.Path)))
				return
			}
		}
		out, err := http.NewRequestWithContext(r.Context(), r.Method, pc.fake.URL+r.URL.RequestURI(), bytes.NewReader(body))
		if err != nil {
			http.Error(rw, err.Error(), http.StatusBadGateway)
			return
		}
		out.Header = r.Header.Clone()
		answer, err := upstream.Do(out)
		if err != nil {
			http.Error(rw, err.Error(), http.StatusBadGateway)
			return
		}
		defer func() { _ = answer.Body.Close() }()
		maps.Copy(rw.Header(), answer.Header)
		rw.WriteHeader(answer.StatusCode)
		_, _ = io.Copy(rw, answer.Body)
	}))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAnyClientCert}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pc.host.MachineAPI = srv.URL
	writePEM(t, pc.host.CA, "CERTIFICATE", srv.Certificate().Raw)
	require.NoError(t, pc.repository.Put(t.Context(), pc.host))
	return w
}

func writeJSON(rw http.ResponseWriter, status int, v any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(v)
}

// opened is the value put sealed in body, opened with k for the
// caller's secret name as the gateway opens it.
func opened(t *testing.T, k *ecdh.PrivateKey, name string, body []byte) string {
	t.Helper()
	var put machineapi.SecretRequest
	require.NoError(t, json.Unmarshal(body, &put))
	info, err := put.Fields("garam", name).Info(sealed.ValueLabel)
	require.NoError(t, err)
	value, err := sealed.Open(k, info, put.Sealed)
	require.NoError(t, err)
	return string(value)
}

func writePEM(t *testing.T, path, kind string, der []byte) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}), 0o600))
}

// serverCertificate is the certificate the server at base presents,
// which a test trusts as the setup's authority.
func serverCertificate(t *testing.T, base string) *x509.Certificate {
	t.Helper()
	u, err := url.Parse(base)
	require.NoError(t, err)
	conn, err := tls.Dial("tcp", u.Host, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // reads the test server's own certificate
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	return conn.ConnectionState().PeerCertificates[0]
}

func TestGateway_KeepsAnHTTPSecretAmongTheCallersSecrets(t *testing.T) {
	pc := newSetUp(t)
	gateway := mvmd.NewGateway(pc.repository)

	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com", "*.githubusercontent.com"}, nil))

	kept, err := pc.caller.Secret(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, []string{"api.github.com", "*.githubusercontent.com"}, kept.Hosts)
	assert.False(t, kept.Body, "a value goes in a request's headers only")
	assert.False(t, kept.Query, "a value goes in a request's headers only")
	held, err := gateway.Held(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"github"}, held)

	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_other"), []string{"api.github.com:8443"}, nil))
	kept, err = pc.caller.Secret(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, []string{"api.github.com:8443"}, kept.Hosts, "a put replaces the sites the gateway held")

	require.NoError(t, gateway.Delete(t.Context(), "github"))
	held, err = gateway.Held(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)
	require.NoError(t, gateway.Delete(t.Context(), "github"), "a secret the gateway does not hold is forgotten already")
}

func TestGateway_RefusesASiteThatIsAnAddressAndPutsNothing(t *testing.T) {
	pc := newSetUp(t)
	gateway := mvmd.NewGateway(pc.repository)

	err := gateway.Put(t.Context(), "local", secret.Value("value"), []string{"api.example.com", "192.0.2.10"}, nil)

	require.ErrorIs(t, err, mvmd.ErrSite)
	held, err := gateway.Held(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)
}

func TestGateway_AnswersWhatTheMachineAPIRefusedWithoutTheValue(t *testing.T) {
	pc := newSetUp(t)
	gateway := mvmd.NewGateway(pc.repository)

	long := strings.Repeat("v", machineapi.MaxSecretBytes) + "-past-the-limit"
	err := gateway.Put(t.Context(), "long", secret.Value(long), []string{"api.example.com"}, nil)

	require.ErrorIs(t, err, mvmd.ErrRefused)
	assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err))
	assert.NotContains(t, err.Error(), "past-the-limit")
}

func TestGateway_KeepsNothingOnAPCNotSetUp(t *testing.T) {
	for _, state := range []mvmd.State{mvmd.StateUnasked, mvmd.StateRefused, mvmd.StateNoKVM} {
		t.Run(string(state), func(t *testing.T) {
			pc := newSetUp(t)
			host := pc.host
			host.State = state
			require.NoError(t, pc.repository.Put(t.Context(), host))
			gateway := mvmd.NewGateway(pc.repository)

			ready, err := gateway.Ready(t.Context())
			require.NoError(t, err)
			assert.False(t, ready)
			require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil))
			require.NoError(t, gateway.Put(t.Context(), "local", secret.Value("value"), []string{"192.0.2.10"}, nil),
				"a site mvmd does not take is no refusal on a PC that does not run mvmd")
			require.NoError(t, gateway.Delete(t.Context(), "github"))
			held, err := gateway.Held(t.Context())
			require.NoError(t, err)
			assert.Empty(t, held)

			there, err := pc.caller.Secrets(t.Context())
			require.NoError(t, err)
			assert.Empty(t, there)
		})
	}
}

func TestGateway_AnswersAMachineAPIThatDoesNotAnswer(t *testing.T) {
	pc := newSetUp(t)
	host := pc.host
	host.MachineAPI = "https://127.0.0.1:1"
	require.NoError(t, pc.repository.Put(t.Context(), host))

	_, err := mvmd.NewGateway(pc.repository).Held(t.Context())

	require.ErrorIs(t, err, mvmd.ErrUnreachable)
}

func TestGateway_AnswersCallerFilesThatAreGone(t *testing.T) {
	pc := newSetUp(t)
	require.NoError(t, os.Remove(pc.host.Key))

	err := mvmd.NewGateway(pc.repository).Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil)

	require.ErrorIs(t, err, mvmd.ErrCredential)
}

func TestRenew_RenewsADueCertificateForANewKeyAndKeepsItsEnd(t *testing.T) {
	pc := newSetUp(t)
	oldKey, err := os.ReadFile(pc.host.Key)
	require.NoError(t, err)
	service := mvmd.NewService(pc.repository, &runner{}, "/nonexistent/mvmctl", "alice", time.Now)

	host, err := service.Renew(t.Context())

	require.NoError(t, err)
	assert.True(t, host.NotAfter.After(pc.host.NotAfter), "the renewed certificate ends later")
	kept, err := pc.repository.Get(t.Context())
	require.NoError(t, err)
	assert.Equal(t, host.NotAfter, kept.NotAfter)
	newKey, err := os.ReadFile(pc.host.Key)
	require.NoError(t, err)
	assert.NotEqual(t, oldKey, newKey, "a renewal is for a new key")
	info, err := os.Stat(pc.host.Key)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	pair, err := tls.LoadX509KeyPair(pc.host.Certificate, pc.host.Key)
	require.NoError(t, err, "the key and the certificate kept are one pair")
	assert.Equal(t, host.NotAfter, pair.Leaf.NotAfter)
	_, err = mvmd.NewGateway(pc.repository).Held(t.Context())
	require.NoError(t, err, "the renewed pair reaches the Machine API")
}

func TestRenew_LeavesACertificateNotDue(t *testing.T) {
	pc := newSetUp(t)
	oldKey, err := os.ReadFile(pc.host.Key)
	require.NoError(t, err)
	early := func() time.Time { return pc.host.NotAfter.Add(-31 * 24 * time.Hour) }
	service := mvmd.NewService(pc.repository, &runner{}, "/nonexistent/mvmctl", "alice", early)

	host, err := service.Renew(t.Context())

	require.NoError(t, err)
	assert.Equal(t, pc.host.NotAfter, host.NotAfter)
	newKey, err := os.ReadFile(pc.host.Key)
	require.NoError(t, err)
	assert.Equal(t, oldKey, newKey)
}

func TestGateway_SealsAValueToTheGatewayKeyAndSendsNoPlaintext(t *testing.T) {
	pc := newSetUp(t)
	w := newWire(t, &pc, 0)
	gateway := mvmd.NewGateway(pc.repository)

	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_sealed_value"), []string{"api.github.com"}, nil))

	kept, err := pc.caller.Secret(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, sealed.KeyID(pc.gatewayKey.PublicKey().Bytes()), kept.KeyID, "the value is sealed to the gateway key the setup gave garam")
	puts := w.bodies()
	require.Len(t, puts, 1)
	assert.NotContains(t, string(puts[0]), "ghp_sealed_value", "no plaintext goes to the Machine API")
	assert.NotContains(t, string(puts[0]), `"value"`)
	assert.Equal(t, "ghp_sealed_value", opened(t, pc.gatewayKey, "github", puts[0]),
		"the gateway opens the value for the caller's secret and its sites")
}

func TestGateway_PutsAValueInPlaintextToAMachineAPIBeforeSealedValues(t *testing.T) {
	pc := newSetUp(t)
	w := newWire(t, &pc, 6)
	gateway := mvmd.NewGateway(pc.repository)

	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil))

	puts := w.bodies()
	require.Len(t, puts, 1)
	var put machineapi.SecretRequest
	require.NoError(t, json.Unmarshal(puts[0], &put))
	assert.Equal(t, "ghp_value", put.Value, "release 6 takes a value in plaintext over the caller's mutual TLS")
	assert.Empty(t, put.Sealed)
}

func TestGateway_RefusesToSealWithNoGatewayKeyFromTheSetup(t *testing.T) {
	pc := newSetUp(t)
	w := newWire(t, &pc, 0)
	given := pc.host.GatewayKey
	pc.host.GatewayKey = ""
	require.NoError(t, pc.repository.Put(t.Context(), pc.host))

	err := mvmd.NewGateway(pc.repository).Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil)

	require.ErrorIs(t, err, mvmd.ErrGatewayKey)
	assert.Equal(t, errorx.KindFailedPrecondition, errorx.KindOf(err))
	assert.Contains(t, err.Error(), "gave garam no gateway key", "the owner learns the setup is to run again")
	assert.Empty(t, w.bodies(), "nothing is put")

	pc.host.GatewayKey = given
	require.NoError(t, pc.repository.Put(t.Context(), pc.host))
	require.NoError(t, mvmd.NewGateway(pc.repository).Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil),
		"the same put is taken with the key the setup gave")
}

func TestGateway_RefusesAGatewayKeyTheMachineAPIDoesNotListAsTheSetupGaveIt(t *testing.T) {
	for name, listed := range map[string]func(pc setUp) []machineapi.GatewayKey{
		"not listed": func(setUp) []machineapi.GatewayKey {
			return []machineapi.GatewayKey{machineapi.NewGatewayKey(newGatewayKey(t).PublicKey().Bytes())}
		},
		"listed with other bytes": func(pc setUp) []machineapi.GatewayKey {
			k := machineapi.NewGatewayKey(pc.gatewayKey.PublicKey().Bytes())
			k.PublicKey = newGatewayKey(t).PublicKey().Bytes()
			return []machineapi.GatewayKey{k}
		},
		"listed of another algorithm": func(pc setUp) []machineapi.GatewayKey {
			k := machineapi.NewGatewayKey(pc.gatewayKey.PublicKey().Bytes())
			k.Algorithm = "another"
			return []machineapi.GatewayKey{k}
		},
	} {
		t.Run(name, func(t *testing.T) {
			pc := newSetUp(t)
			w := newWire(t, &pc, 0)
			pc.fake.SetGatewayKeys(listed(pc))

			err := mvmd.NewGateway(pc.repository).Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil)

			require.ErrorIs(t, err, mvmd.ErrGatewayKey)
			assert.Contains(t, err.Error(), sealed.KeyID(pc.gatewayKey.PublicKey().Bytes()), "the refusal names the key the setup gave")
			assert.Empty(t, w.bodies(), "nothing is put")

			pc.fake.SetGatewayKeys([]machineapi.GatewayKey{machineapi.NewGatewayKey(pc.gatewayKey.PublicKey().Bytes())})
			require.NoError(t, mvmd.NewGateway(pc.repository).Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil),
				"the same put is taken once the Machine API lists the key as the setup gave it")
		})
	}
}

func TestGateway_RefusesAGatewayKeyFileThatHoldsNoX25519Key(t *testing.T) {
	pc := newSetUp(t)
	writePEM(t, pc.host.GatewayKey, "CERTIFICATE", pc.cert.Raw)

	err := mvmd.NewGateway(pc.repository).Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil)

	require.ErrorIs(t, err, mvmd.ErrGatewayKey)
	held, err := mvmd.NewGateway(pc.repository).Held(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)

	writeGatewayKey(t, pc.host.GatewayKey, pc.gatewayKey)
	require.NoError(t, mvmd.NewGateway(pc.repository).Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil),
		"the same put is taken once the file holds the key")
}

func TestGateway_SealsToTheNewKeyOnceTheSetupRotatesIt(t *testing.T) {
	pc := newSetUp(t)
	w := newWire(t, &pc, 0)
	gateway := mvmd.NewGateway(pc.repository)
	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil))

	rotated := newGatewayKey(t)
	pc.fake.SetGatewayKeys([]machineapi.GatewayKey{machineapi.NewGatewayKey(rotated.PublicKey().Bytes())})
	err := gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil)
	require.ErrorIs(t, err, mvmd.ErrGatewayKey, "a key the setup did not give garam is not sealed to")
	writeGatewayKey(t, pc.host.GatewayKey, rotated)
	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil))

	kept, err := pc.caller.Secret(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, sealed.KeyID(rotated.PublicKey().Bytes()), kept.KeyID)
	puts := w.bodies()
	require.Len(t, puts, 2)
	assert.Equal(t, "ghp_value", opened(t, rotated, "github", puts[1]))
}

// A model key is an llm secret with its LLM settings, its models
// sorted as the seal binds them and its limits where it has one, sealed
// as any value is (mvmd ADR 0111).
func TestGateway_PutsAModelKeyAsAnLLMSecret(t *testing.T) {
	pc := newSetUp(t)
	w := newWire(t, &pc, 0)
	gateway := mvmd.NewGateway(pc.repository)
	llm := &secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-sonnet-5-5", "claude-opus-5-5"},
		Limits: secret.Limits{RequestsPerMinute: 30}}

	require.NoError(t, gateway.Put(t.Context(), "claude-ann", secret.Value("sk-ant-value"), []string{"api.anthropic.com"}, llm))

	kept, err := pc.caller.Secret(t.Context(), "claude-ann")
	require.NoError(t, err)
	assert.Equal(t, machineapi.ProviderLLM, kept.Provider)
	require.NotNil(t, kept.LLM)
	assert.Equal(t, machineapi.LLM{Provider: machineapi.LLMAnthropic, AllowedModels: []string{"claude-opus-5-5", "claude-sonnet-5-5"},
		Limits: &machineapi.LLMLimits{RequestsPerMinute: 30}}, *kept.LLM)
	puts := w.bodies()
	require.Len(t, puts, 1)
	assert.NotContains(t, string(puts[0]), "sk-ant-value")
	assert.Equal(t, "sk-ant-value", opened(t, pc.gatewayKey, "claude-ann", puts[0]), "sealed with its LLM settings bound")
}

// A Machine API before release 12 takes no llm secret, so a model key
// is refused before anything is sent.
func TestGateway_RefusesAModelKeyToAMachineAPIBeforeRelease12(t *testing.T) {
	pc := newSetUp(t)
	w := newWire(t, &pc, 11)
	gateway := mvmd.NewGateway(pc.repository)

	err := gateway.Put(t.Context(), "claude-ann", secret.Value("sk-ant-value"), []string{"api.anthropic.com"},
		&secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-opus-5-5"}})

	require.ErrorIs(t, err, mvmd.ErrRelease)
	assert.ErrorContains(t, err, "12")
	assert.Empty(t, w.bodies())
	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}, nil),
		"control: an HTTP secret is still taken")
}
