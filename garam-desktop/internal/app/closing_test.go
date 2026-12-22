package app_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

func TestClosingService_HoldsUntilThePageSaysToClose(t *testing.T) {
	asked, quit := 0, 0
	s := app.NewClosingService(func() { asked++ }, func() { quit++ })
	assert.False(t, s.Hold(), "a page that does not listen holds nothing open")

	s.Watch()
	assert.True(t, s.Hold())
	s.Heard()
	assert.True(t, s.Hold(), "a page asking the person stays open")
	s.Heard()
	s.Stay()
	assert.True(t, s.Hold(), "staying leaves the next attempt held too")
	s.Heard()
	s.Close()

	assert.False(t, s.Hold())
	assert.Equal(t, 3, asked)
	assert.Equal(t, 1, quit)
}

func TestClosingService_APageThatDoesNotAnswerIsNotWaitedFor(t *testing.T) {
	s := app.NewClosingService(func() {}, func() {})
	s.Watch()

	assert.True(t, s.Hold())
	assert.False(t, s.Hold())
}
