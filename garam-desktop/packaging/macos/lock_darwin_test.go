package macos_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What a run locks is opened on a Mac with the openssl the system has,
// which is LibreSSL. The run locks it with Homebrew's.
func TestOnAMac_ALockedFileOpensWithTheSystemsOpenSSL(t *testing.T) {
	work := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "garam test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	private, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	at := func(name string) string { return filepath.Join(work, name) }
	for name, content := range map[string][]byte{
		"cert.pem": cert,
		"key.pem":  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}),
		"app":      []byte("the signed app"),
	} {
		require.NoError(t, os.WriteFile(at(name), content, 0o600))
	}
	brew, err := exec.Command("brew", "--prefix", "openssl@3").Output()
	require.NoError(t, err)

	lock := exec.Command("../../../garam-mobile/tool/lock.sh", at("app"), at("app.cms")) //nolint:gosec // the test's own files
	lock.Env = append(os.Environ(), "GARAM_LOCK_CERTS="+string(cert), "OPENSSL="+strings.TrimSpace(string(brew))+"/bin/openssl")
	out, err := lock.CombinedOutput()
	require.NoError(t, err, string(out))

	version, err := exec.Command("/usr/bin/openssl", "version").Output()
	require.NoError(t, err)
	assert.Contains(t, string(version), "LibreSSL")
	opened, err := exec.Command("/usr/bin/openssl", "cms", "-decrypt", "-binary", "-inform", "DER", //nolint:gosec // the test's own files
		"-in", at("app.cms"), "-recip", at("cert.pem"), "-inkey", at("key.pem")).Output()
	require.NoError(t, err)
	assert.Equal(t, "the signed app", string(opened))
}
