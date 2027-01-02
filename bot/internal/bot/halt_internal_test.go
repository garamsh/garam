package bot

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A PC's daemon gives its Bot's messages from an inbox and stops one by its place (interface 9's
// STEPS-4). The driver holds no request for such a message, and asks nothing more than it did.
func TestInbox_IsAskedToAwaitNoStop(t *testing.T) {
	for _, source := range []MessageSource{&Inbox{}, noMessages{}} {
		d := &Driver{cfg: DriverConfig{Messages: source}, current: &Message{ID: "1"}}

		d.hear(t.Context())

		assert.Nil(t, d.halt())
		assert.False(t, d.halted())
	}
}
