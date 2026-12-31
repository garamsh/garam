package mcp

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHandover_ACallSentTwiceIsNeverTakenForUnsent(t *testing.T) {
	var h handover
	h.status.Store(http.StatusUnprocessableEntity)
	h.sends.Store(1)
	assert.True(t, h.notRun(assert.AnError))

	h.sends.Store(2)

	assert.False(t, h.notRun(assert.AnError))
}
