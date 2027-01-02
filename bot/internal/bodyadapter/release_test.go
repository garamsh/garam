package bodyadapter_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The adapter speaks the Body contract of the module it is built with, so the programs CI tests
// it against are of that release.
func TestRelease_TheCoresOfCIAreOfTheModulesRelease(t *testing.T) {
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
	// The real core, which the tests of pkg/bodyworkspace give a turn, comes out of the same release.
	versions := "../../operator/test/k3s/versions.env"
	assert.Equal(t, module, first(versions, `(?m)^ADAM_RELEASE=(\S+)$`))
	assert.Equal(t, module, first(versions, `(?m)^ADAM_IMAGE=[^:\s]+:([^@\s]+)@sha256:[0-9a-f]{64}$`))
	// The image of a body's containers is made from that image.
	assert.Equal(t, first(versions, `(?m)^ADAM_IMAGE=(\S+)$`), first("../../build/body-adapter.Dockerfile", `(?m)^FROM (\S+/adam:\S+)$`))
}
