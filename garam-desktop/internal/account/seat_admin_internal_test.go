package account

import (
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

func TestUnsent_ARequestThatReachedNobodyWasNotDone(t *testing.T) {
	dial := &net.OpError{Op: "dial", Err: errors.New("refused")}
	read := &net.OpError{Op: "read", Err: errors.New("reset")}

	assert.NotErrorIs(t, unsent(dial), organization.ErrUnanswered)
	assert.ErrorIs(t, unsent(read), organization.ErrUnanswered)
}
