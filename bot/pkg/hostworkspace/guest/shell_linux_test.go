package guest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShellsFor_TheEnginesChoiceComesFirst(t *testing.T) {
	assert.Equal(t, []string{"/usr/bin/zsh", "/bin/bash", "/bin/sh"}, shellsFor("/usr/bin/zsh"))
	assert.Equal(t, []string{"/usr/local/bin/bash", "/bin/bash", "/bin/sh"}, shellsFor("/usr/local/bin/bash"))
	for _, other := range []string{"", "/usr/bin/fish", "zsh"} {
		assert.Equal(t, []string{"/bin/bash", "/bin/sh"}, shellsFor(other), "SHELL=%q", other)
	}
}
