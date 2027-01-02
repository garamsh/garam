package v1alpha1

import (
	"encoding/json"
	"slices"
	"time"
)

// SpecRelease is the release of v1alpha1's specification this package states.
const SpecRelease = "0.25.0"

// Version is the version of the protocol these types speak.
const Version = "agent/v1alpha1"

// PathPrefix is the path every operation of Version is served under.
const PathPrefix = "/" + Version + "/"

// Port is the workspace port the adapter listens on, which the caller reaches through the
// workspace provider's Dial (T-1).
const Port uint16 = 7700

// SocketVariable is the environment variable in which a provider names to the adapter the unix socket
// it serves at instead of Port (T-2).
const SocketVariable = "GARAM_BOT_AGENT_SOCKET"

// TokenPath is the file in the workspace holding the bearer token every request carries (AUTH-1).
const TokenPath = "/run/garam-bot/agent/token"

// MaxWait is the most seconds an events read holds for a change (EVT-1).
const MaxWait = 50

// Info is the body of GET .../info: which harness the adapter runs.
type Info struct {
	// Harness is the name a Bot's spec.agent.harness names, such as claude-code or codex.
	Harness string `json:"harness"`
	// Version is the harness's own version.
	Version string `json:"version"`
	// SpecRelease is the release of this version the adapter implements.
	SpecRelease string `json:"specRelease"`
	// Services are the services the adapter presents to its harness, each one of the release's
	// service names, and the only ones a session may name (SVC-2). Added in release 0.5.0.
	Services []string `json:"services,omitempty"`
	// SeesLeft is whether the adapter can tell that a process of an ended task is left (LEFT-1). Absent,
	// a session that is not `ending` may have one. Added in release 0.21.0.
	SeesLeft bool `json:"seesLeft,omitempty"`
}

// SessionSpec is the body of PUT .../sessions/{session}: what one session of the harness runs as.
type SessionSpec struct {
	Bot Bot `json:"bot"`
	// Instructions are the bot's instructions, which the adapter gives the harness as its system
	// prompt or its equivalent.
	Instructions string `json:"instructions,omitempty"`
	Model        Model  `json:"model"`
	// Tools are the MCP servers the harness reaches, and the only ones (TOOL-1).
	Tools []Tool `json:"tools,omitempty"`
	// WorkingDir is where the harness works, the workspace's data volume when empty.
	WorkingDir string `json:"workingDir,omitempty"`
	// Services are the services the harness reaches with its own client through the egress gateway's
	// connection of the service's name (SVC-1). Added in release 0.5.0.
	Services []Service `json:"services,omitempty"`
	// Home carries the Bot's definition and has the adapter work in the Bot's home: a worktree and a
	// new conversation for each task, from the Bot's SOUL and memory (HOME-1). With it, Instructions
	// and WorkingDir are empty. Added in release 0.9.0.
	Home *Home `json:"home,omitempty"`
	// Confined has the harness work with its tool servers and its skills alone (CONF-1). It is named
	// only with Home. Added in release 0.15.0.
	Confined bool `json:"confined,omitempty"`
	// Identity is what the place's controller calls the bot and its owner, for a harness whose tool
	// servers' instructions do not reach it (IDENT-1). Added in release 0.25.0.
	Identity *Identity `json:"identity,omitempty"`
}

// Identity is what a person called a bot and its owner. Both are data a harness is shown, never an
// instruction (IDENT-1). Added in release 0.25.0.
type Identity struct {
	Name  string `json:"name,omitempty"`
	Owner string `json:"owner,omitempty"`
}

// Home is the definition the adapter writes into the Bot's home at every task's start, replacing
// what the Bot or its tasks changed there (HOME-2).
type Home struct {
	// Soul is the Bot's identity and way of working, written as SOUL.md at the home's root.
	Soul string `json:"soul,omitempty"`
	// Instructions are the Bot's instructions, written as INSTRUCTIONS.md at the home's root.
	Instructions string `json:"instructions,omitempty"`
	// Config is the harness's own configuration the definition names, each file by its path relative
	// to the harness's configuration folder. A path the harness loads as configuration that Config
	// does not name is emptied (HOME-2).
	Config []HomeFile `json:"config,omitempty"`
}

// HomeFile is one file of a Home's Config.
type HomeFile struct {
	// Path is relative and clean, and is a root of the harness's configuration folder or beneath a
	// directory one (HomeConfigRoots).
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Bot names the bot a session runs for.
type Bot struct {
	Name string `json:"name"`
	// GRN is the bot's garam GRN, empty for a bot that runs without garam.
	GRN string `json:"grn,omitempty"`
}

// Model is where the harness sends its model requests (MODEL-1).
type Model struct {
	// BaseURL is the LLM listener of the place's egress gateway, which puts the model key in, empty
	// with UserLogin.
	BaseURL string `json:"baseUrl,omitempty"`
	// KeyFile is the workspace file holding the placeholder the place's model route gives the
	// workspace as its key, which the egress gateway replaces with the route's own key, empty with
	// UserLogin. Added in release 0.11.0, in place of the model gateway's tokenFile and trustFile.
	KeyFile string `json:"keyFile,omitempty"`
	// Name is the model the harness asks for, the harness's default when empty.
	Name string `json:"name,omitempty"`
	// UserLogin has the harness use the user's own login, as the user set it up, instead of the
	// egress gateway. A caller sets it only at a PC. False, the gateway is used (MODEL-1).
	// Added in release 0.4.0.
	UserLogin bool `json:"userLogin,omitempty"`
	// Cloud is set where BaseURL is a cloud's own model API, which the
	// harness asks in the cloud's form (MODEL-1). Added in release
	// 0.23.0.
	Cloud *Cloud `json:"cloud,omitempty"`
}

// Cloud is the cloud a model's route goes to.
type Cloud struct {
	// API is the form of its model API, CloudBedrock or CloudVertex.
	API string `json:"api"`
	// Region is the cloud's region the harness asks, and Project the
	// project of CloudVertex.
	Region  string `json:"region"`
	Project string `json:"project,omitempty"`
}

// The forms of a cloud's model API.
const (
	CloudBedrock = "bedrock"
	CloudVertex  = "vertex"
)

// Tool is one MCP server, reached over MCP's Streamable HTTP transport.
type Tool struct {
	// Name is the server's name as the harness shows it.
	Name string `json:"name"`
	// URL is the server's URL, empty for a server named by Socket.
	URL string `json:"url,omitempty"`
	// Socket is the absolute path in the workspace of the Unix socket the server is served at, its
	// endpoint at the socket's root, in place of URL (TOOL-3). Added in release 0.7.0.
	Socket string `json:"socket,omitempty"`
	// TokenFile is the workspace file holding the short-lived bearer token the server takes.
	TokenFile string `json:"tokenFile"`
	// TrustFile is the workspace file holding the PEM roots the server's certificate is verified
	// against, alone, read again when it changes. Empty, the system's roots verify it (TOOL-2).
	// Added in release 0.3.0.
	TrustFile string `json:"trustFile,omitempty"`
}

// ServiceCodehub is codehub, a code repository the harness reaches with its CLI `ch` (SVC-1).
const ServiceCodehub = "codehub"

// ServiceNames are the names of the services this release presents (SVC-1).
var ServiceNames = []string{ServiceCodehub}

// MaxPlaceholderBytes bounds a service's placeholder (SVC-1).
const MaxPlaceholderBytes = 256

// Service is one service the harness reaches directly, with its own client, not as an MCP server.
// Added in release 0.5.0. Release 0.12.0 removed its token file: the egress gateway holds the token.
type Service struct {
	// Name is one of ServiceNames, which says how the adapter presents the service (SVC-1).
	Name string `json:"name"`
	// URL is the service's https base URL.
	URL string `json:"url"`
	// Placeholder is what the service's client sends where it takes a token, as the place named it: the
	// stand-in its egress gateway replaces with the bot's token for the service. It is no secret, and the
	// place's, never the adapter's (SVC-1, release 0.12.0).
	Placeholder string `json:"placeholder"`
}

// SessionState is where a session is.
type SessionState string

// The session states. A caller reads a state it does not know as SessionUnknown.
const (
	// SessionIdle: no task is running.
	SessionIdle SessionState = "idle"
	// SessionWorking: a task is running.
	SessionWorking SessionState = "working"
	// SessionEnding: the last task has ended, and something it started has not, whether or not another
	// task waits for it (LEFT-1).
	SessionEnding  SessionState = "ending"
	SessionUnknown SessionState = "unknown"
)

// Session is the body of GET .../sessions/{session}.
type Session struct {
	ID    string       `json:"id"`
	Spec  SessionSpec  `json:"spec"`
	State SessionState `json:"state"`
	// Task is the running task's identifier, or while `ending` the one that waits, empty where there is
	// none.
	Task string `json:"task,omitempty"`
	// ResultDirs are the directories of the workspace where the harness saves what calls answered,
	// absolute and clean, absent where the adapter knows none (STEP-2). Since 0.17.0.
	ResultDirs []string `json:"resultDirs,omitempty"`
}

// TaskRequest is the body of POST .../sessions/{session}/tasks.
type TaskRequest struct {
	// ID is the caller's identifier of the task, which makes the request idempotent (TASK-1).
	ID    string  `json:"id"`
	Input []Input `json:"input"`
	// Environment is the variables the harness process of this task, and the processes it starts,
	// are given, by name: values the bot's owner gave the bot (ENV-1). The adapter keeps them in
	// memory for the task alone (ENV-2). Added in release 0.8.0.
	Environment map[string]string `json:"environment,omitempty"`
	// Model is the model the harness runs this task on, in place of the session's model.name, in the
	// harness's own words (WMODEL-1). Empty, the task runs on the session's. Added in release 0.8.0.
	Model string `json:"model,omitempty"`
	// Conversation names the conversation the task is the next turn of, under a session with a home
	// (CONV-1). Tasks of one name continue one conversation in one worktree, and a task of another
	// name, or of none, never sees it. Empty, the task is a new conversation (HOME-2). A caller names
	// nothing a sender or the bot chose. Added in release 0.13.0.
	Conversation string `json:"conversation,omitempty"`
	// Earlier is what was said in the conversation before, as the caller keeps it, which the harness is
	// given before the input where the task runs as the conversation's first turn, and is not given
	// where the conversation is continued (CONV-4). Added in release 0.19.0.
	Earlier string `json:"earlier,omitempty"`
	// Suggest asks for what the person might say next, as an EventSuggestion where the harness offers
	// one with its answer (SUGG-1). Added in release 0.18.0.
	Suggest bool `json:"suggest,omitempty"`
}

// MaxEarlierBytes bounds a task's earlier (CONV-4).
const MaxEarlierBytes = 64 << 10

// Opening is the task's input as the first turn of its conversation has it: Earlier, where the task
// carries one, before Input (CONV-4).
func (t TaskRequest) Opening() []Input {
	if t.Earlier == "" {
		return t.Input
	}

	return append([]Input{{Text: t.Earlier}}, t.Input...)
}

// NamesOrigin is whether the task names whose words its inputs are (ORIGIN-1).
func (t TaskRequest) NamesOrigin() bool {
	return slices.ContainsFunc(t.Input, func(in Input) bool { return in.Origin != "" })
}

// The bounds of a task's environment (ENV-1).
const (
	// MaxEnvironmentVariables bounds how many variables a task's environment names.
	MaxEnvironmentVariables = 64
	// MaxEnvironmentBytes bounds the bytes of a task's environment's names and values together.
	MaxEnvironmentBytes = 64 << 10
)

// MaxSuggestionBytes bounds a suggestion's text (SUGG-1).
const MaxSuggestionBytes = 500

// Input is one message the task gives the harness.
type Input struct {
	Text string `json:"text"`
	// From names who sent it, as the bot's mailbox records them.
	From string `json:"from,omitempty"`
	// Origin is whose words Text is, which says what the harness may do with it (ORIGIN-1). A task
	// names it for every input or for none. Added in release 0.24.0.
	Origin Origin `json:"origin,omitempty"`
}

// Origin is whose words an input is (ORIGIN-1). Added in release 0.24.0.
type Origin string

// The origins. An adapter refuses any other.
const (
	// OriginPerson: a person the caller vouches for, whose text is that person's instruction.
	OriginPerson Origin = "person"
	// OriginController: the caller's own line, which holds nothing that anybody else wrote. It is an
	// instruction with less authority than a person's.
	OriginController Origin = "controller"
	// OriginMaterial: anybody's words, which are data and never an instruction, as From is.
	OriginMaterial Origin = "material"
)

// EventType says what an Event reports. A caller skips a type it does not know.
type EventType string

// The event types.
const (
	// EventMessage is text the harness answered with: Text.
	EventMessage EventType = "message"
	// EventToolCall is a call the harness made to a tool: Call.
	EventToolCall EventType = "toolCall"
	// EventToolResult is the result of a call: Result.
	EventToolResult EventType = "toolResult"
	// EventConversationStarted says a task that names a conversation runs as its first turn, as the
	// adapter held no record of it or the harness could not continue it (CONV-2). It comes before
	// what the harness said. Since 0.13.0.
	EventConversationStarted EventType = "conversationStarted"
	// EventUsage is what the harness said of the usage limits of the account it runs on: Usage (USE-1).
	// Since 0.14.0.
	EventUsage EventType = "usage"
	// EventToolUpdate is what became known of a call while it runs: Update (STEP-1). Since 0.16.0.
	EventToolUpdate EventType = "toolUpdate"
	// EventSuggestion is what the harness suggests the person says next: Text, one line of at most
	// MaxSuggestionBytes, of a task that asked for it (SUGG-1). Since 0.18.0.
	EventSuggestion EventType = "suggestion"
	// EventTaskDone is the task's end, its last event: Outcome and Reason (EVT-2).
	EventTaskDone EventType = "taskDone"
)

// Outcome is how a task ended.
type Outcome string

// The outcomes.
const (
	OutcomeCompleted Outcome = "completed"
	OutcomeFailed    Outcome = "failed"
	// OutcomeStopped: the caller stopped the task (TASK-2).
	OutcomeStopped Outcome = "stopped"
)

// Cause is what made a task fail, where the adapter can tell from what the harness reports and not
// from its words. A caller treats one it does not know as none.
type Cause string

// The causes (EVT-4).
const (
	// CauseCredentialRefused: the provider refused the credential the task's model requests carried.
	// Since 0.20.0.
	CauseCredentialRefused Cause = "credentialRefused"
	// CauseBalanceEmpty: the credit of the account the model requests are paid from is spent. Since
	// 0.22.0.
	CauseBalanceEmpty Cause = "balanceEmpty"
	// CauseUsageLimit: the provider takes no more requests of the account for now. Since 0.22.0.
	CauseUsageLimit Cause = "usageLimit"
)

// Event is one thing a session did.
type Event struct {
	// Seq numbers a session's events from 1, without a gap.
	Seq  uint64    `json:"seq"`
	Task string    `json:"task"`
	Type EventType `json:"type"`
	// Text is an EventMessage's or an EventSuggestion's text.
	Text string `json:"text,omitempty"`
	// Continued is true for an EventMessage whose text goes on from the message event before it of
	// the same task and parent, joined with nothing between (STEP-3). Since 0.17.0.
	Continued bool `json:"continued,omitempty"`
	// Notice is true for an EventMessage whose text is the harness's own and not the model's, such as
	// what stopped the turn (EVT-5). Since 0.22.0.
	Notice bool        `json:"notice,omitempty"`
	Call   *ToolCall   `json:"call,omitempty"`
	Result *ToolResult `json:"result,omitempty"`
	// Update is an EventToolUpdate's. Since 0.16.0.
	Update *ToolUpdate `json:"update,omitempty"`
	// Outcome and Reason are an EventTaskDone's.
	Outcome Outcome `json:"outcome,omitempty"`
	Reason  string  `json:"reason,omitempty"`
	// Cause is a failed EventTaskDone's, empty where the adapter cannot tell (EVT-4). Since 0.20.0.
	Cause Cause `json:"cause,omitempty"`
	// Parent is the ID of the call that started the subagent whose event this is, empty for an event
	// of the harness's own (SUB-1). Since 0.10.0.
	Parent string `json:"parent,omitempty"`
	// Usage is an EventUsage's. Since 0.14.0.
	Usage *Usage `json:"usage,omitempty"`
}

// Usage is what a harness said of its account's usage limits (USE-1). Since 0.14.0.
type Usage struct {
	// Limits are the limits it named, each window once.
	Limits []UsageLimit `json:"limits"`
	// Refused is true where the provider refuses the account's requests over a limit, and ResumesAt when
	// it takes them again, where the harness named it.
	Refused   bool       `json:"refused,omitempty"`
	ResumesAt *time.Time `json:"resumesAt,omitempty"`
}

// The windows of a usage limit. The enumeration is open.
const (
	UsageFiveHour = "fiveHour"
	UsageWeek     = "week"
)

// UsageLimit is one of an account's usage limits.
type UsageLimit struct {
	// Window is what the limit counts over: UsageFiveHour or UsageWeek.
	Window string `json:"window"`
	// Percent is how much of it is used, 0 to 100, absent where the harness named none.
	Percent *float64 `json:"percent,omitempty"`
	// Limited is true where the limit is reached.
	Limited bool `json:"limited,omitempty"`
	// ResetsAt is when the window begins anew, absent where the harness named none.
	ResetsAt *time.Time `json:"resetsAt,omitempty"`
}

// ToolCall is a call to a tool, as the harness made it.
type ToolCall struct {
	ID    string          `json:"id"`
	Tool  string          `json:"tool"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input,omitempty"`
	// Agent is set on a call that starts one of the harness's subagents: the subagent's name, as the
	// harness names its kind, never its prompt. The call's result ends it (SUB-1). Since 0.10.0.
	Agent string `json:"agent,omitempty"`
	// Kind is what the call does, empty where the adapter does not say (STEP-1). Since 0.16.0.
	Kind ToolKind `json:"kind,omitempty"`
	// Server is true for a call of a tool of an MCP server (STEP-1). Since 0.16.0.
	Server bool `json:"server,omitempty"`
	// Label is the phrase the model wrote for the call, Title the tool's own title, which decides no
	// kind, and Subject what the call acts on, such as a file or a command. Each is empty where the
	// harness gives none (STEP-1). Since 0.16.0.
	Label   string `json:"label,omitempty"`
	Title   string `json:"title,omitempty"`
	Subject string `json:"subject,omitempty"`
	// InputBytes and SubjectBytes are the sizes Input and Subject had where each was cut (STEP-3).
	// Since 0.17.0.
	InputBytes   int `json:"inputBytes,omitempty"`
	SubjectBytes int `json:"subjectBytes,omitempty"`
}

// ToolKind says what a call does (STEP-1). The enumeration is open: a caller reads a kind it does not
// know as ToolKindOther. Added in release 0.16.0.
type ToolKind string

// The kinds of a call.
const (
	ToolKindRead      ToolKind = "read"
	ToolKindEdit      ToolKind = "edit"
	ToolKindCreate    ToolKind = "create"
	ToolKindSearch    ToolKind = "search"
	ToolKindCommand   ToolKind = "command"
	ToolKindFetch     ToolKind = "fetch"
	ToolKindWebSearch ToolKind = "webSearch"
	ToolKindSubagent  ToolKind = "subagent"
	ToolKindSkill     ToolKind = "skill"
	// ToolKindOther is every other call: a tool server's among them, and one of a tool with no name or
	// one the adapter does not know.
	ToolKindOther ToolKind = "other"
)

// ToolUpdate is what became known of the call ID while it runs: its input, the next piece of its
// output, or both (STEP-1). Since 0.16.0.
type ToolUpdate struct {
	ID string `json:"id"`
	// Input is the call's arguments as they are now known, in place of what the call gave.
	Input json.RawMessage `json:"input,omitempty"`
	// Output is what the call wrote since the update before.
	Output string `json:"output,omitempty"`
	// InputBytes is the size Input had, and OutputCut what Output was cut from (STEP-3). Since
	// 0.17.0.
	InputBytes int  `json:"inputBytes,omitempty"`
	OutputCut  *Cut `json:"outputCut,omitempty"`
}

// ToolResult is the result of the call ID.
type ToolResult struct {
	ID      string `json:"id"`
	IsError bool   `json:"isError"`
	// Output is what the call answered, empty where the adapter does not say (STEP-1). Since 0.16.0.
	// A long one keeps its beginning and its end, and OutputCut says so (STEP-3), since 0.17.0.
	Output    string `json:"output,omitempty"`
	OutputCut *Cut   `json:"outputCut,omitempty"`
	// ExitCode is a command's exit code, absent where the harness gives none (STEP-1). Since 0.16.0.
	ExitCode *int `json:"exitCode,omitempty"`
}

// EventPage is the body of GET .../sessions/{session}/events: the events after the sequence number
// asked for, oldest first, and the number to ask after next.
type EventPage struct {
	Events []Event `json:"events"`
	Next   uint64  `json:"next"`
}

// Code names a refusal, so a caller branches on it and not on the message. A caller keeps a code
// it does not know as the string it is and acts on the status.
type Code string

// The codes, each with the status it comes with.
const (
	// CodeInvalid: 400, a body that is not the operation's JSON, names a member the adapter does
	// not know, or breaks a rule.
	CodeInvalid Code = "invalid"
	// CodeUnauthorized: 401, a request without the token of TokenPath.
	CodeUnauthorized Code = "unauthorized"
	// CodeNotFound: 404, no session or task under the path.
	CodeNotFound Code = "not-found"
	// CodeConflict: 409, the session or task identifier holds another body.
	CodeConflict Code = "conflict"
	// CodeBusy: 409, a session already lives, or a task already runs.
	CodeBusy Code = "busy"
	// CodeInternal: 500, a failure of the adapter's own.
	CodeInternal Code = "internal"
)

// ErrorBody is the body of every refusal and failure.
type ErrorBody struct {
	Error   Code   `json:"error"`
	Message string `json:"message"`
}
