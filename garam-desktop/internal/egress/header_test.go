//go:build linux

// These tests run sluice in a network of its own, which Linux has.

package egress_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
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

// echoSite resolves to an address of the range a VPN answers with,
// which the gateway reaches for any name, and which is this test's own.
const echoSite, echoAddress = "vpn.echo.example", "198.18.0.5"

// The gateway puts in both what this release seals and what one before
// it sealed, which says nothing of where it is put in: a gateway in
// garam's Linux may be of a later release than an app that was rolled
// back.
func TestSluice_PutsInWhatThisReleaseAndTheOneBeforeItSeal(t *testing.T) {
	program, here := inOwnNetwork(t)
	if !here {
		return
	}
	echo(t)
	dir := gatewayDir(t)
	runIn(t, program, dir)
	const site = echoSite + ":8443"

	now := httpSecret("web", "ann", site)
	g := egress.New(dir, confirmed)
	setAll(t, g, []secret.Copy{now})
	assert.Equal(t, "Bearer other", sent(t, dir, "ann", now.Binding.Placeholder))

	client := egressapi.NewClient(egresssocket.Control(dir))
	keys, err := client.Keys(t.Context())
	require.NoError(t, err)
	ref := egressapi.SecretRef{Caller: egress.Caller, Name: now.Binding.Gateway}
	before := egressapi.Secret{SecretRef: ref, Hosts: []string{site}, KeyID: keys[0].ID}
	info, err := before.Fields().Info(sealed.ValueLabel)
	require.NoError(t, err)
	before.Sealed, err = sealed.Seal(keys[0].PublicKey, info, []byte("before"))
	require.NoError(t, err)
	require.NoError(t, client.SetTable(t.Context(), egressapi.Table{
		Forbidden: []netip.Prefix{}, Secrets: []egressapi.Secret{before},
		Workspaces: []egressapi.Workspace{{ID: egresssocket.ID("ann"), Socket: egresssocket.Proxy(dir, "ann"), Hosts: []string{site},
			Bindings: []egressapi.Binding{{Placeholder: now.Binding.Placeholder, Secret: ref}}}},
	}))
	assert.Equal(t, "Bearer before", sent(t, dir, "ann", now.Binding.Placeholder))
}

// inOwnNetwork is the sluice program where the test runs in a network of
// its own with echoSite's address. Outside one it runs the test in one
// and answers false.
func inOwnNetwork(t *testing.T) (string, bool) {
	t.Helper()
	if program := os.Getenv(envNetwork); program != "" {
		return program, true
	}
	hosts := filepath.Join(t.TempDir(), "hosts")
	require.NoError(t, os.WriteFile(hosts, []byte(echoAddress+" "+echoSite+"\n"), 0o600))
	out, err := exec.Command("go", "tool", "-n", "sluice").Output()
	require.NoError(t, err)
	//nolint:gosec // the test's own program
	cmd := exec.Command("unshare", "-Urnm", "sh", "-c", strings.Replace(ownNetwork,
		"TestSluice_ReachesTheOwnersNetworkOnlyWhereTheOwnerNamedIt", t.Name(), 1), "sh", hosts, os.Args[0])
	cmd.Env = append(os.Environ(), envNetwork+"="+strings.TrimSpace(string(out)), "GODEBUG=netdns=go")
	said, err := cmd.CombinedOutput()
	if err != nil && !strings.Contains(string(said), "=== RUN") {
		t.Skipf("no network of its own here: %s", said)
	}
	assert.NoError(t, err, "%s", said)
	return "", false
}

// A cloud's key is put in as the bearer of Authorization below the path
// of its models, for a bot and its errand's, and a request that holds
// its stand-in anywhere else does not reach the cloud.
func TestSluice_PutsACloudsKeyInAsTheBearerAlone(t *testing.T) {
	program, here := inOwnNetwork(t)
	if !here {
		return
	}
	echo(t)
	dir := gatewayDir(t)
	runIn(t, program, dir)
	key := httpSecret("cloud", "ann", echoSite+":8443")
	key.LLM = &secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-x"},
		Direct: &secret.Direct{API: secret.ProviderBedrock, BaseURL: "https://" + echoSite + ":8443", PathPrefix: "/model/", Region: "eu-west-1"}}
	left, err := egress.New(dir, confirmed).Set(t.Context(), []secret.Copy{key}, map[string][]string{"ann": {"errand-1"}})
	require.NoError(t, err)
	require.Empty(t, left)
	standIn := key.Binding.Placeholder

	for _, bot := range []string{"ann", "errand-1"} {
		status, said := asked(t, dir, bot, "/model/claude-x/invoke", http.Header{"Authorization": {"Bearer " + standIn}})
		assert.Equal(t, http.StatusOK, status, "%s: %s", bot, said)
		assert.Equal(t, "Bearer other", said, bot)

		for name, c := range map[string]struct {
			path   string
			header http.Header
		}{
			"another header": {"/model/claude-x/invoke", http.Header{"X-Api-Key": {standIn}}},
			"another scheme": {"/model/claude-x/invoke", http.Header{"Authorization": {"Token " + standIn}}},
			"more than it":   {"/model/claude-x/invoke", http.Header{"Authorization": {"Bearer x" + standIn}}},
			"the query":      {"/model/claude-x/invoke?key=" + standIn, http.Header{}},
			"another path":   {"/other", http.Header{"Authorization": {"Bearer " + standIn}}},
			"a path upwards": {"/model/../other", http.Header{"Authorization": {"Bearer " + standIn}}},
		} {
			status, said := asked(t, dir, bot, c.path, c.header)
			assert.NotEqual(t, http.StatusOK, status, "%s, %s: %s", bot, name, said)
			assert.NotContains(t, said, "other\n", "%s, %s", bot, name)
		}
	}
}

// echo serves echoSite, answering the Authorization it is sent, with a
// certificate the gateway started after it trusts.
func echo(t *testing.T) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	made := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: echoSite},
		DNSNames: []string{echoSite}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, made, made, &key.PublicKey, key)
	require.NoError(t, err)
	roots := filepath.Join(t.TempDir(), "roots.pem")
	require.NoError(t, os.WriteFile(roots, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	t.Setenv("SSL_CERT_FILE", roots)
	l, err := tls.Listen("tcp", echoAddress+":8443",
		&tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	require.NoError(t, err)
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Authorization"))
	})}
	go func() { _ = server.Serve(l) }()
	t.Cleanup(func() { _ = server.Close() })
}

// sent is the Authorization echoSite is sent where bot asks it with
// placeholder as its bearer.
func sent(t *testing.T, dir, bot, placeholder string) string {
	t.Helper()
	status, said := asked(t, dir, bot, "/", http.Header{"Authorization": {"Bearer " + placeholder}})
	require.Equal(t, http.StatusOK, status, "%s", said)
	return said
}

// asked is what bot is answered where it asks echoSite for path with
// header through its proxy socket, trusting the gateway's CA.
func asked(t *testing.T, dir, bot, path string, header http.Header) (int, string) {
	t.Helper()
	ca, err := egressapi.NewClient(egresssocket.Control(dir)).Authority(t.Context(), egresssocket.ID(bot))
	require.NoError(t, err)
	trusted := x509.NewCertPool()
	require.True(t, trusted.AppendCertsFromPEM([]byte(ca)))
	through := by(egresssocket.Proxy(dir, bot)).Transport.(*http.Transport)
	through.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: "gateway"})
	through.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: trusted}
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+net.JoinHostPort(echoSite, "8443")+path, nil)
	require.NoError(t, err)
	r.Header = header
	a, err := (&http.Client{Transport: through}).Do(r)
	require.NoError(t, err)
	defer func() { _ = a.Body.Close() }()
	said, err := io.ReadAll(a.Body)
	require.NoError(t, err)
	return a.StatusCode, string(said)
}
