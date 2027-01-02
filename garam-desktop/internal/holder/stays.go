package holder

import (
	"errors"
	"io/fs"
	"os"
	"slices"
)

// ByApp is the argument the app gives a holder it opens. One that macOS
// starts as the login item is given none.
const ByApp = "--by-app"

// Stays says whether a holder that was started with args is to hold the
// Linux at all, before it makes or opens anything: not while all of it is
// being removed, the file removing, and not at sign-in where the person
// turned that off, the file off. A file that cannot be looked at counts
// as there.
func Stays(args []string, removing, off string) bool {
	there := func(path string) bool {
		_, err := os.Lstat(path)
		return !errors.Is(err, fs.ErrNotExist)
	}
	return !there(removing) && (slices.Contains(args, ByApp) || !there(off))
}

// HeldName is the file among the disks of a Windows PC that its holder
// locks while the Linux runs: a distribution's own disk does not say.
const HeldName = "holder.held"
