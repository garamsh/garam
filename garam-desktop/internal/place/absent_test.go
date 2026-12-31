package place_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestSetNoDaemon_FindsNoDaemonThoughOneListens(t *testing.T) {
	serveHandler(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the daemon was reached")
	}))

	place.SetNoDaemon(true)
	t.Cleanup(func() { place.SetNoDaemon(false) })

	err := place.New(nil).Check(t.Context())

	assert.ErrorIs(t, err, place.ErrUnreachable)
}
