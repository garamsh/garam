// Package v1alpha1 is version v1alpha1 of garam-bot's daemon local API, interface 12: how a program on
// the same computer reads and drives garam-bot daemon's place over a Unix socket. These are its names,
// its wire types and the socket rules every server applies (Listen, PeerUID). README.md beside this
// file is the normative specification.
//
// The package declares no custom resource: the old form's WorkspaceClass here is read by the daemon
// alone, so controller-gen is told to pass the package by.
//
// +kubebuilder:skip
package v1alpha1

import "time"

// SpecRelease is the release of this version's specification that this package implements (VER-1).
const SpecRelease = "0.72.0"

// Version is this version's name, as discovery answers it (VER-2).
const Version = "v1alpha1"

const (
	// DefaultSocket is the socket's path where none is configured and the environment names no
	// XDG_RUNTIME_DIR, as with a system service (T-2).
	DefaultSocket = "/run/garam-bot-daemon/api.sock"
	// UserDir is the directory of a user's own daemon under $XDG_RUNTIME_DIR, for its sockets, and
	// under $XDG_STATE_HOME, for what it keeps (T-2). Since 0.21.0.
	UserDir = "garam-bot"
	// SocketName is the socket's name in its directory (T-2).
	SocketName = "api.sock"
	// SocketEnv is the environment variable a client takes the socket's path from (T-2).
	SocketEnv = "GARAM_BOT_DAEMON_SOCKET"
	// VersionsPath is discovery's path, the same in every version (VER-2).
	VersionsPath = "/daemon/versions"
	// Prefix begins every other path of this version (T-6).
	Prefix = "/daemon/v1alpha1"
	// MaxBody is the largest request body a server must read (T-7).
	MaxBody = 1 << 20
	// MaxMessageBody is the largest body a message's PUT must read, which carries the message's files
	// (T-7, MSG-10). Since 0.12.0.
	MaxMessageBody = 36 << 20
	// MaxWait is the longest wait a changes request may ask for, and its default (WATCH-4).
	MaxWait = 50
)

// The kinds of interface 1 the objects routes take, beside the old form's.
const (
	KindBot       = "Bot"
	KindWorkspace = "Workspace"
)

// Kinds are the kinds the objects routes take, in the order a list sorts them.
var Kinds = []string{KindBot, KindBotPool, KindWorkspace, KindWorkspaceClass}

// OwnerCluster is the owner of the place's own object (interface 1 OWN-1), never a binding's name.
const OwnerCluster = "cluster"

// Origin is where an object or a binding came from.
type Origin string

const (
	// OriginAPI is a resource written through this API.
	OriginAPI Origin = "api"
	// OriginFile is a resource read from the daemon's declarations directory or configuration.
	OriginFile Origin = "file"
)

// The error codes of T-8's table.
const (
	ErrInvalidRequest         = "invalid_request"
	ErrInvalidObject          = "invalid_object"
	ErrForbiddenPeer          = "forbidden_peer"
	ErrReadOnly               = "read_only"
	ErrNotFound               = "not_found"
	ErrOwnerConflict          = "owner_conflict"
	ErrAlreadyClaimed         = "already_claimed"
	ErrUnknownBinding         = "unknown_binding"
	ErrNamespaceMismatch      = "namespace_mismatch"
	ErrCursorExpired          = "cursor_expired"
	ErrPreconditionFailed     = "precondition_failed"
	ErrRequestTooLarge        = "request_too_large"
	ErrTooManyRequests        = "too_many_requests"
	ErrTemporarilyUnavailable = "temporarily_unavailable"
	ErrLoginInProgress        = "login_in_progress"
	ErrLoginNotWaiting        = "login_not_waiting"
	ErrMessageHeld            = "message_held"
	ErrMessageNotDone         = "message_not_done"
	ErrLoginForbidden         = "login_forbidden"
	ErrToolForbidden          = "tool_forbidden"
	ErrToolNotDeclared        = "tool_not_declared"
	ErrNoHome                 = "no_home"
	ErrWorkspaceStopped       = "workspace_stopped"
	ErrMemoryTooLarge         = "memory_too_large"
	ErrMemoryForbidden        = "memory_forbidden"
	ErrMemoryChanged          = "memory_changed"
	ErrScreenForbidden        = "screen_forbidden"
	ErrScreenHeld             = "screen_held"
	ErrScreenNotHeld          = "screen_not_held"
	ErrScreenStopped          = "screen_stopped"
	ErrBotBusy                = "bot_busy"
	ErrFoldersForbidden       = "folders_forbidden"
	ErrStepsForbidden         = "steps_forbidden"
	ErrTrashUnavailable       = "trash_unavailable"
	// ErrFolderMounted is a folder with something mounted inside it (DIR-4).
	ErrFolderMounted = "folder_mounted"
)

// ForbidAnnotation is the annotation of a Bot's declaration that lists, comma separated, the connectors
// the place's tool-call decision forbids it, and ScreenConnector the one the browser target is decided by
// (SCREEN-11). The desktop writes it as it narrows the declaration.
const (
	ForbidAnnotation = "bot.garam.sh/tool-call-forbidden"
	ScreenConnector  = "screen-browser"
)

// SandboxAnnotation is the annotation of a Bot's declaration that says, by any value but "false", that
// the Bot has no workspace a provider runs with no sandbox (OBJ-10). Since 0.29.0.
const SandboxAnnotation = "bot.garam.sh/sandbox-required"

// ConditionAvailable is a Bot's condition that STA-2 of interface 1 sets, and ReasonStopped the reason
// a stopped Bot carries (STOP-3). ReasonSandboxRequired is that of a Bot whose workspace would run with
// no sandbox (OBJ-10), since 0.29.0.
const (
	ConditionAvailable    = "Available"
	ReasonStopped         = "Stopped"
	ReasonSandboxRequired = "SandboxRequired"
)

// A finished task's outcomes (ACT-4). The enumeration is open (VER-5).
const (
	OutcomeDone      = "done"
	OutcomeFailed    = "failed"
	OutcomeCancelled = "cancelled"
)

// A message's states (MSG-3), and the most bytes of a result (MSG-5).
const (
	MessageWaiting = "waiting"
	MessageDone    = "done"
	MaxResult      = 1 << 20
)

// The bounds of the tools a client serves a Bot (TOOLS-1, CALL-3, CALL-5 to CALL-9, CALL-11).
const (
	MaxTools = 128
	// MaxInstructions is the most bytes of a list's instructions (TOOLS-6).
	MaxInstructions  = 8 << 10
	MaxToolPayload   = 1 << 20
	MaxOpenToolCalls = 16
	ToolClaimWindow  = 5 * time.Second
	// ToolHandoverWindow is how long a call waits for the client that serves next (CALL-11).
	ToolHandoverWindow = time.Minute
	ToolCallTimeout    = 2 * time.Minute
	MaxToolCallsWait   = 50
)

// The codes of a tool error the harness is answered (CALL-8). The enumeration is open (VER-5).
const (
	ToolErrNoClient     = "no_client"
	ToolErrTimedOut     = "timed_out"
	ToolErrTooManyCalls = "too_many_calls"
	ToolErrNoTask       = "no_task"
	ToolErrTooLarge     = "too_large"
	ToolErrBotDeleted   = "bot_deleted"
)

// ToolCallsPath is the path, below Prefix, a client polls for calls (CALL-3).
const ToolCallsPath = "/toolcalls"

// ToolHandoverPath is the path, below Prefix, a client says at that another serves the tools next (CALL-11).
const ToolHandoverPath = ToolCallsPath + "/handover"

// The modes of a stop (STOP-5).
const (
	StopNow          = "now"
	StopAfterCurrent = "after-current"
)

// The bounds of a Bot's activity (ACT-3 to ACT-5).
const (
	MaxSummary   = 200
	MaxLinks     = 10
	MaxLinkURL   = 2048
	MaxFinished  = 200
	FinishedKept = 24 * time.Hour
)

// The bounds of a Bot's items (ACT-9 to ACT-11): the items held for each Bot, the steps held for each
// item, and the characters of a step. An ended item is kept for FinishedKept. Since 0.19.0.
const (
	MaxItems     = 200
	MaxItemSteps = 50
	MaxStep      = 128
)

// The windows of an account's usage limits (ACCT-9), an open enumeration (VER-5), and the most limits an
// account's usage names. Since 0.31.0.
const (
	UsageFiveHour = "fiveHour"
	UsageWeek     = "week"
	// UsageMonth is thirty days. Since 0.51.0.
	UsageMonth = "month"

	MaxUsageLimits = 16
)

// ItemRunning is the state of an item that has not ended (ACT-9); an ended item's state is its
// outcome. The enumeration is open (VER-5). Since 0.19.0.
const ItemRunning = "running"

// The registration states (REG-1). The enumeration is open (VER-5).
const (
	RegistrationPending    = "Pending"
	RegistrationClaimed    = "Claimed"
	RegistrationRegistered = "Registered"
	RegistrationFailed     = "Failed"
	RegistrationExpired    = "Expired"
)

// The change types of the watch feed (WATCH-2). The enumeration is open (VER-5).
const (
	ChangePlace        = "place"
	ChangeObject       = "object"
	ChangeWorkspace    = "workspace"
	ChangeBinding      = "binding"
	ChangeRegistration = "registration"
	ChangeLogin        = "login"
)

// The states of a login (LOGIN-2). The enumeration is open (VER-5). Since 0.23.0 a daemon reads no
// login and answers LoginUnknown alone; the others are what a daemon of an earlier release found.
const (
	LoginLoggedIn = "loggedIn"
	LoginMissing  = "missing"
	LoginExpired  = "expired"
	LoginUnknown  = "unknown"
	// LoginNotInstalled is a place where the engine's own command is not found. Since 0.26.0.
	LoginNotInstalled = "notInstalled"
	// LoginUnsupported is an engine whose installed version takes no login the place keeps for it.
	// Since 0.29.0.
	LoginUnsupported = "unsupported"
	// AccountMissing is an account whose engine reports no login in it (ACCT-1). Since 0.26.0.
	AccountMissing = "missing"
)

// What the person is asked about an account's login (ACCT-6). The enumeration is open (VER-5). Since
// 0.28.0.
const (
	SignInNeeded      = "needed"
	SignInMayBeNeeded = "mayBeNeeded"
)

// The kinds of a login's change (ACCT-7). The enumeration is open (VER-5). Since 0.28.0.
const (
	LoginChangeSignedIn = "signedIn"
	LoginChangeRenewed  = "renewed"
	LoginChangeGone     = "gone"
	LoginChangeReplaced = "replaced"
)

// The reasons of a message (MSG-12). The enumeration is open (VER-5). Since 0.28.0.
const (
	ReasonSignInNeeded = "signInNeeded"
	ReasonSignInLost   = "signInLost"
	// ReasonModelKeysUnlisted, ReasonModelKeyMissing and ReasonModelKeyRefused are those of a Bot that
	// waits for its model key. Since 0.29.0.
	ReasonModelKeysUnlisted = "modelKeysUnlisted"
	ReasonModelKeyMissing   = "modelKeyMissing"
	ReasonModelKeyRefused   = "modelKeyRefused"
	// ReasonNoModelKey is that of a Bot that was given no model key and has no login to run on in its
	// place. Since 0.30.0.
	ReasonNoModelKey = "noModelKey"
	// ReasonEngineUnanswered is that of a Bot that waits for its engine, which has not said for long whose
	// the login is. Since 0.30.0.
	ReasonEngineUnanswered = "engineUnanswered"
	// ReasonUsageLimit is that of a Bot whose accounts all rest at a usage limit. Since 0.33.0.
	ReasonUsageLimit = "usageLimit"
	// ReasonBalanceEmpty is that of a task that failed as its engine said the key's balance is spent.
	// Since 0.42.0.
	ReasonBalanceEmpty = "balanceEmpty"
	// ReasonCredentialRefused is that of a task that failed as the provider refused the credential its
	// engine runs on, a model key's or a login's. Since 0.52.0.
	ReasonCredentialRefused = "credentialRefused"
	// ReasonPlanNotPersonal is that of a confined Bot none of whose accounts is on a personal plan, and
	// ReasonEngineManaged that of one at a PC whose administrator set its engine up. Since 0.36.0.
	ReasonPlanNotPersonal = "planNotPersonal"
	ReasonEngineManaged   = "engineManaged"
	// ReasonEngineNotConfined is that of a confined Bot whose engine confines none. Since 0.36.0.
	ReasonEngineNotConfined = "engineNotConfined"
	// ReasonNoSandbox is that of a message for a sandbox alone whose Bot's workspace has none (MSG-17).
	// Since 0.53.0.
	ReasonNoSandbox = "noSandbox"
	// ReasonGitHubNotHeld is that of a message given with githubRefused whose Bot's workspace cannot
	// keep its task from GitHub (MSG-20).
	ReasonGitHubNotHeld = "githubNotHeld"
	// ReasonOutOfMemory is that of a task that failed as its conversation was ended for memory (MSG-18).
	// Since 0.55.0.
	ReasonOutOfMemory = "outOfMemory"
	// ReasonIsolationRefused is that of a Bot whose owner turned its isolation off at a place that fetches
	// engines, which runs no Bot so (ENGINE-7). Since 0.68.0.
	ReasonIsolationRefused = "isolationRefused"
)

// The reasons of a provider's workspaces with no limit (PLACE-3). The enumeration is open (VER-5).
// Since 0.55.0.
const (
	// UnlimitedNoRunnerUnit is a Bot's work that runs in no unit of its own.
	UnlimitedNoRunnerUnit = "noRunnerUnit"
	// UnlimitedNotDelegated is a unit of a Bot that is given no control group of its own to divide.
	UnlimitedNotDelegated = "notDelegated"
	// UnlimitedNoMemoryController is a service manager that is given no memory controller.
	UnlimitedNoMemoryController = "noMemoryController"
	// UnlimitedNotInBotsSlice is units of Bots that do not stand under their slice, so that all Bots
	// together have no limit while each has one.
	UnlimitedNotInBotsSlice = "notInBotsSlice"
	// UnlimitedRefused is a limit the system refused, or one that could not be asked for.
	UnlimitedRefused = "refused"
)

// The auth kinds of a Bot (OBJ-9). The enumeration is open (VER-5).
const (
	AuthKindSubscription = "subscription"
	AuthKindAPIKey       = "apiKey"
)

// The states of a login session (LOGIN-3). The enumeration is open (VER-5).
const (
	SessionStarting       = "starting"
	SessionWaitingForCode = "waitingForCode"
	SessionVerifying      = "verifying"
	SessionSucceeded      = "succeeded"
	SessionFailed         = "failed"
	SessionCancelled      = "cancelled"
	SessionExpired        = "expired"
)

// The reasons of a login session that failed (LOGIN-3). The enumeration is open (VER-5). Since 0.30.0.
const (
	SessionCodeRefused = "codeRefused"
	SessionTimedOut    = "timedOut"
	// SessionUnsupported is since 0.45.0.
	SessionUnsupported = "unsupported"
)

// The bounds of a login session (LOGIN-4 to LOGIN-8).
const (
	// MaxLoginURL bounds a session's url (LOGIN-5).
	MaxLoginURL = 4096
	// MaxLoginCode bounds a session's code (LOGIN-6).
	MaxLoginCode = 1024
	// SessionHeld is the longest a start or a code is held for its answer (LOGIN-4, LOGIN-6).
	SessionHeld = 60 * time.Second
	// CodeWait is how long a session waits for its code (LOGIN-8).
	CodeWait = 10 * time.Minute
	// CheckEvery is the longest between two checks of a login (LOGIN-2).
	CheckEvery = 15 * time.Minute
)

// IssuerPrefix begins a place credential's iss, which ends in the place's id (CRED-2).
const IssuerPrefix = "urn:garam-bot:place:"
