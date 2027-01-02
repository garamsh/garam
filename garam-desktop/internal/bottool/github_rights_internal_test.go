package bottool

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// No call of a worker's reaches these tools yet, so its cell is held here.
func TestWriteRights_NameEveryKindOfTurn(t *testing.T) {
	may := map[turnKind]bool{
		ownersTurn: true, automationTurn: true, ownBotsTurn: false,
		wokenTurn: false, workerTurn: false, otherTurn: false, overTurn: false,
	}

	assert.Len(t, writeRights, len(may))
	for kind, want := range may {
		why, named := writeRights[kind]
		assert.True(t, named, "kind %d", kind)
		assert.Equal(t, want, why == "", "kind %d", kind)
	}
}
