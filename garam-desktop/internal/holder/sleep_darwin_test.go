package holder

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaid_HasThePCWaitForWhatComesBeforeItsSleep(t *testing.T) {
	for name, c := range map[string]struct {
		message uint32
		want    []string
	}{
		"it asks whether it may":   {canSleep, []string{"allow"}},
		"it is about to":           {willSleep, []string{"will", "allow"}},
		"it has woken":             {hasWoken, []string{"woke"}},
		"its parts are waking yet": {0xe0000320, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var saw []string
			see := func(what string) func() { return func() { saw = append(saw, what) } }
			said(c.message, see("will"), see("woke"), see("allow"))
			assert.Equal(t, c.want, saw)
		})
	}
	assert.NotPanics(t, func() {
		said(willSleep, nil, nil, func() {})
		said(hasWoken, nil, nil, func() {})
	}, "one that came as the holder stopped asking")
}

func TestSleeps_IsToldByMacOSOneAtATimeAndAgain(t *testing.T) {
	for range 2 {
		stop, err := Sleeps(func() {}, func() {})
		require.NoError(t, err)
		_, err = Sleeps(func() {}, func() {})
		require.ErrorContains(t, err, "another does")
		stop()
	}
}
