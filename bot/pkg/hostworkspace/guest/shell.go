package guest

import (
	"os/exec"
	"regexp"
	"time"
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
	// commandScore is what the kernel adds to a command's chance to be
	// ended for memory, above the conversation's (decision 15).
	commandScore = "700"
)

// BigName is what a command puts before another to run it as a big one,
// found in BigDir, which a sandbox whose commands have groups holds on its
// PATH (garam ADR-0469 decision 7).
const (
	BigName = "garam-big"
	BigDir  = "/.garam/bin"
)

// BigMovedName is the name the program runs itself by to run one command
// in a big group, and so to call MovedBig.
const BigMovedName = ShellPath + "-moved-big"

// JoinName is the name the program runs itself by to join the
// conversation's group and then become a command, and so to call Joined
// (garam ADR-0472).
const JoinName = ShellPath + "-join"

// InConversation has cmd join the conversation's group before it becomes
// its program: what keeps a workspace runs outside that group, so that its
// limit ends none of it. helper is the path of this program. A command
// whose program was not found is left as it is, to fail as it would.
func InConversation(cmd *exec.Cmd, helper string) {
	if cmd.Err != nil {
		return
	}
	cmd.Args = append([]string{JoinName, cmd.Path}, cmd.Args[1:]...)
	cmd.Path = helper
}

// What a caller says of its command on the runner's socket, and what the
// runner answers, a line each.
const (
	AskNow  = "now"
	AskWait = "wait"
	AskBig  = "big"
	// AskJoin asks to join the conversation's group, and nothing else.
	AskJoin = "join"

	// SayOwn has the command take a process group of its own: the runner
	// ends what is left of it should the parent be ended (ADR-0471).
	SayOwn   = "own"
	SayGo    = "go"
	SayNo    = "no "
	SayWords = "say "
)

// moveWait is how long a command waits to be moved before it runs where it
// is, under the conversation's smaller limit.
const moveWait = 5 * time.Second

// exitNoRoom is the exit code of a command that was not run for lack of
// room, that of a failure to be tried again.
const exitNoRoom = 75

// roomWait is how long a command waits for the answer to what it said,
// past the longest the daemon keeps it waiting.
var roomWait = map[string]time.Duration{AskWait: 2 * time.Minute, AskBig: 31 * time.Minute}

// shellTool is how a line of the engine's shell tool begins, for Claude
// Code by reading its shell snapshot (garam ADR-0469 decision 9).
var shellTool = regexp.MustCompile(`^source \S*/shell-snapshots/snapshot-`)
