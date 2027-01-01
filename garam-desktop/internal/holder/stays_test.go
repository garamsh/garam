//go:build unix

// Windows answers a path under a file as not there, and no holder runs
// on it.

package holder

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStays_NotWhileAllIsRemovedNorAtASignInThatWasTurnedOff(t *testing.T) {
	dir := t.TempDir()
	there, none := filepath.Join(dir, "there"), filepath.Join(dir, "none")
	require.NoError(t, os.WriteFile(there, nil, 0o600))
	for name, c := range map[string]struct {
		args          []string
		removing, off string
		want          bool
	}{
		"at sign-in":                  {nil, none, none, true},
		"at sign-in, turned off":      {nil, none, there, false},
		"by the app, turned off":      {[]string{ByApp}, none, there, true},
		"by the app, while removed":   {[]string{ByApp}, there, none, false},
		"at sign-in, while removed":   {nil, there, none, false},
		"a mark that cannot be seen":  {[]string{ByApp}, filepath.Join(there, "under"), none, false},
		"another argument turned off": {[]string{"-x"}, none, there, false},
	} {
		assert.Equal(t, c.want, Stays(c.args, c.removing, c.off), name)
	}
}
