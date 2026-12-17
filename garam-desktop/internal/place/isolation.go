package place

// Gap is a way a bot's workspace can still reach what belongs to
// another principal, which the hub and the daemon cannot close
// (ADR-0253).
type Gap string

// The gaps a workspace kind leaves.
const (
	// GapSharedKernel is a workspace that shares the host's kernel with
	// every other workspace of the PC, so a kernel flaw reaches across.
	GapSharedKernel Gap = "shared-kernel"
	// GapDeveloperMode is the host sandbox run with no sandbox: the
	// workspace sees the host's files, other bots' folders included.
	GapDeveloperMode Gap = "developer-mode"
	// GapShellReadsLogin is the host sandbox's engine, whose shell shares
	// the engine's sandbox: neither Claude Code's Bash sandbox nor
	// opencode's can run inside it, so the shell reads the PC's login
	// folder (bot ADR 0099).
	GapShellReadsLogin Gap = "shell-reads-login"
	// GapUnknown is a daemon whose release does not say whether the host
	// sandbox is in developer mode, so the sandbox cannot be vouched for.
	GapUnknown Gap = "developer-mode-unknown"
)

// Isolation is how far a bot's workspace is held apart from the others
// of the PC, as the status of the bot shows it. It is shown and never
// refuses anything (garam#2481, comment 7654545498, point 6).
type Isolation struct {
	// Kind is the kind of workspace the bot works in.
	Kind WorkspaceKind `json:"kind"`
	// Isolated is whether the workspace is a microVM of its own.
	Isolated bool `json:"isolated"`
	// OwnWorkspaceOnly is whether the workspace is given its own folder
	// alone, so no path of another bot's is there to open. It is false
	// where a Gap says the host's files are open to it, and where the
	// daemon does not say, since it is then not vouched for.
	OwnWorkspaceOnly bool `json:"ownWorkspaceOnly"`
	// Gaps are what the PC cannot close, empty where there are none.
	Gaps []Gap `json:"gaps"`
}

// IsolationOf is the isolation of a bot of kind k on the PC whose
// daemon says d. A daemon not read at all is passed as the zero value,
// which leaves the host sandbox's developer mode unknown.
func IsolationOf(k WorkspaceKind, d DaemonStatus) Isolation {
	is := Isolation{Kind: k, Gaps: []Gap{}, OwnWorkspaceOnly: true}
	switch k {
	case KindMvmd:
		is.Isolated = true
	case KindContainer:
		is.Gaps = append(is.Gaps, GapSharedKernel)
	default:
		is.Gaps = append(is.Gaps, GapSharedKernel, GapShellReadsLogin)
		switch {
		case !d.DeveloperModeKnown:
			is.Gaps = append(is.Gaps, GapUnknown)
			is.OwnWorkspaceOnly = false
		case d.DeveloperMode:
			is.Gaps = append(is.Gaps, GapDeveloperMode)
			is.OwnWorkspaceOnly = false
		}
	}

	return is
}
