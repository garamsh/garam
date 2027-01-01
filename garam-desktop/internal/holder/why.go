package holder

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

// Why is why a holder ended, which it leaves for the app: the app is
// another process.
type Why string

// The reasons a holder ends for that the app tells apart.
const (
	WhyNone Why = ""
	// WhyOtherKey is a disk of the logins of another key (ErrOtherKey).
	WhyOtherKey Why = "otherKey"
	// WhyUnverified is a system that is not the one that was signed.
	WhyUnverified Why = "unverified"
	// WhySpace is a disk of the PC that is full.
	WhySpace Why = "space"
	// WhyAppTooOld is a system that a newer app runs.
	WhyAppTooOld Why = "appTooOld"
	// WhyNotStarted is a Linux that did not start, or stopped on its own.
	WhyNotStarted Why = "notStarted"
)

// why is the reason of what Program.Run ended with.
func why(err error) Why {
	switch {
	case err == nil, errors.Is(err, bridge.ErrRuns):
		return WhyNone
	case errors.Is(err, ErrOtherKey):
		return WhyOtherKey
	case errors.Is(err, update.ErrSpace):
		return WhySpace
	case errors.Is(err, update.ErrAppTooOld):
		return WhyAppTooOld
	case errors.Is(err, update.ErrChanged):
		return WhyUnverified
	}
	return WhyNotStarted
}

// Say keeps at path why a holder ended with err. Where it was told to end,
// err is nil and nothing is kept.
func Say(path string, err error) error {
	// What the one that runs left stays as it is.
	if errors.Is(err, bridge.ErrRuns) {
		return nil
	}
	if said := why(err); said != WhyNone {
		return os.WriteFile(path, []byte(said), 0o600)
	}
	return Unsay(path)
}

// Unsay has nothing kept at path, as where a holder starts.
func Unsay(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Said is what was kept at path. What is none of the reasons reads as
// WhyNotStarted.
func Said(path string) Why {
	f, err := os.Open(path) //nolint:gosec // in the folder of the disks
	if err != nil {
		return WhyNone
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, 64))
	if err != nil {
		return WhyNone
	}
	switch said := Why(strings.TrimSpace(string(content))); said {
	case WhyNone, WhyOtherKey, WhyUnverified, WhySpace, WhyAppTooOld, WhyNotStarted:
		return said
	}
	return WhyNotStarted
}

// Told says whether the app learns of err from elsewhere than the
// holder's exit: by a reason Say kept, or by the holder that runs. One
// that ends so ends well, for macOS starts a login item again that did
// not.
func Told(err error) bool { return errors.Is(err, bridge.ErrRuns) || why(err) != WhyNone }
