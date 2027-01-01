package bodyadapter_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The adapter speaks the Body contract of the module it is built with, so the fake core CI tests it
// against is of that release.
func TestRelease_TheFakeCoreOfCIIsOfTheModulesRelease(t *testing.T) {
	first := func(path, pattern string) string {
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		found := regexp.MustCompile(pattern).FindSubmatch(content)
		require.Len(t, found, 2, "%s says no %s", path, pattern)

		return string(found[1])
	}

	module := first("../../go.mod", `github\.com/garamsh/adam (\S+)`)
	fake := first("../../../.github/workflows/bot-ci.yml", `ADAM_VERSION: (\S+)`)

	assert.Equal(t, module, fake)
}
