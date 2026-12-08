package daemonapi_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/connector/internal/handover/daemonapi"
)

func TestStampMovesWithAWriteOrASpecAndNotWithAStatus(t *testing.T) {
	stamp := func(generation, write, reason string) string {
		return daemonapi.Stamp([]byte(`{"metadata":{"generation":` +
			generation + `,"annotations":{"connector.garam.sh/write":"` +
			write + `"}},"status":{"conditions":[{"reason":"` + reason +
			`"}]}}`))
	}

	first := stamp("1", "a", "Unassigned")

	assert.Equal(t, first, stamp("1", "a", "Running"))
	assert.NotEqual(t, first, stamp("2", "a", "Unassigned"))
	assert.NotEqual(t, first, stamp("1", "b", "Unassigned"))
	assert.Empty(t, daemonapi.Stamp([]byte(`{"metadata":{"generation":1}}`)))
}
