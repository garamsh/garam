package place_test

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// A process that is reached through another dial looks for no daemon
// while it has none.
func TestReach_DialsTheDaemonWhereItIsSaidToBeAndNotWhereThereIsNone(t *testing.T) {
	dialed := 0
	place.Reach(func(context.Context) (net.Conn, error) {
		dialed++
		return nil, errors.New("not there")
	})
	t.Cleanup(func() { place.Reach(nil); place.SetNoDaemon(false) })

	place.SetNoDaemon(true)
	assert.ErrorIs(t, place.New(nil).Check(t.Context()), place.ErrUnreachable)
	assert.Zero(t, dialed)

	place.SetNoDaemon(false)
	assert.ErrorIs(t, place.New(nil).Check(t.Context()), place.ErrUnreachable)
	assert.Equal(t, 1, dialed)
}
