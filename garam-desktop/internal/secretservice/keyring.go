// Package secretservice is the app's one way into the system's own store
// of secrets: the Secret Service keyring on Linux, the Keychain on macOS
// and, on Windows, files locked with DPAPI. Every system answers the
// same functions, and the callers hold no code of their own for any of
// them (ADR-0477).
package secretservice

import (
	"errors"
	"sync"

	"github.com/garamsh/garam/lib/errorx"
)

// service names what the app keeps: the Secret Service attribute, the
// Keychain's service and DPAPI's entropy, each beside the reference.
const service = "garam-desktop"

var (
	// ErrNoKeyring is a Linux computer where no Secret Service answers.
	ErrNoKeyring = errorx.New(errorx.KindUnavailable, "no Secret Service keyring answers")
	// ErrNotFound is a reference the keyring holds no value under.
	ErrNotFound = errorx.New(errorx.KindNotFound, "the keyring holds no value under the reference")
	// ErrUnreadable is a value that is kept and cannot be opened, as one
	// Windows locked before the account's password was reset.
	ErrUnreadable = errorx.New(errorx.KindFailedPrecondition, "the value kept under the reference cannot be opened")
)

// Reader returns read for one that reads again and again. Where no
// Secret Service has answered yet, its first ErrNoKeyring is final and
// read is not called again, as each call on a computer with no session
// bus starts dbus-launch. Once one has answered, its going away is an
// error of another kind.
func Reader(read func() (bool, error)) func() (bool, error) {
	var mu sync.Mutex
	var answered, none bool
	return func() (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		if none {
			return false, ErrNoKeyring
		}
		locked, err := read()
		switch {
		case err == nil:
			answered = true
		case errors.Is(err, ErrNoKeyring) && answered:
			return false, errorx.New(errorx.KindUnavailable, "the Secret Service keyring stopped answering")
		case errors.Is(err, ErrNoKeyring):
			none = true
		}
		return locked, err
	}
}
