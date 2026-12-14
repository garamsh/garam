package connector_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/lib/errorx"
)

func TestLoadHost_Defaults(t *testing.T) {
	env := map[string]string{
		connector.EnvServerURL: "https://machine.garam.example:8443",
		"STATE_DIRECTORY":      "/var/lib/garam-connector",
	}

	cfg, err := connector.LoadHost(func(k string) string { return env[k] })

	require.NoError(t, err)
	assert.Equal(t, connector.HostConfig{
		ServerURL:    "https://machine.garam.example:8443",
		StateDir:     "/var/lib/garam-connector",
		DaemonSocket: "/run/garam-bot-daemon/api.sock",
		Listen:       netip.MustParseAddrPort("127.0.0.1:8445"),
	}, cfg)
}

func TestLoadHost_Refuses(t *testing.T) {
	tests := []struct {
		name, server, state string
	}{
		{"no server", "", "/s"},
		{"plain http", "http://garam.example", "/s"},
		{"trailing slash", "https://garam.example/", "/s"},
		{"credentials in the URL", "https://u:p@garam.example", "/s"},
		{"no state directory", "https://garam.example", ""},
		{"relative state directory", "https://garam.example", "s"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{
				connector.EnvServerURL: tt.server,
				connector.EnvStateDir:  tt.state,
			}

			_, err := connector.LoadHost(func(k string) string { return env[k] })

			assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument))
		})
	}
}

// Bot tokens are served on loopback alone, at a port the daemon can be
// told.
func TestLoadHost_RefusesListen(t *testing.T) {
	for _, listen := range []string{
		"0.0.0.0:8445", "192.0.2.1:8445", "localhost:8445", "127.0.0.1:0"} {
		env := map[string]string{
			connector.EnvServerURL: "https://garam.example",
			connector.EnvStateDir:  "/s",
			connector.EnvListen:    listen,
		}

		_, err := connector.LoadHost(func(k string) string { return env[k] })

		assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), listen)
	}
}

// The package ships garam's server root and the connector uses it as
// the default CA for the default machine endpoint alone (garam#2235
// decision 2).
func TestLoadHost_DefaultsTheShippedRootForTheDefaultEndpoint(t *testing.T) {
	env := map[string]string{
		connector.EnvServerURL: "https://machine.garam.sh:8443",
		connector.EnvStateDir:  "/var/lib/garam-connector",
	}

	cfg, err := connector.LoadHost(func(k string) string { return env[k] })

	require.NoError(t, err)
	assert.Equal(t, "/etc/garam/server-root.crt", cfg.CAFile)
}

func TestLoadHost_TrustsTheSystemOffTheDefaultEndpoint(t *testing.T) {
	env := map[string]string{
		connector.EnvServerURL: "https://machine.garam.example:8443",
		connector.EnvStateDir:  "/var/lib/garam-connector",
	}

	cfg, err := connector.LoadHost(func(k string) string { return env[k] })

	require.NoError(t, err)
	assert.Empty(t, cfg.CAFile)
}

func TestLoadHost_TheShippedRootOverrideWins(t *testing.T) {
	env := map[string]string{
		connector.EnvServerURL: "https://machine.garam.sh:8443",
		connector.EnvCAFile:    "/etc/garam/other-root.crt",
		connector.EnvStateDir:  "/var/lib/garam-connector",
	}

	cfg, err := connector.LoadHost(func(k string) string { return env[k] })

	require.NoError(t, err)
	assert.Equal(t, "/etc/garam/other-root.crt", cfg.CAFile)
}

// The shipped root is garam's server root, and a chain to it validates
// (ADR-0040, ADR-0199). The deployment's key is held where garam cannot
// reach it, so no leaf can be minted here: the chain a test can build
// is the root's own, and a certificate that is not the root fails
// against it.
func TestTheShippedRootValidatesAChainToIt(t *testing.T) {
	raw, err := os.ReadFile("packaging/server-root.crt")
	require.NoError(t, err)
	block, rest := pem.Decode(raw)
	require.NotNil(t, block, "the shipped root holds a PEM certificate")
	assert.Empty(t, strings.TrimSpace(string(rest)),
		"the shipped root is one certificate today")

	root, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	assert.Equal(t, "CN=garam server root (garam)", root.Subject.String())
	assert.True(t, root.IsCA, "the shipped root signs the listener's certificate")
	assert.Equal(t, "2027-11-23T12:53:40Z", root.NotAfter.UTC().Format(time.RFC3339))
	assert.Equal(t,
		"20:4C:AF:02:15:2A:0F:1A:52:FC:B9:EF:1C:5C:B2:8C:27:6A:B5:36:8B:4C:6F:82:FA:D8:EC:AA:CA:EE:81:29",
		fingerprint(root))

	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(raw))
	at := root.NotBefore.Add(time.Hour)
	_, err = root.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: at})
	require.NoError(t, err, "a chain to the shipped root validates")

	other := selfSigned(t)
	_, err = other.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: at})
	assert.Error(t, err, "a certificate that is not chained to it does not")
}

// fingerprint is a certificate's SHA-256 fingerprint, uppercase and
// colon-separated.
func fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = strings.ToUpper(hex.EncodeToString([]byte{b}))
	}
	return strings.Join(parts, ":")
}

// selfSigned makes a self-signed certificate no garam root signs.
func selfSigned(t *testing.T) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "not garam"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template,
		&key.PublicKey, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return cert
}

func defaultEnv(overrides map[string]string) func(string) string {
	env := map[string]string{
		connector.EnvServerURL:       "https://machine.garam.example:8443",
		connector.EnvStateDir:        "/var/lib/garam-default-connector",
		connector.EnvOperator:        "grn:garam/iam/operator/default",
		connector.EnvOperatorKeyFile: "/etc/garam/operator.pem",
		connector.EnvLimitsFile:      "/etc/garam/limits.json",
		connector.EnvManagerRelease:  "garam-system/garam",
	}
	for k, v := range overrides {
		env[k] = v
	}
	return func(k string) string { return env[k] }
}

func TestLoadDefault_TakesTheOperatorsTokenEndpointFromTheServer(t *testing.T) {
	cfg, err := connector.LoadDefault(defaultEnv(nil))

	require.NoError(t, err)
	assert.Equal(t, connector.DefaultConfig{
		ServerURL:        "https://machine.garam.example:8443",
		StateDir:         "/var/lib/garam-default-connector",
		Operator:         "grn:garam/iam/operator/default",
		OperatorKeyFile:  "/etc/garam/operator.pem",
		OperatorTokenURL: "https://machine.garam.example:8443/oauth/token",
		LimitsFile:       "/etc/garam/limits.json",
		ManagerRelease:   "garam-system/garam",
	}, cfg)
}

func TestLoadDefault_TheTokenEndpointOverrideWins(t *testing.T) {
	cfg, err := connector.LoadDefault(defaultEnv(map[string]string{
		connector.EnvOperatorTokenURL: "https://issuer.example/oauth/token"}))

	require.NoError(t, err)
	assert.Equal(t, "https://issuer.example/oauth/token", cfg.OperatorTokenURL)
}

func TestLoadDefault_Refuses(t *testing.T) {
	cases := map[string]map[string]string{
		"no operator":                     {connector.EnvOperator: ""},
		"no key file":                     {connector.EnvOperatorKeyFile: ""},
		"a relative key file":             {connector.EnvOperatorKeyFile: "operator.pem"},
		"a plain http token url":          {connector.EnvOperatorTokenURL: "http://issuer.example/t"},
		"a relative limits file":          {connector.EnvLimitsFile: "limits.json"},
		"a relative state dir":            {connector.EnvStateDir: "state"},
		"a server url with a slash":       {connector.EnvServerURL: "https://machine.garam.example/"},
		"no manager release":              {connector.EnvManagerRelease: ""},
		"a release with no name":          {connector.EnvManagerRelease: "garam-system"},
		"a release namespace not a label": {connector.EnvManagerRelease: "Garam_System/garam"},
	}
	for name, overrides := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := connector.LoadDefault(defaultEnv(overrides))

			assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), "%v", err)
		})
	}
}
