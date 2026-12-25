package account

import (
	"errors"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

func TestUnsent_ARequestThatReachedNobodyWasNotDone(t *testing.T) {
	dial := &net.OpError{Op: "dial", Err: errors.New("refused")}
	read := &net.OpError{Op: "read", Err: errors.New("reset")}

	assert.NotErrorIs(t, unsent(dial), organization.ErrUnanswered)
	assert.ErrorIs(t, unsent(read), organization.ErrUnanswered)
}

func TestRefusal_KeepsTheReasonTheAPIGaveAConflict(t *testing.T) {
	err := refusal(&http.Response{StatusCode: http.StatusConflict},
		[]byte(`{"title":"Conflict","status":409,"reason":"bot_seat.changed","detail":"the seat was changed"}`))

	var said refused
	require.ErrorAs(t, err, &said)
	assert.Equal(t, "bot_seat.changed", said.code)
	assert.Equal(t, http.StatusConflict, said.status)
}
