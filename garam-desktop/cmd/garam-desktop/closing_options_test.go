package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

func TestClosingOptions_MacAloneLetsACleanQuitThrough(t *testing.T) {
	for goos, held := range map[string]bool{"darwin": false, "linux": true, "windows": true} {
		s := app.NewClosingService(func(bool) {}, func() {}, closingOptions(goos)...)
		s.Watch()
		s.Unwritten(1, false)
		assert.Equal(t, held, s.Hold(), goos)
	}
}
