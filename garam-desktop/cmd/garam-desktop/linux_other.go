//go:build (!darwin || !cgo) && !windows

package main

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// thisMac says that this system holds no Linux of garam's.
func thisMac(context.Context) (mac, app.NoBots, string, error) {
	return mac{}, app.NoBotsNotYet, "", nil
}
