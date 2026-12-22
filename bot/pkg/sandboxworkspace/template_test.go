package sandboxworkspace

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The spec of interface 3 names no command, so no Create changes one; this holds the comparison to a
// command the provider comes to write.
func TestTemplateChanged_ACommandTheProviderWritesIsCompared(t *testing.T) {
	template := func(command ...any) map[string]any {
		container := map[string]any{"name": containerName}
		if len(command) > 0 {
			container["command"] = command
		}

		return map[string]any{"spec": map[string]any{"containers": []any{container}}}
	}

	assert.True(t, templateChanged(template("a"), template("a"), template("b")), "another command")
	assert.True(t, templateChanged(template("a"), template("a"), template()), "a command no longer written")
	assert.False(t, templateChanged(template("a"), template("a"), template("a")))
	assert.False(t, templateChanged(template("a"), template(), template()), "a command another set")
}
