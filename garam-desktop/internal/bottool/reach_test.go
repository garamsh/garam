package bottool_test

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// ADR-0451 decisions 13 and 16: the list of who may ask and the owner's
// press are no tool's to reach, in a turn that a press started among
// them.
func TestTools_ReachNeitherTheAskersNorThePress(t *testing.T) {
	messages := reflect.TypeFor[bottool.Messages]()
	for _, name := range []string{"SetAsker", "RemoveAsker", "Start", "HeldRequests"} {
		_, has := messages.MethodByName(name)
		assert.False(t, has, name)
	}
}
