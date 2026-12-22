package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rootOf writes server's certificate to a PEM file, as the root a deployer configures.
func rootOf(t *testing.T, server *httptest.Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "root.pem")
	encoded := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	require.NoError(t, os.WriteFile(path, encoded, 0o600))
	return path
}

func serve(t *testing.T, maxVersion uint16, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{MaxVersion: maxVersion}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

// selfSigned is a certificate for 127.0.0.1 under a root of its own, unlike every httptest server's,
// which share one.
func selfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "another root"},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestGaramClient_TrustsTheConfiguredRootAlone(t *testing.T) {
	garam := serve(t, tls.VersionTLS13, ok)
	other := httptest.NewUnstartedServer(http.HandlerFunc(ok))
	other.TLS = &tls.Config{Certificates: []tls.Certificate{selfSigned(t)}}
	other.StartTLS()
	t.Cleanup(other.Close)
	client, err := garamClient(rootOf(t, garam))
	require.NoError(t, err)

	response, err := client.Get(garam.URL)
	require.NoError(t, err, "control: the configured root's server is reached")
	_ = response.Body.Close()
	_, err = client.Get(other.URL)

	require.ErrorContains(t, err, "unknown authority", "T-2: a server another root signed is refused")
}

func TestGaramClient_RefusesTLSBelow1_3(t *testing.T) {
	garam := serve(t, tls.VersionTLS12, ok)
	client, err := garamClient(rootOf(t, garam))
	require.NoError(t, err)

	_, err = client.Get(garam.URL)

	require.Error(t, err)
}

func TestGaramClient_FollowsNoRedirect(t *testing.T) {
	followed := false
	var garam *httptest.Server
	garam = serve(t, tls.VersionTLS13, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			followed = true
			return
		}
		http.Redirect(w, r, garam.URL+"/elsewhere", http.StatusTemporaryRedirect)
	})
	client, err := garamClient(rootOf(t, garam))
	require.NoError(t, err)

	response, err := client.Post(garam.URL+"/registrations", "application/json", nil)

	require.NoError(t, err)
	_ = response.Body.Close()
	assert.Equal(t, http.StatusTemporaryRedirect, response.StatusCode)
	assert.False(t, followed, "the request, and the token it carries, is not sent on")
}

func TestGaramClient_KeepsTheEnvironmentsProxy(t *testing.T) {
	client, err := garamClient(rootOf(t, serve(t, tls.VersionTLS13, ok)))
	require.NoError(t, err)

	assert.NotNil(t, client.proxy, "HTTPS_PROXY is honoured")
}

func TestWatchedNamespaces_ReadsEachNameOnceWithoutBlanks(t *testing.T) {
	assert.Equal(t, []string{"bots", "more-bots"}, commaList(" bots, ,more-bots,bots,"))
	assert.Empty(t, commaList(" , "), "no name at all leaves the required flag unset")
}

func TestRun_RefusesARotationPeriodOfZeroOrLess(t *testing.T) {
	configured := func(period time.Duration) options {
		return options{garamURL: exampleGaramURL, rootFile: filepath.Join(t.TempDir(), "absent.pem"),
			tokenFile: "token", releaseNamespace: "garam", releaseName: releaseNameConnector, watchNamespaces: "bots",
			rotationPeriod: period}
	}
	log := slog.New(slog.DiscardHandler)
	for _, period := range []time.Duration{0, -time.Hour} {
		err := run(context.Background(), configured(period), log)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "--rotation-period", "ADR 0094: %v is refused", period)
	}
	err := run(context.Background(), configured(time.Hour), log)
	require.Error(t, err, "control: the absent root file still stops it")
	assert.NotContains(t, err.Error(), "--rotation-period", "control: a period over 0 is taken")
}

func TestGaramGiven_TakesTheGaramFlagsTogetherOrNotAtAll(t *testing.T) {
	all := options{garamURL: exampleGaramURL, rootFile: "root.pem", tokenFile: "token"}
	on, err := garamGiven(all)
	require.NoError(t, err)
	assert.True(t, on, "all three given: garam is on")
	off, err := garamGiven(options{})
	require.NoError(t, err)
	assert.False(t, off, "none given: garam is off")

	for name, partial := range map[string]options{
		"the URL alone":              {garamURL: all.garamURL},
		"the root alone":             {rootFile: all.rootFile},
		"the token alone":            {tokenFile: all.tokenFile},
		"no URL":                     {rootFile: all.rootFile, tokenFile: all.tokenFile},
		"no root":                    {garamURL: all.garamURL, tokenFile: all.tokenFile},
		"no registration token file": {garamURL: all.garamURL, rootFile: all.rootFile},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := garamGiven(partial)
			require.ErrorContains(t, err, "together or not at all")
		})
	}
}

func TestRun_RequiresTheReleaseAndWatchedNamespacesApartWithGaramOff(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for name, o := range map[string]options{
		"no release namespace": {releaseName: offReleaseName, watchNamespaces: offWatched},
		"no release name":      {releaseNamespace: offRelease, watchNamespaces: offWatched},
		"no watched namespace": {releaseNamespace: offRelease, releaseName: offReleaseName},
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorContains(t, run(context.Background(), o, log), "are all required")
		})
	}
	err := run(context.Background(), options{releaseNamespace: offRelease, releaseName: offReleaseName,
		watchNamespaces: offWatched + "," + offRelease}, log)
	require.ErrorContains(t, err, "holds the release namespace "+offRelease)
	// Control: given them, garam off passes the flag checks and stops only at the rotation period.
	err = run(context.Background(), options{releaseNamespace: offRelease, releaseName: offReleaseName,
		watchNamespaces: offWatched}, log)
	require.ErrorContains(t, err, "--rotation-period")
	// A connector with nowhere to keep its key pins does not start (ADR 0131).
	err = run(context.Background(), options{releaseNamespace: offRelease, releaseName: offReleaseName,
		watchNamespaces: offWatched, rotationPeriod: time.Hour}, log)
	require.ErrorContains(t, err, "--key-pins-secrets is required")
}

// exampleGaramURL is a garam URL the run tests never reach.
const exampleGaramURL = "https://garam.example"

func TestRun_TakesTokenBrokerSendersOnlyWithGaramAndTheAgentSandboxPlace(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	off := options{releaseNamespace: offRelease, releaseName: offReleaseName, watchNamespaces: offWatched,
		rotationPeriod: time.Hour, tokenBrokerSenders: gatewaySender}
	require.ErrorContains(t, run(context.Background(), off, log), "while garam is off")
	malformed := off
	malformed.tokenBrokerSenders = "sluice"
	require.ErrorContains(t, run(context.Background(), malformed, log), "--token-broker-senders holds")

	on := options{garamURL: exampleGaramURL, rootFile: filepath.Join(t.TempDir(), "absent.pem"),
		tokenFile: "registration-token", releaseNamespace: offReleaseName, releaseName: releaseNameConnector,
		watchNamespaces: offWatched,
		rotationPeriod:  time.Hour, tokenBrokerSenders: gatewaySender}
	require.ErrorContains(t, run(context.Background(), on, log), "without --agent-sandbox-namespace")
	on.workspaces.sandboxNamespace = brokerSandboxNamespace
	err := run(context.Background(), on, log)
	require.Error(t, err, "control: the absent root file still stops it")
	assert.NotContains(t, err.Error(), "--token-broker-senders", "control: the senders are taken")
}

// The trust bundle's copies are taken only in a sender's namespace, with the ConfigMap they are written to.
func TestRun_TakesTokenBrokerCANamespacesOfItsSendersAlone(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	on := options{garamURL: exampleGaramURL, rootFile: filepath.Join(t.TempDir(), "absent.pem"),
		tokenFile: "registration-token", releaseNamespace: offReleaseName, releaseName: releaseNameConnector,
		watchNamespaces: offWatched, rotationPeriod: time.Hour, tokenBrokerSenders: gatewaySender,
		tokenBrokerCANamespaces: "egress", tokenBrokerCAConfigMap: "connector-token-broker"}
	on.workspaces.sandboxNamespace = brokerSandboxNamespace
	require.ErrorContains(t, run(context.Background(), on, log), "where no --token-broker-senders gateway is")
	unnamed := on
	unnamed.tokenBrokerCANamespaces, unnamed.tokenBrokerCAConfigMap = "egress-gateway", ""
	require.ErrorContains(t, run(context.Background(), unnamed, log), "without --token-broker-ca-configmap")

	on.tokenBrokerCANamespaces = "egress-gateway"
	err := run(context.Background(), on, log)
	require.Error(t, err, "control: the absent root file still stops it")
	assert.NotContains(t, err.Error(), "--token-broker-ca", "control: the copies are taken")
}
