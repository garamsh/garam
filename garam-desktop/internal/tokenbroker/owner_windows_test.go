package tokenbroker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOwnersAlone_AFolderThisAccountMadeAndNoOther(t *testing.T) {
	assert.True(t, ownersAlone(t.TempDir()))
	assert.False(t, ownersAlone(filepath.Join(t.TempDir(), "absent")))
	// The system's own folder is another's.
	assert.False(t, ownersAlone(os.Getenv("SystemRoot")))
}
