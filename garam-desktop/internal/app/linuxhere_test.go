package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

type seenLinux struct {
	there, answers, setUp bool
	asked                 int
}

func (s *seenLinux) There() bool { return s.there }
func (s *seenLinux) SetUp() bool { return s.setUp }
func (s *seenLinux) Answers(context.Context) bool {
	s.asked++
	return s.answers
}

// A Mac that is not ready is asked nothing and is told of no change: no
// bots are there to have died.
func TestLinuxHere_AsksNothingOfALinuxThatNoHolderHolds(t *testing.T) {
	seen := &seenLinux{answers: true}
	var told []bool
	here := app.NewLinuxHere(seen, func(is bool) { told = append(told, is) })

	for range 3 {
		here.Look(t.Context())
	}
	seen.setUp = true
	here.Look(t.Context())

	assert.Zero(t, seen.asked)
	assert.Empty(t, told)
	assert.False(t, here.Here())
}

func TestLinuxHere_FollowsFromNotReadyToReadyToRemoved(t *testing.T) {
	seen := &seenLinux{}
	var told []bool
	here := app.NewLinuxHere(seen, func(is bool) { told = append(told, is) })
	look := func() bool { here.Look(t.Context()); return here.Here() }

	seen.there, seen.setUp = true, true
	assert.False(t, look(), "it starts")
	seen.answers = true
	assert.True(t, look())
	seen.answers = false
	assert.True(t, look(), "a daemon that is down is still here")
	seen.there = false
	assert.True(t, look(), "a Linux that stopped is still here")
	seen.setUp = false
	assert.False(t, look(), "all of it was removed")
	seen.there, seen.setUp, seen.answers = true, true, true
	assert.True(t, look(), "set up again")

	assert.Equal(t, []bool{true, false, true}, told)
}

func TestLinuxHere_Await(t *testing.T) {
	seen := &seenLinux{there: true, answers: true}
	told := false
	here := app.NewLinuxHere(seen, func(bool) { told = true })
	require.NoError(t, here.Await(t.Context(), false))
	came := make(chan bool)
	go func() {
		assert.NoError(t, here.Await(t.Context(), true))
		came <- told
	}()

	here.Look(t.Context())

	select {
	case after := <-came:
		assert.True(t, after, "who waits finds the change made")
	case <-time.After(5 * time.Second):
		t.Fatal("it did not come")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assert.ErrorIs(t, here.Await(ctx, false), context.Canceled)
}
