//go:build !darwin || !cgo

package main

import (
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
)

// macConfirmer is nil: this build holds no way to ask at a Mac.
func macConfirmer(*app.Speech) remote.Confirmer { return nil }
