package lookpath_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/engine/lookpath"
)

func TestFinder_FindsAProgramOnPATHAndNoOther(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	assert.False(t, lookpath.Finder{}.Find("sh"))

	t.Setenv("PATH", "/bin:/usr/bin")
	assert.True(t, lookpath.Finder{}.Find("sh"))
	assert.False(t, lookpath.Finder{}.Find("garam-no-such-engine"))
}
