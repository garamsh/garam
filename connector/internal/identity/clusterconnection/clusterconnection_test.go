package clusterconnection_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/connector/internal/identity/clusterconnection"
	"github.com/garamsh/garam/lib/errorx"
)

func encoded(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// otherRoot answers a root the test server's certificate does not
// chain to.
func otherRoot(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1),
		NotBefore: time.Now().Add(-time.Hour),
		NotAfter:  time.Now().Add(time.Hour),
		IsCA:      true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template,
		&key.PublicKey, key)
	require.NoError(t, err)
	return encoded(der)
}

func TestRegister_RefusesAServerItsRootDoesNotName(t *testing.T) {
	served := 0
	server := httptest.NewTLSServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { served++ }))
	t.Cleanup(server.Close)
	own := encoded(server.Certificate().Raw)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	cases := map[string]struct {
		url, why string
		root     []byte
	}{
		"another root": {url: server.URL, root: otherRoot(t),
			why: "unknown authority"},
		// The certificate names 127.0.0.1, not localhost.
		"wrong hostname": {root: own, why: "not localhost",
			url: strings.Replace(server.URL, "127.0.0.1", "localhost", 1)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client, err := clusterconnection.New(clusterconnection.Config{
				BaseURL: c.url, RootPEM: c.root})
			require.NoError(t, err)

			_, err = client.Register(context.Background(), "token",
				&key.PublicKey)

			require.ErrorIs(t, err, identity.ErrUnanswered)
			assert.ErrorContains(t, err, c.why)
			assert.Zero(t, served)
		})
	}
}

func TestNew_RefusesARootFileWithNoCertificate(t *testing.T) {
	_, err := clusterconnection.New(clusterconnection.Config{
		BaseURL: "https://garam.example", RootPEM: []byte("not a certificate")})

	assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), err)
}
