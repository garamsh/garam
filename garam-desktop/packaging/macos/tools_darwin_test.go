package macos_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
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

// sourced runs line with profile.sh sourced, as sign.sh does.
func sourced(t *testing.T, work, line string) (string, error) {
	t.Helper()
	command := exec.Command("sh", "-c", `set -eu; fail() { echo "$1" >&2; exit 1; }; work=$1; team=TEAM123456; . ./profile.sh; `+line, "sh", work)
	out, err := command.CombinedOutput()
	return string(out), err
}

// A profile is a plist in a CMS envelope. This one is signed by a
// certificate made here, which is also the one it lists.
func TestOnAMac_AProfileIsReadAsTheSystemWritesIt(t *testing.T) {
	work := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "garam test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	private, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	sum := sha256.Sum256(der)
	fingerprint := hex.EncodeToString(sum[:])
	for name, content := range map[string][]byte{
		"cert.pem": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		"key.pem":  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}),
		"profile.plist": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>DeveloperCertificates</key><array><data>` + base64.StdEncoding.EncodeToString(der) + `</data></array>
<key>Entitlements</key><dict>
<key>com.apple.application-identifier</key><string>TEAM123456.sh.garam.desktop</string>
<key>keychain-access-groups</key><array><string>TEAM123456.*</string></array>
</dict>
<key>ExpirationDate</key><date>2099-01-01T00:00:00Z</date>
<key>ProvisionsAllDevices</key><true/>
</dict></plist>
`),
	} {
		require.NoError(t, os.WriteFile(filepath.Join(work, name), content, 0o600))
	}
	sealed := filepath.Join(work, "a.provisionprofile")
	out, err := exec.Command("openssl", "smime", "-sign", "-nodetach", "-binary", "-outform", "der", //nolint:gosec // the test's own files
		"-signer", filepath.Join(work, "cert.pem"), "-inkey", filepath.Join(work, "key.pem"),
		"-in", filepath.Join(work, "profile.plist"), "-out", sealed).CombinedOutput()
	require.NoError(t, err, string(out))

	fits := func(id, cert string) (string, error) {
		return sourced(t, work, `profile_fits "`+sealed+`" `+id+` TEAM123456.sh.garam.desktop.logins `+cert)
	}
	said, err := fits("sh.garam.desktop", strings.ToUpper(fingerprint))
	require.NoError(t, err, said)
	said, err = fits("sh.garam.desktop.linux", fingerprint)
	require.Error(t, err)
	assert.Contains(t, said, "another bundle ID or team")
	said, err = fits("sh.garam.desktop", "00")
	require.Error(t, err)
	assert.Contains(t, said, "not for the signing certificate")
}

func TestOnAMac_ASignatureWithoutTheHardenedRuntimeIsToldApart(t *testing.T) {
	work := t.TempDir()
	program := filepath.Join(work, "program")
	content, err := os.ReadFile("/usr/bin/true")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(program, content, 0o700)) //nolint:gosec // it is a program
	for _, options := range []string{"runtime", "library"} {
		out, err := exec.Command("codesign", "-s", "-", "-f", "--options", options, program).CombinedOutput() //nolint:gosec // the test's own file
		require.NoError(t, err, string(out))
		said, err := sourced(t, work, `hardened "`+program+`"`)
		if options == "runtime" {
			assert.NoError(t, err, said)
		} else {
			assert.Error(t, err, said)
		}
	}
}

func TestOnAMac_TheEntitlementsOfASignatureAreReadBack(t *testing.T) {
	work := t.TempDir()
	program := filepath.Join(work, "program")
	content, err := os.ReadFile("/usr/bin/true")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(program, content, 0o700)) //nolint:gosec // it is a program
	wanted := map[string]string{}
	for _, name := range []string{"entitlements.plist", "linux-holder/entitlements.plist"} {
		template, err := os.ReadFile(name) //nolint:gosec // the repository's own
		require.NoError(t, err)
		wanted[name] = filepath.Join(work, filepath.Base(filepath.Dir("./"+name))+".entitlements")
		require.NoError(t, os.WriteFile(wanted[name], []byte(strings.ReplaceAll(string(template), "@TEAM@", "TEAM123456")), 0o600))
	}
	for name, file := range wanted {
		// Nothing starts the program, which macOS would end for claiming
		// what no profile grants it.
		out, err := exec.Command("codesign", "-s", "-", "-f", "--entitlements", file, program).CombinedOutput() //nolint:gosec // the test's own files
		require.NoError(t, err, string(out))
		for other, against := range wanted {
			said, err := sourced(t, work, `entitled "`+program+`" "`+against+`"`)
			if other == name {
				assert.NoError(t, err, said)
			} else {
				assert.Error(t, err, "%s read as %s", name, other)
			}
		}
	}
}
