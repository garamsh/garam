// Package lookpath finds an engine's programs on this PC: in the
// folders a bot's workspace looks them up in where engineprograms names
// the engine's, else in the directories of the app's PATH.
package lookpath

import (
	"os"
	"os/exec"
	"runtime"
	"slices"

	"github.com/garamsh/garam/bot/api/engineprograms"
	"github.com/garamsh/garam/garam-desktop/internal/engine"
)

// Finder is the engine.Finder of this PC.
type Finder struct{}

var _ engine.Finder = Finder{}

// Find implements engine.Finder: command is an executable file in a
// directory of PATH.
func (Finder) Find(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

// Missing implements engine.Finder as the daemon looks for a bot's
// programs.
func (Finder) Missing(harness string) ([]string, bool) {
	return engineprograms.Missing(harness, engineprograms.SystemPath, home()), len(engineprograms.Of(harness)) > 0
}

// Elsewhere implements engine.Finder over the app's PATH and the
// per-user folders below the person's home.
func (Finder) Elsewhere(names []string) bool {
	return engineprograms.Elsewhere(names, home(), os.Getenv("PATH"))
}

// Advice implements engine.Finder. The one engine a bot takes from its
// installer's place that is advised is opencode, on Linux, where a bot's
// sandbox runs.
func (f Finder) Advice(names []string) engine.Advice {
	switch {
	case runtime.GOOS != "linux" || !slices.Contains(names, "opencode"):
		return engine.AdviceNone
	case engineprograms.OpencodeRefused(home()):
		return engine.AdviceReinstall
	case f.Elsewhere(names):
		return engine.AdviceInstall
	}
	return engine.AdviceNone
}

// Opencode is the file of the opencode a bot runs, empty where there is
// none.
func Opencode() string { return engineprograms.Opencode(engineprograms.SystemPath, home()) }

// home is the person's home, empty where it is not known.
func home() string {
	dir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return dir
}
