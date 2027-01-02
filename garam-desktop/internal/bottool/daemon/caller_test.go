package daemon_test

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// changing is the participants until a test changes what they answer.
type changing struct {
	participant.Service
	// forgotten is the bot no longer listed, and broken fails the list.
	forgotten atomic.Value
	broken    atomic.Bool
}

func (c *changing) List(ctx context.Context) ([]participant.Participant, error) {
	if c.broken.Load() {
		return nil, errors.New("the database is gone")
	}
	all, err := c.Service.List(ctx)
	return slices.DeleteFunc(all, func(p participant.Participant) bool { return p.ID == c.forgotten.Load() }), err
}

// servedHub is a hub of the bots ada and bo, each with a task in hand and
// the hub's tools, whose participants a test changes.
func servedHub(t *testing.T) (*hub, *changing) {
	t.Helper()
	h := placeHub(t, "ada", "bo")
	known := &changing{Service: h.participants}
	h.served = known
	h.run(t, 0)
	h.ask(t, "ada", "hello")
	h.ask(t, "bo", "hello")
	require.False(t, h.call(t, "ada", "list_documents", map[string]any{}).IsError, "a bot of the hub's is served")
	return h, known
}

func TestServer_ACallerThatIsNoBotOfTheHubsGetsNoneOfItsTools(t *testing.T) {
	h, known := servedHub(t)

	known.forgotten.Store("ada")

	refused := h.call(t, "ada", "list_documents", map[string]any{})
	assert.True(t, refused.IsError)
	assert.Contains(t, text(t, refused), "does not know who is calling")
	assert.False(t, h.call(t, "bo", "list_documents", map[string]any{}).IsError, "another bot is served as before")
}

func TestServer_ServesNobodyWhereItCannotReadWhoIsABot(t *testing.T) {
	h, known := servedHub(t)

	known.broken.Store(true)

	assert.True(t, h.call(t, "ada", "list_documents", map[string]any{}).IsError)
}
