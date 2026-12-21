package page_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
)

const pageID = "0b0a5b1e-0000-4000-8000-000000000001"

func TestVault_FilesAreNamedByIDAndHoldNoPlaintextAndAreOwnerOnly(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	v, err := page.Open(t.Context(), root, &pagetest.Keyring{})
	require.NoError(t, err)
	require.NoError(t, v.Put(page.Page{ID: pageID, Title: "Quokka title", Body: "wombat body"}))

	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, pageID+".cw", entries[0].Name())
	info, err := entries[0].Info()
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	dir, err := os.Stat(root)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())

	raw, err := os.ReadFile(filepath.Join(root, entries[0].Name()))
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "Quokka")
	assert.NotContains(t, string(raw), "wombat")
}

func TestVault_AReopenWithTheSameKeychainReadsThePageBack(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	ring := &pagetest.Keyring{}
	v, err := page.Open(t.Context(), root, ring)
	require.NoError(t, err)
	require.NoError(t, v.Put(page.Page{ID: pageID, Title: "T", Body: "B"}))

	again, err := page.Open(t.Context(), root, ring)
	require.NoError(t, err)
	got, err := again.Get(pageID)
	require.NoError(t, err)
	assert.Equal(t, "T", got.Title)
	assert.Equal(t, "B", got.Body)
}

func TestVault_NoKeychainHoldsTheCoworkInMemoryAndWritesNothing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	v, err := page.Open(t.Context(), root, &pagetest.Keyring{Down: true})
	require.NoError(t, err)
	assert.Error(t, v.Kept())
	require.NoError(t, v.Put(page.Page{ID: pageID, Title: "T"}))

	got, err := v.Get(pageID)
	require.NoError(t, err)
	assert.Equal(t, "T", got.Title)
	entries, err := os.ReadDir(root)
	assert.True(t, os.IsNotExist(err) || len(entries) == 0, "nothing is written without a keychain")
}

func TestVault_AMissingKeyOverExistingFilesIsLostAndMakesNoNewKey(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	v, err := page.Open(t.Context(), root, &pagetest.Keyring{})
	require.NoError(t, err)
	require.NoError(t, v.Put(page.Page{ID: pageID, Title: "T"}))

	fresh := &pagetest.Keyring{}
	lost, err := page.Open(t.Context(), root, fresh)
	require.NoError(t, err)
	assert.ErrorIs(t, lost.Kept(), page.ErrKeyLost)
	_, err = lost.Get(pageID)
	assert.Error(t, err, "sealed files are not read without their key")
	_, err = fresh.Get(t.Context(), page.KeyRef)
	assert.Error(t, err, "no key is made over files already sealed")
}
