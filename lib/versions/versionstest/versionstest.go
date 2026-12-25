// Package versionstest makes versions of garam for a test: folders whose
// `update.json` a key made here signed.
package versionstest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
)

// Key makes a key, made at now and good for lifetime, or for ever where
// that is 0.
func Key(t *testing.T, now time.Time, lifetime time.Duration) *openpgp.Entity {
	t.Helper()
	config := &packet.Config{Time: func() time.Time { return now }, KeyLifetimeSecs: uint32(lifetime.Seconds())}
	key, err := openpgp.NewEntity("test", "", "test@example.invalid", config)
	require.NoError(t, err)
	return key
}

// Sign signs data with key as it was at.
func Sign(t *testing.T, key *openpgp.Entity, data []byte, at time.Time) []byte {
	t.Helper()
	var signature bytes.Buffer
	require.NoError(t, openpgp.DetachSign(&signature, key, bytes.NewReader(data), &packet.Config{Time: func() time.Time { return at }}))
	return signature.Bytes()
}

// WriteKeys writes the public halves of keys to a file as the package
// installs it.
func WriteKeys(t *testing.T, path string, keys ...*openpgp.Entity) {
	t.Helper()
	var out bytes.Buffer
	w, err := armor.Encode(&out, openpgp.PublicKeyType, nil)
	require.NoError(t, err)
	for _, key := range keys {
		require.NoError(t, key.Serialize(w))
	}
	require.NoError(t, w.Close())
	require.NoError(t, os.WriteFile(path, out.Bytes(), 0o600))
}

// Manifest is what the `update.json` of a version says that Write gives
// the program body, less the files.
func Manifest(version string) versions.Manifest {
	m := versions.Manifest{
		Product: "garam", System: runtime.GOOS, Architecture: runtime.GOARCH,
		Version: version, Date: time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), Follows: "0.0.0-0", SystemPart: 1,
	}
	m.RunnerProtocols.Oldest, m.RunnerProtocols.Newest = 1, 1
	m.Data.App = versions.Form{OldestReader: 1, Writes: 1}
	m.Data.Daemon = versions.Form{OldestReader: 1, Writes: 1}
	return m
}

// Write writes a version's folder: the five programs, each of which is
// body or its own name where that is "", and an `update.json` of m that
// key signed, or nobody where key is nil.
func Write(t *testing.T, dir string, m versions.Manifest, body string, key *openpgp.Entity) versions.Manifest {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o700))
	m.Files = nil
	for _, name := range []string{versions.ACPAdapter, versions.ClaudeAdapter, versions.Daemon, versions.App, versions.Gateway} {
		content := body
		if content == "" {
			content = name + " of " + m.Version
		}
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o500)) //nolint:gosec // a program
		sum := sha256.Sum256([]byte(content))
		m.Files = append(m.Files, versions.File{Path: name, Size: int64(len(content)), Mode: "0500", SHA256: hex.EncodeToString(sum[:])})
	}
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, versions.ManifestName), raw, 0o600))
	if key != nil {
		signature := Sign(t, key, raw, m.Date)
		require.NoError(t, os.WriteFile(filepath.Join(dir, versions.SignatureName), signature, 0o600))
	}
	return m
}
