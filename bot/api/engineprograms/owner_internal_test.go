//go:build unix

package engineprograms

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A test cannot give a file to another account, so the rule is asked of
// numbers.
func TestOnlyThePersonAndRootWriteAFolder(t *testing.T) {
	const me, other, shared = 1000, 1001, 100
	for name, c := range map[string]struct {
		mode         fs.FileMode
		owner, group int
		gid          int
		alone        bool
	}{
		"the person's":                       {0o755, me, me, me, true},
		"root's":                             {0o755, 0, 0, me, true},
		"another account's":                  {0o755, other, other, me, false},
		"one everybody writes":               {0o757, me, me, me, false},
		"one their private group writes":     {0o775, me, me, me, true},
		"one a shared group writes":          {0o775, me, shared, me, false},
		"one whose group is shared by all":   {0o775, me, shared, shared, false},
		"one another's private group writes": {0o775, me, other, me, false},
		"root's that root's group writes":    {0o775, 0, 0, me, false},
	} {
		assert.Equal(t, c.alone, onlyTheirs(c.mode, c.owner, c.group, me, c.gid), name)
	}
}
