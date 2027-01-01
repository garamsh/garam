package ask

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCallNote_SaysNothingOfADeletedCall(t *testing.T) {
	assert.Empty(t, callNote(effect{}, false, maxAnswer))
}
