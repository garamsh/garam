package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func TestFinishDeletions_ResumesForAsLongAsTheAppRuns(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	tries := 0
	resume := func(context.Context, message.DropOfChat) error {
		tries++
		if tries == 3 {
			cancel()
		}
		return errors.New("the daemon is not there")
	}

	finishDeletions(ctx, resume, nil, time.Millisecond)

	assert.GreaterOrEqual(t, tries, 3)
}
