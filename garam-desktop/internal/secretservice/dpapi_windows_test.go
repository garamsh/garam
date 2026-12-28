package secretservice_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
)

// secretsIn points the app's data folder at one of the test's own and
// answers where its secrets then lie.
func secretsIn(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	t.Setenv("LocalAppData", data)
	return filepath.Join(data, "garam", "desktop", "secrets")
}

func fileOf(dir, ref string) string {
	name := sha256.Sum256([]byte(ref))
	return filepath.Join(dir, hex.EncodeToString(name[:]))
}

func TestDPAPI(t *testing.T) {
	secretsIn(t)
	keyringSuite(t)
}

func TestDPAPI_AValueIsOneLockedFileNamedByTheReferencesHash(t *testing.T) {
	dir := secretsIn(t)

	require.NoError(t, secretservice.Set("secret/one", "plain-value-9f2c"))
	require.NoError(t, secretservice.Set("secret/one", "plain-value-9f2c"))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temporary file is left")
	kept, err := os.ReadFile(fileOf(dir, "secret/one"))
	require.NoError(t, err)
	assert.NotContains(t, string(kept), "plain-value-9f2c")
}

func TestDPAPI_OneReferencesFileUnderAnothersNameDoesNotOpen(t *testing.T) {
	dir := secretsIn(t)
	require.NoError(t, secretservice.Set("a", "of a"))
	require.NoError(t, secretservice.Set("b", "of b"))
	value, err := secretservice.Get("b")
	require.NoError(t, err)
	require.Equal(t, "of b", value)
	moved, err := os.ReadFile(fileOf(dir, "a"))
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(fileOf(dir, "b"), moved, 0o600))

	_, err = secretservice.Get("b")
	assert.ErrorIs(t, err, secretservice.ErrUnreadable)
}

func TestDPAPI_AFileAWriteLeftGoesWithTheNextOfItsReferenceAlone(t *testing.T) {
	dir := secretsIn(t)
	require.NoError(t, secretservice.Set("a", "of a"))
	left := func(ref string) string { return filepath.Join(dir, "new-"+filepath.Base(fileOf(dir, ref))+"-1") }
	for _, ref := range []string{"a", "b"} {
		require.NoError(t, os.WriteFile(left(ref), []byte("x"), 0o600))
	}

	require.NoError(t, secretservice.Delete("a"))

	assert.NoFileExists(t, left("a"))
	assert.FileExists(t, left("b"))
}
