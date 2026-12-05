package app

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// MaxAppKeys is how many public keys a registered app holds at once:
// the one it signs with and its successor while one is rotated in.
const MaxAppKeys = 2

// InstallationTokenPrefix opens a token of an installation, so a
// scanner recognises one.
const InstallationTokenPrefix = "garam_it_"

// The sentinels of the app keys.
var (
	ErrTooManyAppKeys = errorx.New(errorx.KindFailedPrecondition, "the app holds two keys")
	ErrAppKeyHeld     = errorx.New(errorx.KindAlreadyExists, "the app holds this key")
	ErrAppKeyNotFound = errorx.New(errorx.KindNotFound, "app key not found")
)

// AppKey is a public key a registered app's owner set. garam never
// holds its private half.
type AppKey struct {
	KID       string
	CreatedAt time.Time
}
