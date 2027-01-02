package app_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

func TestClosingService_HoldsUntilThePageSaysToClose(t *testing.T) {
	asked, quit := 0, 0
	s := app.NewClosingService(func(bool) { asked++ }, func() { quit++ })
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
	s := app.NewClosingService(func(bool) {}, func() {})
	s.Watch()

	assert.True(t, s.Hold())
	assert.False(t, s.Hold())
}

func TestClosingService_ASignalAsksThePageQuietlyAndIsNotHeld(t *testing.T) {
	var quiet []bool
	quit := 0
	s := app.NewClosingService(func(q bool) { quiet = append(quiet, q) }, func() { quit++ })
	s.Watch()
	assert.True(t, s.Hold())
	s.Heard()
	s.Stay()

	s.Signal()

	assert.Equal(t, []bool{false, true}, quiet)
	assert.False(t, s.Hold(), "nothing holds a signalled quit")
	assert.Zero(t, quit, "the page is given time to write")
	s.Signal()
	assert.Equal(t, 1, quit, "a second signal waits for nothing")
}

type closingRun []string

func (r *closingRun) Shown() { *r = append(*r, "shown") }
func (r *closingRun) Ends()  { *r = append(*r, "ends") }

func TestClosingService_TellsTheRunOfThePageAndOfEachEnd(t *testing.T) {
	for name, end := range map[string]func(*app.ClosingService){
		"the page has written":  func(s *app.ClosingService) { s.Close() },
		"a signal":              func(s *app.ClosingService) { s.Signal() },
		"a page that is silent": func(s *app.ClosingService) { s.Hold() },
	} {
		t.Run(name, func(t *testing.T) {
			var run closingRun
			s := app.NewClosingService(func(bool) {}, func() {}, app.WithRun(&run))
			assert.Empty(t, run)
			s.Watch()
			assert.True(t, s.Hold())
			assert.Equal(t, closingRun{"shown"}, run, "a close that is held is no end")
			end(s)
			assert.Equal(t, closingRun{"shown", "ends"}, run)
		})
	}
}

func TestClosingService_ASignalEndsAnAppThatIsBeingChangedAtOnce(t *testing.T) {
	asked, quit := 0, 0
	s := app.NewClosingService(func(bool) { asked++ }, func() { quit++ })
	s.Watch()
	s.Changes()
	assert.True(t, s.Hold())

	s.Signal()

	assert.Equal(t, 1, quit)
	assert.Zero(t, asked, "the page wrote what it holds before")
	assert.False(t, s.Hold())
}

func TestClosingService_ACleanQuitIsNotHeld(t *testing.T) {
	asked := 0
	s := app.NewClosingService(func(bool) { asked++ }, func() {}, app.WithCleanQuit())
	s.Watch()
	assert.True(t, s.Hold(), "a page that said nothing yet is asked")
	s.Heard()
	s.Stay()

	s.Unwritten(1, true)
	assert.True(t, s.Hold(), "unwritten writing is written first")
	s.Heard()
	s.Stay()

	s.Unwritten(2, false)
	assert.False(t, s.Hold())
	assert.Equal(t, 2, asked)
}

func TestClosingService_AnOlderWordOfThePageSaysNothing(t *testing.T) {
	s := app.NewClosingService(func(bool) {}, func() {}, app.WithCleanQuit())
	s.Watch()
	s.Unwritten(2, true)
	s.Unwritten(1, false)
	assert.True(t, s.Hold(), "a release that arrives late does not undo the hold after it")
}

func TestClosingService_APageOpenedAgainIsAskedUntilItSays(t *testing.T) {
	s := app.NewClosingService(func(bool) {}, func() {}, app.WithCleanQuit())
	s.Watch()
	s.Unwritten(1, false)
	s.Watch()
	assert.True(t, s.Hold())
}

func TestClosingService_WithoutCleanQuitTheWordOfThePageChangesNothing(t *testing.T) {
	s := app.NewClosingService(func(bool) {}, func() {})
	s.Watch()
	s.Unwritten(1, false)
	assert.True(t, s.Hold())
}
