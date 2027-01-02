//go:build darwin && cgo

package main

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/localauth"
)

// macConfirmer asks by Touch ID or the Mac's login password.
func macConfirmer(speech *app.Speech) remote.Confirmer {
	return localauth.New(func(ctx context.Context) string { return string(speech.Tongue(ctx)) })
}
