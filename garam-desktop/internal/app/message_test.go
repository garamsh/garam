package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// delivering counts the passes it was asked for.
type delivering struct {
	message.Service
	passes int
}

func (d *delivering) Deliver(context.Context) ([]message.Message, error) {
	d.passes++
	return nil, errors.New("no")
}

func TestCourierRun_DeliversAtStartAndAfterEveryWait(t *testing.T) {
	messages := &delivering{}
	var failed, waits int
	sleep := func(context.Context, time.Duration) error {
		assert.Equal(t, waits+1, messages.passes, "a pass comes before each wait")
		if waits++; waits == 2 {
			return context.Canceled
		}
		return nil
	}

	app.NewCourier(messages, sleep).Run(t.Context(), func(error) { failed++ })

	assert.Equal(t, 2, messages.passes)
	assert.Equal(t, 2, failed)
}
