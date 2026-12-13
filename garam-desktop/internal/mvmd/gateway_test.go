package mvmd_test

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/mvmd/lib/machineapi"
	"github.com/garamsh/mvmd/lib/machineapi/machineapifake"

	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	mvmdsqlite "github.com/garamsh/garam/garam-desktop/internal/mvmd/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// setUp is a PC whose setup issued garam's caller files for a Fake of
// the Machine API: a client of the Fake as the same caller, to read what
// the gateway keeps, and the Host kept.
type setUp struct {
	fake       *machineapifake.Server
	caller     *machineapi.Client
	repository *mvmdsqlite.Repository
	host       mvmd.Host
}

// newSetUp serves a Fake and writes garam's caller key, its certificate
// and the authority the Fake's certificate is trusted by into a folder
// of the owner's, as mvmctl setup single-host does.
func newSetUp(t *testing.T) setUp {
	t.Helper()
	fake := machineapifake.Start(t, machineapifake.Options{})
	_, key, cert := fake.ClientWithPair("garam", machineapifake.CallerRole)
	dir := filepath.Join(t.TempDir(), "callers", "garam")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	host := mvmd.Host{
		State: mvmd.StateReady, MachineAPI: fake.URL, NotAfter: cert.NotAfter, At: now,
		Certificate: filepath.Join(dir, "tls.crt"), Key: filepath.Join(dir, "tls.key"), CA: filepath.Join(dir, "ca.crt"),
	}
	writePEM(t, host.Key, "PRIVATE KEY", der)
	writePEM(t, host.Certificate, "CERTIFICATE", cert.Raw)
	writePEM(t, host.CA, "CERTIFICATE", serverCertificate(t, fake.URL).Raw)
	repository := mvmdsqlite.New(openDB(t))
	require.NoError(t, repository.Put(t.Context(), host))
	return setUp{fake: fake, caller: fake.Client("garam"), repository: repository, host: host}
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

	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com", "*.githubusercontent.com"}))

	kept, err := pc.caller.Secret(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, []string{"api.github.com", "*.githubusercontent.com"}, kept.Hosts)
	assert.False(t, kept.Body, "a value goes in a request's headers only")
	assert.False(t, kept.Query, "a value goes in a request's headers only")
	held, err := gateway.Held(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"github"}, held)

	require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_other"), []string{"api.github.com:8443"}))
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

	err := gateway.Put(t.Context(), "local", secret.Value("value"), []string{"api.example.com", "192.0.2.10"})

	require.ErrorIs(t, err, mvmd.ErrSite)
	held, err := gateway.Held(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)
}

func TestGateway_AnswersWhatTheMachineAPIRefusedWithoutTheValue(t *testing.T) {
	pc := newSetUp(t)
	gateway := mvmd.NewGateway(pc.repository)

	err := gateway.Put(t.Context(), "multi-line", secret.Value("first\nsecond-line-value"), []string{"api.example.com"})

	require.ErrorIs(t, err, mvmd.ErrRefused)
	assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err))
	assert.NotContains(t, err.Error(), "second-line-value")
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
			require.NoError(t, gateway.Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"}))
			require.NoError(t, gateway.Put(t.Context(), "local", secret.Value("value"), []string{"192.0.2.10"}),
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

	err := mvmd.NewGateway(pc.repository).Put(t.Context(), "github", secret.Value("ghp_value"), []string{"api.github.com"})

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
