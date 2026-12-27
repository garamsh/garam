package guest

import (
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// Where a sandbox whose commands each have a control group of their own
// shows what moves them (garam ADR-0469 decision 2).
const (
	// ShellPath is where the helper is shown to be put before every command
	// of an engine. Run by that path, the program calls Shell.
	ShellPath = "/.garam/shell"
	// MoveDir is the folder of the runner's socket, read-only.
	MoveDir = "/run/garam-limits"
)

const (
	// MovedName is the name the program runs itself by to run one line in a
	// group of its own, and so to call Moved.
	MovedName = ShellPath + "-moved"
	// CommandTmp is where a command's temporary files go, on disk in the
	// Bot's data and not in the sandbox's /tmp, which is memory (garam
	// ADR-0469 decision 18). The provider empties it as a sandbox starts.
	CommandTmp = v1alpha1.DataPath + "/.command-tmp"
	// commandScore is what the kernel adds to a command's chance to be
	// ended for memory, above the conversation's (decision 15).
	commandScore = "700"
)

// moveWait is how long a command waits to be moved before it runs where it
// is, under the conversation's smaller limit.
const moveWait = 5 * time.Second
