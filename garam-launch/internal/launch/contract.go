package launch

import "time"

// EnvPrefix begins the name of each variable below.
const EnvPrefix = "GARAM_LAUNCH_"

// What a program that was started learns from its environment, and takes
// out of it before it starts another. The app and the daemon each read
// these by themselves, as desktop-update.md §A version that does not
// start says: bot/ imports nothing of garam.
const (
	// EnvRun is the folder the program leaves its marks in.
	EnvRun = "GARAM_LAUNCH_RUN"
	// EnvTool is the launcher to call with `settle` once it has passed.
	EnvTool = "GARAM_LAUNCH_TOOL"
	// EnvTrial is how many seconds the version has to run on yet, where
	// it is on trial.
	EnvTrial = "GARAM_LAUNCH_TRIAL"
	// EnvWasReady is set where a version on trial was ready before.
	EnvWasReady = "GARAM_LAUNCH_WAS_READY"
	// EnvBefore and EnvBeforeDir are the version before a daemon on trial
	// and its folder, whose runners it goes on starting.
	EnvBefore    = "GARAM_LAUNCH_BEFORE"
	EnvBeforeDir = "GARAM_LAUNCH_BEFORE_DIR"
	// EnvJoins is set for an app that is opened while another runs. That
	// one writes the data, so this one opens none: it hands over to it,
	// or says on the screen that it cannot.
	EnvJoins = "GARAM_LAUNCH_JOINS"
)

// What an app that is replaced by a press tells the launcher it starts,
// which passes both on (desktop-update.md §The button).
const (
	// EnvHandover is the descriptor of the app's end of the pair by which
	// it hands its window over. That the starting process goes on for a
	// while is then no reason to join it.
	EnvHandover = "GARAM_HANDOVER"
	// EnvUndoes is a version that was started before this start and did
	// not show itself: this one failure undoes it.
	EnvUndoes = "GARAM_HANDOVER_UNDOES"
)

// Begins is what the launcher says over that pair as it becomes the
// app: its copy of the data, which takes as long as the data is large,
// counts for nothing in how long the version took to show itself.
const Begins = `{"begins":true}` + "\n"

// The marks of a run, files in its folder. Each reaches the disk before
// the program goes on.
const (
	// markReady is made once the program is ready, before it begins what
	// it does in the background.
	markReady = "ready"
	// markPassed is made once it ran for what was left of its trial.
	markPassed = "passed"
	// markEnded is made as the program was told to end, and holds for how
	// many seconds it had run.
	markEnded = "ended"
)

const (
	// trialTime is how long a version runs in all before it has passed.
	trialTime = 10 * time.Minute
	// badEnds is how many bad ends undo a version on trial.
	badEnds = 2
	// slowStart is from when a program that was told to end and never was
	// ready counts as one that does not start: systemd tells a daemon that
	// is not ready within its 30 seconds to end, and a person closes an
	// app that shows no window.
	slowStart = 20 * time.Second
)

const (
	dirMode  = 0o700
	fileMode = 0o600
	// toolName is the launcher itself, for its own verbs.
	toolName = "garam-launch"
)
