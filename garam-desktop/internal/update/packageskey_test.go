package update

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPackagesKey_IsThatOfThePackages(t *testing.T) {
	published, err := os.ReadFile("../../../packaging/packages-key.asc")
	require.NoError(t, err)
	assert.Equal(t, string(published), string(PackagesKey()))
	keys, err := NewLinuxSystems("", PackagesKey(), t.TempDir(), "0.1.6").keys()
	require.NoError(t, err)
	assert.NotEmpty(t, keys)
}
