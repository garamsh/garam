//go:build !windows

package holder

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/update"
)

type clocked struct {
	Machine
	set func()
}

func (c clocked) SetClock(context.Context) error {
	c.set()
	return nil
}

func TestDistributed_SetsTheClockOfItsDistributionAfterThePCSlept(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	var woke func()
	d.Holder.Sleeps = func(_, after func()) (func(), error) {
		woke = after
		return func() {}, nil
	}
	set := make(chan struct{}, 1)
	machine := d.Distributed.Machine
	d.Distributed.Machine = func(name string, image, before update.LinuxImage) Machine {
		return clocked{machine(name, image, before), func() { set <- struct{}{} }}
	}
	ctx, end := context.WithCancel(t.Context())
	defer end()
	over := make(chan error, 1)
	go func() { over <- d.Run(ctx) }()
	require.Eventually(t, func() bool { answered, _ := d.of.said(); return len(answered) > 0 }, soon, time.Millisecond)

	woke()

	assert.Len(t, set, 1)
	end()
	require.NoError(t, <-over)
}
