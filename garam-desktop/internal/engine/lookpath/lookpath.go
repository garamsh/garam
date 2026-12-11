// Package lookpath finds an engine's program in the directories of the
// app's PATH, as the host sandbox finds a harness's on the host.
package lookpath

import (
	"os/exec"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
)

// Finder is the engine.Finder over PATH.
type Finder struct{}

var _ engine.Finder = Finder{}

// Find implements engine.Finder: command is an executable file in a
// directory of PATH.
func (Finder) Find(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}
