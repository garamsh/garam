package boundary_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The macOS app holds the text of each licence that asks for it, from
// packaging/licenses.
func TestLicences_AreThoseOfTheModules(t *testing.T) {
	for file, module := range map[string]string{
		"vz.txt":     "github.com/Code-Hex/vz/v4",
		"purego.txt": "github.com/ebitengine/purego",
	} {
		dir, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", module).Output() //nolint:gosec // one of the two above
		require.NoError(t, err)
		want, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "LICENSE")) //nolint:gosec // the module's
		require.NoError(t, err)
		has, err := os.ReadFile(filepath.Join("..", "..", "packaging", "licenses", file)) //nolint:gosec // the repository's own
		require.NoError(t, err)
		assert.Equal(t, string(want), string(has), "copy the licence of %s", module)
	}
}
