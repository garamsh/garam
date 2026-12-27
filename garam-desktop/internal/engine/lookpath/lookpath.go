// Package lookpath finds an engine's programs on this PC: in the
// folders a bot's workspace looks them up in where engineprograms names
// the engine's, else in the directories of the app's PATH.
package lookpath

import (
	"os"
	"os/exec"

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

// Missing implements engine.Finder over the system's paths.
func (Finder) Missing(harness string) ([]string, bool) {
	return engineprograms.Missing(harness, engineprograms.SystemPath), len(engineprograms.Of(harness)) > 0
}

// Elsewhere implements engine.Finder over the app's PATH and the
// per-user folders below the person's home.
func (Finder) Elsewhere(names []string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return engineprograms.Elsewhere(names, home, os.Getenv("PATH"))
}
