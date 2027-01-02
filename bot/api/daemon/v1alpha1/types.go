package v1alpha1

import (
	"encoding/json"
	"time"
)

// Error is an error answer's body (T-8).
type Error struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// Versions is discovery's answer (VER-2).
type Versions struct {
	Versions    []ServedVersion `json:"versions"`
	Daemon      DaemonInfo      `json:"daemon"`
	Declaration DeclarationInfo `json:"declaration"`
}

// ServedVersion is one version a daemon serves, of this API or of interface 1, and its release.
type ServedVersion struct {
	Version     string `json:"version"`
	SpecRelease string `json:"specRelease"`
}

// DaemonInfo is the daemon's own build.
type DaemonInfo struct {
	Version string `json:"version"`
}

// DeclarationInfo is interface 1 as the daemon reads it (VER-4).
type DeclarationInfo struct {
	Versions []ServedVersion `json:"versions"`
}

// Place is the place's answer (PLACE-1).
type Place struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Namespace string     `json:"namespace"`
	Providers []Provider `json:"providers"`
	Host      Host       `json:"host"`
	// DeveloperMode is whether any workspace of the host sandbox runs with no sandbox (PLACE-2). It is
	// written whatever it is, so a client that reads false from a daemon that serves an earlier
	// release has to require 0.14.0 first. Since 0.14.0.
	DeveloperMode bool `json:"developerMode"`
	// BotsMemory is the limit of the memory of all Bots together, absent where the place holds them
	// to none (PLACE-4). Since 0.56.0.
	BotsMemory *BotsMemory `json:"botsMemory,omitempty"`
}

// BotsMemory is the limit of the memory of all Bots together and what it may be set to (PLACE-4).
// Since 0.56.0.
type BotsMemory struct {
	LimitBytes   uint64 `json:"limitBytes"`
	DefaultBytes uint64 `json:"defaultBytes"`
	MinBytes     uint64 `json:"minBytes"`
	MaxBytes     uint64 `json:"maxBytes"`
}

// BotsMemoryWrite is the body that sets BotsMemory (PLACE-4). Since 0.56.0.
type BotsMemoryWrite struct {
	// LimitBytes is the new limit, 0 for the place's own number again.
	LimitBytes *uint64 `json:"limitBytes"`
}

// The place kinds. The enumeration is open (VER-5).
const (
	PlacePC = "pc"
)

// Provider is one interface 3 provider of the place.
type Provider struct {
	Name    string `json:"name"`
	Ready   bool   `json:"ready"`
	Message string `json:"message,omitempty"`
	// Unlimited says why the provider's workspaces, or some of them, run with no limit on their memory
	// and CPU, and is empty where they are limited or the provider limits none here (PLACE-3). Since
	// 0.54.0.
	Unlimited string `json:"unlimited,omitempty"`
	// UnlimitedReason is the kind of why Unlimited says, for a client to word by itself, and present
	// where Unlimited is (PLACE-3). Since 0.55.0.
	UnlimitedReason string `json:"unlimitedReason,omitempty"`
}

// Host is the host child as the place answers it.
type Host struct {
	State    string    `json:"state"`
	Instance string    `json:"instance,omitempty"`
	Since    time.Time `json:"since"`
	Message  string    `json:"message,omitempty"`
}

// The host child's states. The enumeration is open (VER-5).
const (
	HostStarting = "starting"
	HostRunning  = "running"
	HostStopped  = "stopped"
	HostFailed   = "failed"
)

// Entry is one object as a read answers it (OBJ-1). Object is interface 1's file form, kept as raw
// JSON so a client reads members newer than its types.
type Entry struct {
	Object   json.RawMessage `json:"object"`
	Origin   Origin          `json:"origin"`
	Owner    string          `json:"owner"`
	Revision string          `json:"revision"`
	Stopped  bool            `json:"stopped,omitempty"`
	// Stopping and Activity are a Bot's alone, since release 0.2.0.
	Stopping bool      `json:"stopping,omitempty"`
	Activity *Activity `json:"activity,omitempty"`
	// AuthKind is a Bot's alone, since release 0.4.0 (OBJ-9).
	AuthKind string `json:"authKind,omitempty"`
	// ConfinedReason is a Bot's alone (OBJ-11): why a confined Bot with its engine, accounts and keys
	// would do no work, one of the reasons of MSG-12 or ReasonEngineNotConfined, and absent where it
	// would. Since 0.36.0.
	ConfinedReason string `json:"confinedReason,omitempty"`
	// Identity is a Bot's alone (OBJ-12): what the daemon names it by wherever its name cannot, which no
	// other Bot of the place ever holds. Since 0.57.0.
	Identity string `json:"identity,omitempty"`
	// Unisolated is a Bot's alone (OBJ-12): whether its workspaces run with no sandbox because the
	// computer's person turned its isolation off. It stays true, since 0.59.0, until what ran so has
	// ended. Since 0.57.0.
	Unisolated bool `json:"unisolated,omitempty"`
	// Unisolatable is a Bot's alone (OBJ-12): whether its workspaces would run with no sandbox where the
	// computer's person turned its isolation off. Since 0.60.0.
	Unisolatable bool `json:"unisolatable,omitempty"`
	// IsolationOff is a Bot's alone (OBJ-12): whether the choice to turn its isolation off is kept,
	// whether or not it takes effect. Since 0.61.0.
	IsolationOff bool `json:"isolationOff,omitempty"`
	// IsolationChangedAt is a Bot's alone (OBJ-12): when Unisolated last changed, absent where it never
	// was true. Since 0.59.0.
	IsolationChangedAt *time.Time `json:"isolationChangedAt,omitempty"`
}

// Workspace is one workspace of the place (WS-1).
type Workspace struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Class    string `json:"class,omitempty"`
	Phase    string `json:"phase"`
	Reason   string `json:"reason,omitempty"`
	For      Ref    `json:"for"`
	Holder   string `json:"holder,omitempty"`
	// Version is the version of the daemon's software that runs the workspace, which goes on as it is while
	// the daemon is replaced by another version (WS-3). Since 0.43.0.
	Version string `json:"version,omitempty"`
}

// Ref names an object by kind and name.
type Ref struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// Binding is one controller binding (BIND-1).
type Binding struct {
	Name             string          `json:"name"`
	BotTokenURL      string          `json:"botTokenUrl"`
	MessageSourceURL string          `json:"messageSourceUrl,omitempty"`
	Trust            string          `json:"trust"`
	MessageJWKS      json.RawMessage `json:"messageJwks,omitempty"`
	ToolBrokerURL    string          `json:"toolBrokerUrl,omitempty"`
	Origin           Origin          `json:"origin,omitempty"`
	Revision         string          `json:"revision,omitempty"`
}

// NewRegistration is a registration's create (REG-1).
type NewRegistration struct {
	Controller string `json:"controller"`
	Token      string `json:"token"`
}

// Registration is a registration as every answer but a claim's carries it, without its token (REG-1).
type Registration struct {
	ID         string    `json:"id"`
	Controller string    `json:"controller"`
	State      string    `json:"state"`
	Message    string    `json:"message,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Claimed is a first claim's answer, the one answer that carries the token (REG-4).
type Claimed struct {
	Token string `json:"token"`
}

// Report is a connector's report of a claimed registration (REG-5).
type Report struct {
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
}

// Login is a harness's login at the place (LOGIN-1). No member carries a credential (LOGIN-7).
type Login struct {
	Harness string `json:"harness"`
	State   string `json:"state"`
	// Account and CheckedAt are what a daemon of a release before 0.23.0 found of its login store; a
	// daemon of 0.23.0 reads no login and writes neither (LOGIN-2).
	Account   string        `json:"account,omitempty"`
	CheckedAt *time.Time    `json:"checkedAt,omitempty"`
	Message   string        `json:"message,omitempty"`
	Session   *LoginSession `json:"session,omitempty"`
	// BotSessions lists the session of every Bot whose workspace sign-in the place has started, the
	// running and the latest ended of each, sorted by Bot; absent where none has (LOGIN-12). Since 0.16.0.
	BotSessions []LoginSession `json:"botSessions,omitempty"`
}

// LoginSession is one sign-in to a harness, the latest of its login (LOGIN-3).
type LoginSession struct {
	ID    string `json:"id"`
	State string `json:"state"`
	URL   string `json:"url,omitempty"`
	// UserCode is the code the person types at URL, present only while waitingForCode of a harness
	// whose login is a device sign-in (LOGIN-10). Since 0.9.0.
	UserCode string `json:"userCode,omitempty"`
	// TakesCode says whether the session takes a pasted code (LOGIN-6): true where the engine's
	// login takes one, absent where it takes none, a device sign-in's session included (LOGIN-10),
	// and in the answer of a daemon of a release before 0.24.0. Since 0.24.0.
	TakesCode bool   `json:"takesCode,omitempty"`
	Message   string `json:"message,omitempty"`
	// Reason is why a failed session failed, where a client acts on it: SessionCodeRefused,
	// SessionTimedOut or SessionUnsupported, and absent otherwise. Since 0.30.0.
	Reason    string     `json:"reason,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// Account is the account the session signs in, as the start asked for it: NewAccount for a
	// further account, an account's id to sign that account in again, absent for the engine's own
	// login (ACCT-5). Since 0.11.0.
	Account string `json:"account,omitempty"`
	// Bot is the Bot whose own workspace the session signs in, as the start named it; absent for the
	// place's own sign-in (LOGIN-11). Since 0.15.0.
	Bot string `json:"bot,omitempty"`
}

// NewAccount is the account a session names to add a further account of the engine (ACCT-5).
// Since 0.11.0.
const NewAccount = "new"

// OwnAccount is the account a session names beside OfBot (LOGIN-15). No account has this id, so a daemon
// that does not know OfBot refuses the session, and signs in no login of the place. Since 0.58.0.
const OwnAccount = "own"

// LoginSessionStart is the optional body of the request that starts a session (LOGIN-4, ACCT-5).
// Since 0.11.0.
type LoginSessionStart struct {
	// Account is NewAccount, or the id of a held account to sign in again; empty for the engine's own
	// login.
	Account string `json:"account,omitempty"`
	// Bot is the name of the Bot whose workspace is signed in, for a session of a Claude Code sign-in
	// inside a Bot's workspace (LOGIN-11), and empty otherwise. Account and Bot are not both given.
	// Since 0.15.0.
	Bot string `json:"bot,omitempty"`
	// Method is MethodConsole for a sign-in of a claude-code account to a Claude Console account, or
	// MethodBrowser for a sign-in of codex that the person's browser comes back from, and empty for the
	// engine's usual sign-in. It is given with no Bot. Since 0.45.0.
	Method string `json:"method,omitempty"`
	// OfBot is the name of the Bot whose own login is signed in, which it runs on while it is unisolated
	// and no other Bot runs on (LOGIN-15). Account is OwnAccount with it, and Bot is not given. Since
	// 0.58.0.
	OfBot string `json:"ofBot,omitempty"`
}

// MethodConsole signs claude-code in to a Claude Console account, whose use is billed as the API's, and
// makes no API key (LOGIN-13). Since 0.45.0.
const MethodConsole = "console"

// MethodBrowser signs codex in with the person's browser, which is on the daemon's computer, sent
// straight back to the sign-in (LOGIN-14). Since 0.47.0.
const MethodBrowser = "browser"

// Account is one account of an engine at the place: a login the engine runs on, a subscription or a
// paid API key (ACCT-1). No member carries a credential (LOGIN-7). Since 0.10.0.
type Account struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Kind is subscription or apiKey.
	Kind string `json:"kind"`
	// State is ready, resting (it reached its usage limit) or expired (its provider refused it).
	State string `json:"state"`
	// RestUntil is when a resting account is usable again.
	RestUntil *time.Time `json:"restUntil,omitempty"`
	// RestGuessed is true where no engine named RestUntil, so it is only when the account is tried again.
	// Since 0.42.0.
	RestGuessed bool `json:"restGuessed,omitempty"`
	// SignIn is SignInNeeded or SignInMayBeNeeded, and absent where the person is asked for nothing
	// (ACCT-6). Since 0.28.0.
	SignIn string `json:"signIn,omitempty"`
	// WaitingBots are the Bots that wait for that sign-in, sorted (ACCT-6). Since 0.28.0.
	WaitingBots []string `json:"waitingBots,omitempty"`
	// Usage is what the engine last said of the account's usage limits, each window once, and absent where
	// it said nothing that still holds (ACCT-9). Since 0.31.0.
	Usage []AccountUsage `json:"usage,omitempty"`
	// InUse is true of the one account the harness's Bots run on, but for a Bot whose own list has it not
	// (ACCT-10). Since 0.34.0.
	InUse bool `json:"inUse,omitempty"`
	// Bots are the ones whose next task runs on the account, or waits for it, sorted (ACCT-10). Since 0.34.0.
	Bots []string `json:"bots,omitempty"`
	// Method is MethodConsole where the account is signed in to with it (LOGIN-13), and absent otherwise.
	// Since 0.45.0.
	Method string `json:"method,omitempty"`
	// BotIdentity is the identity (OBJ-12) of the one Bot whose own login this is, and absent of an account
	// of the place (ACCT-12). Since 0.58.0.
	BotIdentity string `json:"botIdentity,omitempty"`
}

// AccountUsage is one of an account's usage limits (ACCT-9). Since 0.31.0.
type AccountUsage struct {
	// Window is UsageFiveHour, UsageWeek or UsageMonth.
	Window string `json:"window"`
	// Percent is how much of it was used, 0 to 100, absent where the engine named none.
	Percent *float64 `json:"percent,omitempty"`
	// Limited is true where the limit was reached.
	Limited bool `json:"limited,omitempty"`
	// ResetsAt is when the window begins anew, absent where the engine named none.
	ResetsAt *time.Time `json:"resetsAt,omitempty"`
	// AsOf is when the engine said so.
	AsOf time.Time `json:"asOf"`
}

// LoginChange is a change of an account's login that the daemon saw (ACCT-7). Since 0.28.0.
type LoginChange struct {
	Account string    `json:"account"`
	Change  string    `json:"change"`
	At      time.Time `json:"at"`
	// Since is when the login was last seen as it was, absent where it was not.
	Since *time.Time `json:"since,omitempty"`
	// Bots ran on the login between Since and At, each of which could have made the change.
	Bots []string `json:"bots,omitempty"`
}

// BotChangeCreated and the two after it are what a BotChange says was done to a Bot object (CHG-1).
const (
	BotChangeCreated = "created"
	BotChangeChanged = "changed"
	BotChangeDeleted = "deleted"
)

// BotChange is a line of the record of changes of Bot objects made through this API (CHG-1). It is for
// reference and proves nothing (CHG-3). It holds no value of any field. Since 0.63.0.
type BotChange struct {
	Bot    string    `json:"bot"`
	Change string    `json:"change"`
	At     time.Time `json:"at"`
	// Count is how many changes the line stands for, and Since when the first was made, where more than one.
	Count int        `json:"count"`
	Since *time.Time `json:"since,omitempty"`
	// Fields are the changed fields of a BotChangeChanged, by their names in the object's schema.
	Fields []string `json:"fields,omitempty"`
	// Owner is the object's owner, UID the account whose process asked, and ByBot the Bot whose run that
	// process is part of, absent where the daemon cannot tell.
	Owner string `json:"owner"`
	UID   *int   `json:"uid,omitempty"`
	ByBot string `json:"byBot,omitempty"`
}

// LeftRecords is a folder that an engine's records of runs before the login folders stayed in (ACCT-8).
// Since 0.28.0.
type LeftRecords struct {
	Folder string `json:"folder"`
	// Account is the account whose folder it was, absent for the person's own.
	Account string `json:"account,omitempty"`
	// Unknown counts the records of no one Bot, and Unread what could not be read.
	Unknown int `json:"unknown,omitempty"`
	Unread  int `json:"unread,omitempty"`
	// LeftBehind, EngineNotes and NotCopied say what else stayed there.
	LeftBehind  bool     `json:"leftBehind,omitempty"`
	EngineNotes bool     `json:"engineNotes,omitempty"`
	NotCopied   []string `json:"notCopied,omitempty"`
}

// AccountOrder is the body that sets the place's order of an engine's accounts (ACCT-2). Since 0.10.0.
type AccountOrder struct {
	Order []string `json:"order"`
}

// AccountInUse is the body that chooses the account the harness's Bots run on (ACCT-10). Since 0.34.0.
type AccountInUse struct {
	Account string `json:"account"`
}

// AccountSwitching says whether a Bot goes on with another account at a usage limit (ACCT-11). Since
// 0.34.0.
type AccountSwitching struct {
	// Auto is true where the Bots of every engine do.
	Auto bool `json:"auto"`
	// Claude says it of claude-code Bots: ClaudeOn, ClaudeOff, or ClaudeUnset where the place was
	// written before 0.48.0 and nothing says yet; none goes on until it is set. Since 0.48.0.
	Claude string `json:"claude,omitempty"`
	// Codex says it of codex Bots. Since 0.48.0.
	Codex bool `json:"codex"`
}

// What AccountSwitching.Claude says. Since 0.48.0.
const (
	ClaudeOn    = "on"
	ClaudeOff   = "off"
	ClaudeUnset = "unset"
)

// AccountSwitchingWrite is the body that sets AccountSwitching (ACCT-11). It names at least one of
// Auto, Claude and Codex. Since 0.48.0, before which the body named Auto alone.
type AccountSwitchingWrite struct {
	// Auto sets every engine's.
	Auto *bool `json:"auto,omitempty"`
	// Claude sets that of claude-code Bots.
	Claude *bool `json:"claude,omitempty"`
	// Codex sets that of codex Bots.
	Codex *bool `json:"codex,omitempty"`
	// IfUnset takes Claude only where nothing has set it.
	IfUnset bool `json:"ifUnset,omitempty"`
}

// AccountLabel is the body that renames an account (ACCT-3). Since 0.10.0.
type AccountLabel struct {
	Label string `json:"label"`
}

// LoginCode is the body that answers a session with the code the person pasted (LOGIN-6).
type LoginCode struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

// List is a list's answer.
type List[T any] struct {
	Items []T `json:"items"`
}

// State is the whole place in one snapshot (WATCH-1).
type State struct {
	Place         Place          `json:"place"`
	Objects       []Entry        `json:"objects"`
	Workspaces    []Workspace    `json:"workspaces"`
	Bindings      []Binding      `json:"bindings"`
	Registrations []Registration `json:"registrations"`
	Logins        []Login        `json:"logins"`
	Cursor        string         `json:"cursor"`
}

// Changes is a changes answer (WATCH-2).
type Changes struct {
	Cursor  string   `json:"cursor"`
	Changes []Change `json:"changes"`
}

// Change is one resource's change: its value now, or its deletion (WATCH-2).
type Change struct {
	Type    string          `json:"type"`
	Key     string          `json:"key"`
	Value   json.RawMessage `json:"value,omitempty"`
	Deleted bool            `json:"deleted,omitempty"`
}

// Activity is what a Bot is doing and has lately done (ACT-2).
type Activity struct {
	Current  *CurrentTask   `json:"current,omitempty"`
	Finished []FinishedTask `json:"finished"`
	// Items are what the Bot's workers and subagents work on, newest first (ACT-9). Absent where the
	// Bot has none. Since 0.19.0.
	Items []WorkItem `json:"items,omitempty"`
}

// WorkItem is one item a worker or subagent of a Bot's task works on (ACT-9). Since 0.19.0.
type WorkItem struct {
	// ID is the item's identifier, the host's, unique among the Bot's items.
	ID string `json:"id"`
	// Summary is one line that names the item, of ACT-3's form.
	Summary string `json:"summary"`
	// State is ItemRunning, or the item's outcome once it ended: done, failed or cancelled. Open.
	State     string     `json:"state"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
	// Steps are the item's steps so far, oldest first, the newest MaxItemSteps alone (ACT-10).
	Steps []string `json:"steps,omitempty"`
}

// CurrentTask is the task in hand.
type CurrentTask struct {
	Summary   string    `json:"summary"`
	StartedAt time.Time `json:"startedAt"`
}

// FinishedTask is one task that ended.
type FinishedTask struct {
	Summary    string    `json:"summary"`
	FinishedAt time.Time `json:"finishedAt"`
	Outcome    string    `json:"outcome"`
	Links      []Link    `json:"links,omitempty"`
}

// Link is one link a task's agent adapter reported (ACT-4).
type Link struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// NewMessage is the body of a message's PUT (MSG-1).
type NewMessage struct {
	Content string `json:"content"`
	// Suggest asks for what the person might say next once the task completes (MSG-14). Since 0.40.0.
	Suggest bool `json:"suggest,omitempty"`
	// Environment is the variables the harness of the message's task is given, by name, each a value
	// the Bot's owner gave the Bot (MSG-9). The daemon holds it in memory alone and never answers it.
	// Since 0.8.0.
	Environment map[string]string `json:"environment,omitempty"`
	// Files are the files the Bot's task is given with the message, each whole (MSG-10). Since 0.12.0.
	Files []MessageFile `json:"files,omitempty"`
	// Conversation names the conversation the message is the next turn of, in the client's own random
	// name; empty, the message is a conversation of its own (MSG-16). Since 0.46.0.
	Conversation string `json:"conversation,omitempty"`
	// Earlier is what was said in the conversation before, which the harness is given where the
	// conversation begins with this message (MSG-16). Since 0.46.0.
	Earlier string `json:"earlier,omitempty"`
	// SandboxOnly has the message's task run in no workspace without a sandbox (MSG-17). Since 0.53.0.
	SandboxOnly bool `json:"sandboxOnly,omitempty"`
	// ScreenConfirmed says that the Bot's owner gave the message themselves at this computer, which
	// confirms the screen's use for its task (MSG-19). Since 0.66.0.
	ScreenConfirmed bool `json:"screenConfirmed,omitempty"`
	// GitHubRefused has every connection to GitHub refused while the message's task runs (MSG-20).
	// Since 0.71.0.
	GitHubRefused bool `json:"githubRefused,omitempty"`
}

// MessageFile is one file a message carries (MSG-10). Data is base64 in JSON.
type MessageFile struct {
	// Name is the file's name: one path component, as CheckFiles says.
	Name string `json:"name"`
	// Type is the file's media type, empty where the client does not know it.
	Type string `json:"type,omitempty"`
	Data []byte `json:"data"`
}

// Message is one message of a Bot (MSG-3). Outcome, Result and DoneAt are of a done message alone, and
// StartedAt of a message whose task began.
type Message struct {
	ID    string `json:"id"`
	State string `json:"state"`
	// Outcome is one of ACT-4's.
	Outcome string    `json:"outcome,omitempty"`
	Result  string    `json:"result,omitempty"`
	GivenAt time.Time `json:"givenAt"`
	// StartedAt is when the Bot's host first began the message's task (MSG-11). Since 0.13.0.
	StartedAt *time.Time `json:"startedAt,omitempty"`
	DoneAt    *time.Time `json:"doneAt,omitempty"`
	// Reason is why the message waits, or why its task failed, where its engine's login is why (MSG-12).
	// Since 0.28.0.
	Reason string `json:"reason,omitempty"`
	// StoppedForMemory says that a command of the message's task was ended for memory, the task going on
	// (MSG-18). Since 0.55.0.
	StoppedForMemory bool `json:"stoppedForMemory,omitempty"`
	// MovedTo is the label of the engine account the Bot had gone on to by itself when the message's task
	// ran (MSG-13). Since 0.35.0.
	MovedTo string `json:"movedTo,omitempty"`
	// Suggestion is what the harness suggests the person says next, of a completed message that asked
	// for it, while the daemon that took it runs: it is kept in memory alone (MSG-14). Since 0.40.0.
	Suggestion string `json:"suggestion,omitempty"`
	// NewsAt is when the place last heard of anything the message's task did (STEPS-5). Since 0.41.0.
	NewsAt *time.Time `json:"newsAt,omitempty"`
	// Restarted says that the task ran again from its start, for what it was running in is gone (MSG-15).
	// Since 0.43.0.
	Restarted bool `json:"restarted,omitempty"`
	// GitHubReached says that a connection to GitHub was opened for the message's task (MSG-20). Since
	// 0.71.0.
	GitHubReached bool `json:"githubReached,omitempty"`
	// ConversationStarted says that the message's conversation began with it: the Bot held nothing of
	// the conversation, or could not continue it (MSG-16). Since 0.46.0.
	ConversationStarted bool `json:"conversationStarted,omitempty"`
}

// MaxForgotten is the most messages one request forgets (MSG-13). Since 0.32.0.
const MaxForgotten = 1000

// ForgetMessages names the messages of a Bot to forget (MSG-13). Since 0.32.0.
type ForgetMessages struct {
	IDs []string `json:"ids"`
}

// MessageForgotten answers messages' forgetting where an engine keeps a record the daemon cannot
// remove (MSG-13). Since 0.32.0.
type MessageForgotten struct {
	// KeptBy is that engine's harness.
	KeptBy string `json:"keptBy"`
	// Missing names the program this place needs to remove the record and has
	// not, empty where that is not why it stays. Since 0.62.0.
	Missing string `json:"missing,omitempty"`
	// Retries is true where the place goes on trying to remove the record. Since
	// 0.62.0.
	Retries bool `json:"retries,omitempty"`
}

// Tool is one MCP tool a Bot's controller-mode entry offers (TOOLS-1).
type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations json.RawMessage `json:"annotations,omitempty"`
}

// ToolList is the body of a tool list's PUT and its answer (TOOLS-1, TOOLS-3).
type ToolList struct {
	Tools []Tool `json:"tools"`
	// Instructions is what the Bot's harness is told of the entry, as its MCP server's instructions
	// (TOOLS-6). Since 0.27.0.
	Instructions string `json:"instructions,omitempty"`
}

// ToolCall is one call a Bot's harness made, held for the client (CALL-1).
type ToolCall struct {
	ID string `json:"id"`
	// Bot and Task are what the daemon knows of the call, never what the harness names (CALL-2).
	Bot       string          `json:"bot"`
	Task      string          `json:"task"`
	Tool      string          `json:"tool"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	Deadline  time.Time       `json:"deadline"`
	// GitHubReached says that the task had reached GitHub when the call arrived (CALL-12). Since 0.71.0.
	GitHubReached bool `json:"githubReached,omitempty"`
}

// ToolCalls is a poll's answer (CALL-3).
type ToolCalls struct {
	Calls []ToolCall `json:"calls"`
}

// ToolAnswer is a client's answer to a call, which the harness reads as MCP's CallToolResult (CALL-5).
// A tool error the daemon answers takes the same shape (CALL-8).
type ToolAnswer struct {
	Content           []json.RawMessage `json:"content"`
	StructuredContent json.RawMessage   `json:"structuredContent,omitempty"`
	IsError           bool              `json:"isError,omitempty"`
}

// A Bot's memory (MEM-1 to MEM-8): the files its owner reads and changes through the daemon.
const (
	// MemoryIndex is the name of the Bot's index, MEMORY.md at the root of its home.
	MemoryIndex = "MEMORY.md"
	// MaxMemoryFile is the most bytes of one memory file the daemon reads or writes (MEM-3).
	MaxMemoryFile = 1 << 20
	// MaxMemoryLine is the most bytes of the line an edit writes (MEM-5).
	MaxMemoryLine = 4096
)

// MemoryFile is one memory file's text. A MEMORY.md the Bot has not written answers empty (MEM-2).
type MemoryFile struct {
	// File is MemoryIndex, or the name of a file of memory/ (MEM-2).
	File    string `json:"file"`
	Content string `json:"content"`
}

// MemoryEdit changes one line of a memory file: it replaces the line with Text, or drops it where
// Text is absent (MEM-5, MEM-6).
type MemoryEdit struct {
	// File is MemoryIndex, or the name of a file of memory/.
	File string `json:"file"`
	// Line counts from 1.
	Line int `json:"line"`
	// Was is the line's text as the client read it, which the line must still hold (MEM-5).
	Was string `json:"was"`
	// Text is the line's new text, one line and not empty; absent, the line is dropped.
	Text string `json:"text,omitempty"`
}

// A Bot's screen (SCREEN-1 to SCREEN-9): what the place owner sees of its screen targets and does at them.
const (
	// ScreenReady, ScreenRunning and ScreenStopped are a target's states (SCREEN-1).
	ScreenReady   = "ready"
	ScreenRunning = "running"
	ScreenStopped = "stopped"
	// ScreenClick, ScreenText and ScreenScroll are the types of a ScreenInput (SCREEN-5).
	ScreenClick  = "click"
	ScreenText   = "text"
	ScreenScroll = "scroll"
)

// ScreenTarget is one screen target of a Bot as the owner is shown it (SCREEN-1). Since 0.25.0.
type ScreenTarget struct {
	Target string `json:"target"`
	State  string `json:"state"`
	// Held is true while the owner has taken the target over (SCREEN-4).
	Held bool `json:"held"`
}

// ScreenTargets is a Bot's screen targets (SCREEN-1).
type ScreenTargets struct {
	Targets []ScreenTarget `json:"targets"`
}

// ScreenFrame is one event of a target's stream: its current tab as a PNG (SCREEN-3).
type ScreenFrame struct {
	// PNG is the image, base64 encoded.
	PNG string `json:"png"`
}

// ScreenInput is what the owner does at a target they hold (SCREEN-5).
type ScreenInput struct {
	Type string  `json:"type"`
	X    float64 `json:"x,omitempty"`
	Y    float64 `json:"y,omitempty"`
	Text string  `json:"text,omitempty"`
	DX   float64 `json:"dx,omitempty"`
	DY   float64 `json:"dy,omitempty"`
}

// BotFolder is one folder a Bot's workspace keeps on the PC (DIR-2).
type BotFolder struct {
	// Path is the folder that holds what the Bot made.
	Path string `json:"path"`
}

// BotFolderList is the folders of one Bot (DIR-2).
type BotFolderList struct {
	Folders []BotFolder `json:"folders"`
}

// FolderRemoval says how a Bot's folders are removed (DIR-3).
type FolderRemoval struct {
	// Permanent removes them for good rather than to the trash.
	Permanent bool `json:"permanent,omitempty"`
	// Conversations keeps the engine's records of the Bot's conversations out of the trash.
	Conversations bool `json:"conversations,omitempty"`
}

// LeftFolder is what is left of a Bot the place no longer holds (DIR-5).
type LeftFolder struct {
	Bot  string `json:"bot"`
	UID  string `json:"uid"`
	Path string `json:"path"`
}

// LeftFolderSize is what is left of one such Bot holds (DIR-8).
type LeftFolderSize struct {
	Bytes int64 `json:"bytes"`
}

// LeftFolderList is every such Bot's (DIR-5), and since 0.64.0 the held Bots with a second work folder
// kept aside (DIR-9).
type LeftFolderList struct {
	Items []LeftFolder `json:"items"`
	Kept  []KeptFolder `json:"kept,omitempty"`
}

// KeptFolder is a Bot the place holds that has a second work folder, which the daemon keeps (DIR-9).
type KeptFolder struct {
	Bot string `json:"bot"`
}

// LeftFolderRemoval removes what is left of the Bot UID names (DIR-6).
type LeftFolderRemoval struct {
	UID       string `json:"uid"`
	Permanent bool   `json:"permanent,omitempty"`
}

// Engine is an engine the place fetches from its maker (ENGINE-1).
type Engine struct {
	// Harness names the engine as a Bot's spec.agent.harness does.
	Harness string `json:"harness"`
	// Version is the one this release of the place fetches.
	Version string `json:"version"`
	// Installed is the version that is fetched and runs, absent where none is.
	Installed string `json:"installed,omitempty"`
	// DownloadBytes is what fetching Version transfers.
	DownloadBytes int64 `json:"downloadBytes"`
	// Maker, License and Terms say whose the engine is and under what: a name, a license and the
	// address of its terms.
	Maker   string `json:"maker"`
	License string `json:"license"`
	Terms   string `json:"terms"`
	// Sources are the hosts its files are fetched from.
	Sources []string `json:"sources"`
	// Download is the fetch that runs, absent where none does.
	Download *EngineDownload `json:"download,omitempty"`
	// Failure is why the last fetch failed, one of the EngineFailure constants, absent where it did
	// not. A reader takes a value it does not know as EngineFailureFailed.
	Failure string `json:"failure,omitempty"`
}

// EngineDownload is a fetch of an engine that runs.
type EngineDownload struct {
	// Bytes are those transferred so far, out of the engine's DownloadBytes.
	Bytes int64 `json:"bytes"`
}

// Why the fetch of an engine failed.
const (
	EngineFailureNetwork    = "network"
	EngineFailureRefused    = "refused"
	EngineFailureNoSpace    = "noSpace"
	EngineFailureUnverified = "unverified"
	EngineFailureFailed     = "failed"
)
