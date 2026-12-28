package secretservice_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// A secret lost apart from what it opens loses it too, so the database,
// Cowork and the secrets go or stay as one.
func TestDPAPI_TheSecretsLieInTheFolderOfTheDatabaseAndCowork(t *testing.T) {
	secrets := secretsIn(t)

	database, err := store.Path(os.Getenv, os.UserHomeDir)
	require.NoError(t, err)

	assert.Equal(t, filepath.Dir(database), filepath.Dir(secrets))
	assert.Equal(t, filepath.Dir(database), filepath.Dir(disk.Root(database)))
}
