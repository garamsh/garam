package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"k8s.io/apimachinery/pkg/util/validation"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// tickInterval is how often Run re-reads the directories and ages what ages: it bounds how long a
// file's change (DMN-5) and an expiry (REG-3) take to reach the watch feed.
const tickInterval = time.Second

// Service is the place interface 12 serves.
type Service interface {
	// Versions is discovery's answer (VER-2).
	Versions() v1alpha1.Versions
	// Place is the place's answer (PLACE-1).
	Place() v1alpha1.Place
	// Unisolated reports whether the Bot of the identity uid runs with no sandbox of its own.
	Unisolated(uid string) bool

	// Objects lists the objects of kind, or of every kind where kind is empty (OBJ-1).
	Objects(kind string) ([]v1alpha1.Entry, error)
	// Object is one object (OBJ-1).
	Object(kind, name string) (v1alpha1.Entry, error)
	// PutObject creates or replaces an object of origin api from its file form (OBJ-2 to OBJ-7), and
	// reports whether it created it.
	PutObject(kind, name string, body []byte, pre Precondition, by ...Actor) (v1alpha1.Entry, bool, error)
	// DeleteObject deletes an object of origin api (OBJ-5 to OBJ-8). A non-empty owner must be its.
	DeleteObject(kind, name, owner string, pre Precondition, by ...Actor) error
	// SetStopped sets or clears a Bot's stop flag (STOP-1).
	SetStopped(name string, stopped bool) (v1alpha1.Entry, error)
	// StopAfterCurrent stops a Bot once its task in hand ends (STOP-5).
	StopAfterCurrent(name string) (v1alpha1.Entry, error)
	// Activity is a Bot's activity (ACT-2).
	Activity(name string) (v1alpha1.Activity, error)
	// GiveMessage gives a Bot one message under id, its task's identifier (MSG-1), holds the variables
	// its task's harness is given in memory alone (MSG-9), and keeps its files, which its task is given
	// in the Bot's workspace, and what was said earlier in its conversation in the state directory until
	// the message ends (MSG-10, MSG-16).
	GiveMessage(name, id string, given v1alpha1.NewMessage) (v1alpha1.Message, error)
	// MessageFiles answers the files kept for the message id of the Bot name, none where it has none
	// (interface 9's FILES-1). A message whose task is done has none, and its files are dropped.
	MessageFiles(name, id string) ([]v1alpha1.MessageFile, error)
	// MessageEnvironment answers the variables held for the message id of the Bot name, none where it
	// holds none, and ErrMessageDone for one whose task ended, which is given to no adapter again.
	MessageEnvironment(name, id string) (map[string]string, error)
	// Turn is what the task of the message id of the Bot name begins with (MSG-20).
	Turn(name, id string) (Turn, error)
	// BotIdentity is the identity of the Bot name.
	BotIdentity(name string) (string, error)
	// EndGitHubNotHeld ends a message to be kept from GitHub whose Bot's workspace cannot keep it.
	EndGitHubNotHeld(name, id string) error
	// LoginWaits answers why the Bot does no work on its engine account's login now, and nothing where
	// it may or runs on no login folder.
	LoginWaits(ctx context.Context, name string) string
	// Message is one message of a Bot, with its task's end once it has one (MSG-3).
	Message(name, id string) (v1alpha1.Message, error)
	// TakeMessage drops a message whose task has ended (MSG-7).
	TakeMessage(name, id string) error
	// MessageSteps is a message's steps that changed after after, held up to wait for a change
	// (STEPS-1).
	MessageSteps(ctx context.Context, name, id string, after *int64, wait time.Duration) (v1alpha1.Steps, error)
	// StopMessage stops the task of one message (STEPS-4).
	StopMessage(name, id string) (v1alpha1.Message, error)
	// ReportSteps takes the steps of a task and reports whether somebody reads them (STEPS-1).
	ReportSteps(instance, name, task string, body hosting.StepsReport) (bool, error)
	// HoldTasks lets no message of the Bot name begin a task until release is called.
	HoldTasks(name string) (release func())
	// CheckDelete answers what a delete of the object would be refused with.
	CheckDelete(kind, name, owner string, pre Precondition) error
	// Busy reports whether the Bot name has a task in hand.
	Busy(name string) bool
	// HoldNewTasks is HoldTasks but for the messages whose task began already, whose host may ask again.
	HoldNewTasks(name string) (release func())
	// TasksBegun are the messages of the Bot name whose task began and has no end yet. It reads every record
	// of the Bot, and holds up no other call meanwhile.
	TasksBegun(name string) []string
	// TaskInHand reports whether the host said that the Bot name has a task in hand, or one of the messages
	// begun has no end yet.
	TaskInHand(name string, begun []string) bool
	// WorkspaceGoesOn tells that the workspace the host of the Bot name is given ran before, on the engine
	// account, empty for none, and whether it runs a task.
	WorkspaceGoesOn(name, account string, works bool)
	// KeepTaskEnd keeps the events of a task of the Bot name that ended with no host to read them, unless its
	// message has its end already or its controller was told.
	KeepTaskEnd(name string, events []agent.Event) error
	// KeepsWorkspace reports whether a workspace of the Bot of the name and the identity uid may run on: the
	// place holds the Bot and it is not stopped, or the place could not read which it holds.
	KeepsWorkspace(name, uid string) bool
	// WorkingFor are the Bots that work for the Bot name (interface 1's WORK-1): the identity each holds, empty
	// where it was given none, by its name.
	WorkingFor(name string) map[string]string
	// LeadOf is the Bot that the Bot name works for as a worker, and false where it works for none or the
	// place holds that one no longer.
	LeadOf(name string) (string, bool)
	// DeclaredBot is the identity, attachments and egress of a held Bot, assigned now or not.
	DeclaredBot(name string) (AccessBot, error)
	// EndForgottenMessages ends the messages whose records are to be removed and answers what is to be
	// removed of them (MSG-13).
	EndForgottenMessages(name string, ids []string) (Forgotten, error)

	// PutToolList gives the list of the MCP tools a Bot's controller-mode entry offers (TOOLS-1, TOOLS-2).
	PutToolList(name, tool string, list v1alpha1.ToolList) (v1alpha1.ToolList, error)
	// ToolList is one list the daemon holds (TOOLS-3).
	ToolList(name, tool string) (v1alpha1.ToolList, error)
	// DeleteToolList drops one list (TOOLS-3).
	DeleteToolList(name, tool string) error
	// TakeToolCalls takes the calls no poll has taken, waiting up to wait for one (CALL-3, CALL-4).
	TakeToolCalls(ctx context.Context, wait time.Duration) []v1alpha1.ToolCall
	// ReturnToolCalls has the next poll take calls whose poll was gone before it was answered.
	ReturnToolCalls(calls []v1alpha1.ToolCall)
	// HandOverTools has the calls no poll takes wait for the client that serves next (CALL-11).
	HandOverTools()
	// AwaitTask returns once the task that the Bot's workspace runs on since a daemon before has been reported,
	// at once where there is none. It answers ctx's error where that ends first, and ErrTooManyCalls where as
	// many wait for the Bot as it may hold calls open.
	AwaitTask(ctx context.Context, name string) error
	// AnswerToolCall ends a taken call with the client's answer (CALL-5).
	AnswerToolCall(id string, answer v1alpha1.ToolAnswer) error
	// Tools is the list a Bot's harness is told of for its controller-mode entry tool, nil where the client
	// gave none (TOOLS-4). It answers ErrToolNotDeclared where the Bot declares no such entry, and
	// ErrNotFound where the place holds no Bot of the name.
	Tools(name, tool string) ([]v1alpha1.Tool, error)
	// CallTool is a Bot's harness calling the MCP tool mcpName of its controller-mode entry tool (DMN-9). It
	// holds the call for the client until it ends (CALL-1 to CALL-9), and answers ErrUnknownTool for a
	// name absent from the list (CALL-10).
	CallTool(ctx context.Context, name, tool, mcpName string, arguments json.RawMessage) (v1alpha1.ToolAnswer, error)
	// PendingToolCalls names the Bot name's open calls no poll has taken, oldest first, and changes
	// nothing (CALL-3, CALL-5). The conformance fixture drives it, so a test can wait for a call to
	// arrive before it polls.
	PendingToolCalls(name string) []string
	// LapseToolCalls has the deadline of every open call pass now (CALL-7). The conformance fixture
	// drives it, so a test need not wait two minutes.
	LapseToolCalls()

	// Assignment is what the host child runs (interface 9's ASSIGN-1), and a channel that closes on
	// the next change of the place.
	Assignment() (hosting.Assignment, <-chan struct{})
	// ReportAvailability takes the host instance's report of one Bot (interface 9's REP-1).
	ReportAvailability(instance, bot string, report hosting.Report) error
	// ReportTask takes the host instance's report of one Bot's task (interface 9's TASK-1).
	ReportTask(instance, bot, id string, task hosting.Task) error
	// ReportItem takes the host instance's report of an item of one Bot's task (interface 9's ITEM-1).
	ReportItem(instance, bot, task, id string, item hosting.Item) error
	// ReportUsage takes the host instance's report of what the harness of one Bot's task said of its
	// account's usage limits (interface 9's USAGE-1).
	ReportUsage(instance, bot, task string, said hosting.Usage) error
	// TakeSuggestion takes what the harness suggests the person says after the message (interface 9's
	// SUGGEST-1).
	TakeSuggestion(instance, bot, message string, said hosting.Suggestion) error

	// Workspaces lists the place's workspaces (WS-1).
	Workspaces() []v1alpha1.Workspace
	// Workspace is one workspace (WS-1).
	Workspace(name string) (v1alpha1.Workspace, error)

	// Bindings lists the controller bindings (BIND-1).
	Bindings() []v1alpha1.Binding
	// Binding is one binding (BIND-1).
	Binding(name string) (v1alpha1.Binding, error)
	// PutBinding creates or replaces a binding of origin api (BIND-2), and reports whether it created
	// it.
	PutBinding(name string, b v1alpha1.Binding, pre Precondition) (v1alpha1.Binding, bool, error)
	// DeleteBinding deletes a binding of origin api no object names as its owner (BIND-3, BIND-4).
	DeleteBinding(name string, pre Precondition) error

	// Registrations lists the registrations, without their tokens (REG-1).
	Registrations() []v1alpha1.Registration
	// Registration is one registration.
	Registration(id string) (v1alpha1.Registration, error)
	// CreateRegistration holds a controller's token for its connector to claim (REG-1).
	CreateRegistration(create v1alpha1.NewRegistration) (v1alpha1.Registration, error)
	// Claim answers a Pending registration's token once (REG-4).
	Claim(id string) (v1alpha1.Claimed, error)
	// Report records a claimed registration's outcome (REG-5).
	Report(id string, report v1alpha1.Report) (v1alpha1.Registration, error)

	// Logins lists the place's logins, sorted by harness (LOGIN-1).
	Logins() []v1alpha1.Login
	// Login is one harness's login (LOGIN-1).
	Login(harness string) (v1alpha1.Login, error)
	// StartLogin starts a session of a harness's login (LOGIN-4); account names the account it signs
	// in, empty for the engine's own login (ACCT-5), and method how, empty for the engine's usual
	// sign-in (LOGIN-13).
	StartLogin(ctx context.Context, harness, account, method string) (v1alpha1.Login, error)
	// StartBotLogin starts a session that signs in the workspace of a Bot of the harness (LOGIN-11).
	StartBotLogin(ctx context.Context, harness, bot string) (v1alpha1.Login, error)
	// StartOwnLogin starts a session that signs in the own login of a Bot (LOGIN-15).
	StartOwnLogin(ctx context.Context, harness, bot, method string) (v1alpha1.Login, error)
	// AnswerLoginCode hands a session the code the person pasted, once (LOGIN-6).
	AnswerLoginCode(ctx context.Context, harness, id, code string) (v1alpha1.Login, error)
	// CancelLogin ends the running session of the place's own login, or of bot's workspace sign-in where
	// bot is not empty (LOGIN-8, LOGIN-11).
	CancelLogin(harness, bot string) (v1alpha1.Login, error)
	// LoginOwners are the uids the place names as its login's (T-5).
	LoginOwners() []int

	// Accounts lists the harness's engine accounts in the place's order (ACCT-1).
	Accounts(harness string) ([]v1alpha1.Account, error)
	// LoginChanges lists the changes of the harness's logins the daemon saw, the oldest first (ACCT-7).
	LoginChanges(harness string) ([]v1alpha1.LoginChange, error)
	// LeftRecords lists the folders the engine's records of before stayed in (ACCT-8).
	LeftRecords(harness string) ([]v1alpha1.LeftRecords, error)
	// SetAccountOrder sets the place's order of the harness's accounts (ACCT-2).
	SetAccountOrder(harness string, ids []string) error
	// UseAccount has the harness's Bots run on the account (ACCT-10).
	UseAccount(harness, id string) error
	// AccountAuto reports whether a Bot goes on with another account at a usage limit (ACCT-11).
	// SetBotsMemory sets the limit of all Bots' memory together (PLACE-4).
	SetBotsMemory(ctx context.Context, limit uint64) error
	AccountAuto() v1alpha1.AccountSwitching
	// SetAccountAuto sets AccountAuto.
	SetAccountAuto(w v1alpha1.AccountSwitchingWrite) error
	// SetAccountLabel renames an account (ACCT-3).
	SetAccountLabel(harness, id, label string) error
	// RemoveAccount removes an account (ACCT-4).
	RemoveAccount(harness, id string) error

	// JWKS is the keys the place's credentials are signed with (CRED-1).
	JWKS() jose.JSONWebKeySet
	// Credential issues a place credential of one audience to the host child's instance (CRED-2).
	Credential(audience string, life time.Duration) (string, error)

	// State is the whole place in one snapshot (WATCH-1). A peer that is not a login owner is given
	// no login (T-5).
	State(owner bool) v1alpha1.State
	// Changes answers the changes after a cursor, waiting up to wait for one (WATCH-2 to WATCH-7). A
	// peer that is not a login owner is given no login change (T-5).
	Changes(ctx context.Context, after string, wait time.Duration, owner bool) (v1alpha1.Changes, error)

	// PutWorkspace records a workspace the daemon made through interface 3 (WS-1).
	PutWorkspace(ws v1alpha1.Workspace) error
	// RemoveWorkspace forgets a workspace.
	RemoveWorkspace(name string)
	// AccessBot is a Bot the host child is assigned, as interface 7's server reads it, and false for
	// one it is not assigned.
	AccessBot(name string) (AccessBot, bool, error)
	// BotUID is the identity the Bot name holds, assigned now or not, and false for one that holds none.
	BotUID(name string) (string, bool)
	StoppedBot(name string) (AccessBot, bool)
	// OnStop has halt run at each stop of a Bot, before the stop is answered.
	OnStop(halt func())
	// Identities is the identity of each Bot the place holds one for, by name.
	Identities() map[string]string
	// EgressRules resolves the egress hosts the Bot name declares to interface 3 rules, keeping only
	// the addresses the place's rule allows (NET-1), and answers the hosts that did not resolve. It
	// is what acquire writes into the spec.
	EgressRules(name string) ([]workspace.EgressRule, []string, error)
	// EngineAccount chooses the engine account the Bot's workspace is seeded from, and answers
	// ErrAuthExhausted where none is usable (bot ADR 0070).
	EngineAccount(name string) (EngineAccount, error)
	// WorkspaceAsked records that the Bot's workspace is asked for anew, so what it was last refused for
	// is no longer why it waits.
	WorkspaceAsked(name string)
	// LeaveEngineAccount records that the Bot runs on no engine account but on a model key, so that a
	// refusal its task meets is no account's.
	LeaveEngineAccount(name string)
	// WorkspaceOnKey records whether the Bot's workspace, now asked for, runs on a model key and on no login.
	WorkspaceOnKey(name string, onKey bool)
	// SetEgressRemade records that the Bot's workspace was remade to change its egress, so its
	// EgressNarrowed condition says so.
	SetEgressRemade(name string)
	// Home is where the workspace of a Bot's attachment is made, and false where the place cannot
	// tell its provider.
	Home(bot, attachment string) (Home, bool)
	// SetWorkspaceSigner records what signs Claude Code in inside a Bot's workspace, which the daemon
	// links after the service is made (LOGIN-11).
	SetWorkspaceSigner(signer WorkspaceSigner)
	// SetAccountSwitchers records the providers that seed a running workspace from another engine
	// account.
	SetAccountSwitchers(switchers []AccountSwitcher)
	// BotChanges lists the recorded changes of the Bot of name, the newest first (CHG-1).
	BotChanges(name string) ([]v1alpha1.BotChange, error)
	// SetOpenRuns names the providers asked whether a run goes on with no sandbox.
	SetOpenRuns(providers []OpenRuns)
	// SetLoginFolders has the place's Bots run on the login folders of the provider p under its guard,
	// and serves the sign-ins to them.
	SetLoginFolders(p *WorkspaceProvider)
	// SetLoginless has the messages of the Bots whose workspace is the provider p's say why they wait,
	// where p has no login for them (WorkspaceProvider.Loginless).
	SetLoginless(p *WorkspaceProvider)
	// SetProvider records a workspace provider the daemon links, and whether it answers (PLACE-1).
	SetProvider(provider v1alpha1.Provider)
	// SetNoRoom holds every Bot stopped while held is set, as the disk that the place writes to is almost
	// full, and leaves the stops that their owner set as they are (garam ADR-0477 decision 35).
	SetNoRoom(held bool)
	// EngineFetched has the harness's engine asked again about its sign-ins, as it has just been fetched.
	EngineFetched(harness string)
	// SetHost records the host child's state and, while one runs, its instance (PLACE-1).
	SetHost(state, instance, message string)
	// HostTerminated records a host child that ended on its own, as failed. reason is its termination
	// reason, empty where it gave none (DMN-2).
	HostTerminated(reason, message string)
	// Rescan reads the declarations and bindings directories again (DMN-5).
	Rescan()

	// Run re-reads the directories, ages the registrations and replaces the signing key until ctx
	// ends.
	Run(ctx context.Context)
}

// service is the place in memory, kept in its state directory across restarts (DMN-4).
//
// Every write that DMN-4 keeps is made in memory, saved, and undone where the save fails, so the
// place never answers what the directory does not hold. A revision and a cursor carry the start that
// made them, so neither survives a restart.
type service struct {
	opts    Options
	log     *slog.Logger
	placeID string

	mu      sync.Mutex
	boot    string
	seq     uint64
	changes map[changeKey]changeMark
	purged  uint64
	wake    chan struct{}
	waiters int

	host    v1alpha1.Host
	objects map[string]*object
	stops   map[string]stop
	// halt is what OnStop was given, nil where nothing holds the Bots' workspaces.
	halt func()
	// awaited is the message of the task in hand each pending stop waits for, which a restart goes on with
	// (STOP-10), and startedAt when this start of the daemon began.
	awaited   map[string]string
	startedAt time.Time
	reports   map[string]report
	activity  map[string]*activity
	// hostEnded is set while a host child that ran no longer does, and hostReason holds the
	// termination reason it gave.
	hostEnded  bool
	hostReason string
	// noRoom is set while every Bot is held stopped for want of room (SetNoRoom). It is in memory alone:
	// what set it says it again after a restart.
	noRoom     bool
	workspaces map[string]v1alpha1.Workspace
	botUIDs    map[string]string
	// seenIsolation and seenOpen are what watchIsolationLocked saw when it last looked: what was said of
	// each Bot whose isolation was ever off, and whether anything ran with no sandbox.
	seenIsolation map[string]saidIsolation
	seenOpen      bool
	// saidUnkept is set while what said holds is not written.
	saidUnkept bool
	// said is what saysUnisolatedLocked last said of each Bot whose isolation it ever saw off.
	said map[string]saidIsolation
	// homes are, by kind and name, where each Bot's workspaces are made (homeLocked).
	homes map[string]keptHome
	// botConfined names the Bots of botUIDs that are confined, and withheld those that the place does not hold
	// and that are not known to be deleted: a declaration file declares one otherwise than it was made
	// (madeOtherwiseLocked), or its own, or one that may be, fails admission.
	botConfined map[string]bool
	withheld    map[string]bool
	// worksFor is, by the name of each Bot that works for another, that other's identity.
	worksFor map[string]string
	// unread is set while the declarations directory could not be read at its last scan: a Bot that no object
	// is of may be declared there, and nothing kept of it is dropped.
	unread bool
	// egress is each Bot's resolved egress, so its condition and acquire answer from one resolution.
	egress map[string]egressEntry
	// egressRemade names the Bots whose workspace was remade to change its egress, so its condition
	// says so.
	egressRemade  map[string]bool
	providers     map[string]v1alpha1.Provider
	bindings      map[string]v1alpha1.Binding
	registrations map[string]*registration
	logins        map[string]*login
	// botSlots hold the session of each Bot's workspace sign-in, by Bot (LOGIN-11).
	botSlots map[string]*login
	// forsaking are the identities of deleted Bots whose own logins could not be marked for removal yet.
	forsaking map[string]bool
	keys      []*signingKey
	scanned   scanned
	tools     tools
	// environments holds each Bot's messages' variables, in memory alone and never in the state
	// directory, a log or an answer of interface 12 (MSG-9).
	environments map[string]map[string]map[string]string
	// steps are the messages' steps read or reported since they were last swept, by Bot and message.
	steps      map[string]*stepLog
	stepsSwept time.Time
	// stopping are the messages whose task the host is to stop, by Bot.
	stopping map[string][]string
	// suggestions holds, per Bot and message, what the harness suggests the person says next. It is in
	// memory alone, so a restart of the daemon forgets it.
	suggestions map[string]map[string]string
	// holding counts, by Bot, the removals of records during which none of its messages begins a task.
	holding map[string]int
	// moving counts, by Bot, the workspaces to be made anew once the task in hand has ended.
	moving map[string]int
	// using is the engine account each Bot's workspace was last given (bot ADR 0070).
	using map[string]string
	// onKey are the Bots whose workspaces were last asked for on a model key. It is in memory alone: a daemon
	// that starts does not know what a workspace it finds runs on until the workspace is asked for.
	onKey map[string]bool
	// ranOn is the account of the Bot's task in hand, by Bot: the one the Bot used when the task
	// started, which a failure of that task is charged to (bot ADR 0070).
	ranOn map[string]taskAccount
	// held are the Bots that were refused an account when their workspaces were last asked for.
	held map[string]bool
	// goesOn is since when each Bot is known to have a task that its workspace runs on and that no host has
	// reported yet, as after a restart of the daemon.
	goesOn map[string]time.Time
	// awaiting are the calls that wait for the report of such a task, by Bot (AwaitTask).
	awaiting map[string]*taskAwaited
	// loginWaiters are the Bots whose workspaces were last refused because of a login, and wakes how
	// often each Bot's came back (interface 9's ASSIGN-4).
	loginWaiters map[string]bool
	wakes        map[string]int64
	// switchers are the providers whose running workspaces move to the next account.
	switchers []AccountSwitcher
	// openRuns are the providers asked whether a run of a Bot's goes on with no sandbox.
	openRuns      []OpenRuns
	openRunsNamed bool
	// botChanges is the record of changes of Bot objects, oldest first, read at its first use.
	botChanges     []v1alpha1.BotChange
	botChangesRead bool
	// moves brought the place to its login folders, and modelKeys is the folder of the egress gateway
	// that lists the Bots' model keys. They are set with guard, or modelKeys with loginless.
	moves     *LoginMoves
	modelKeys string
	// loginProvider is the provider whose workspaces run on the login folders, or whose have no login
	// where loginless is set (SetLoginless).
	loginProvider string
	loginless     bool
	// guard is set where the place's Bots run on login folders (SetLoginFolders).
	guard *LoginGuard
	// signer signs Claude Code in inside a Bot's workspace, nil where the daemon links no provider
	// (LOGIN-11).
	signer WorkspaceSigner
}

// changeKey is one resource of the watch feed.
type changeKey struct{ typ, key string }

// changeMark is where and when a resource last changed.
type changeMark struct {
	seq uint64
	at  time.Time
}

// object is one stored object, its status written.
type object struct {
	kind, name string
	value      manifest.Object
	spec       []byte
	// source is the object's file form as it was written or read, which persistence keeps.
	source []byte
	// file is the declaration file an object of origin file was last read from.
	file     string
	origin   v1alpha1.Origin
	owner    string
	revision string
	// defaulted are the attachments of a new Bot whose class the daemon chose.
	defaulted []string
	// classes and pool are what the old form names beside value (oldform.go), each template of a Bot and
	// a Workspace's own being named a class once admitted.
	classes map[string]string
	pool    string
}

func (o *object) key() string { return o.kind + "/" + o.name }

// NewService reads the place from opts' directories and returns it, started. It refuses a state
// directory another account may read.
func NewService(opts Options) (Service, error) {
	if opts.Namespace == "" {
		opts.Namespace = "default"
	}
	if errs := validation.IsDNS1123Label(opts.Namespace); len(errs) > 0 {
		return nil, fmt.Errorf("namespace %q: %v", opts.Namespace, errs)
	}
	if opts.Kind == "" {
		opts.Kind = v1alpha1.PlacePC
	}
	if opts.Kind != v1alpha1.PlacePC {
		return nil, fmt.Errorf("place kind %q: want %s", opts.Kind, v1alpha1.PlacePC)
	}
	if opts.StateDir == "" {
		return nil, errors.New("a state directory is required")
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.DefaultProvider == "" {
		opts.DefaultProvider = HostSandboxProvider
	}
	s := &service{
		opts:          opts,
		log:           opts.Logger,
		objects:       map[string]*object{},
		stops:         map[string]stop{},
		awaited:       map[string]string{},
		reports:       map[string]report{},
		activity:      map[string]*activity{},
		environments:  map[string]map[string]map[string]string{},
		suggestions:   map[string]map[string]string{},
		holding:       map[string]int{},
		moving:        map[string]int{},
		using:         map[string]string{},
		onKey:         map[string]bool{},
		ranOn:         map[string]taskAccount{},
		goesOn:        map[string]time.Time{},
		awaiting:      map[string]*taskAwaited{},
		held:          map[string]bool{},
		loginWaiters:  map[string]bool{},
		wakes:         map[string]int64{},
		workspaces:    map[string]v1alpha1.Workspace{},
		botUIDs:       map[string]string{},
		homes:         map[string]keptHome{},
		botConfined:   map[string]bool{},
		worksFor:      map[string]string{},
		said:          map[string]saidIsolation{},
		withheld:      map[string]bool{},
		egress:        map[string]egressEntry{},
		egressRemade:  map[string]bool{},
		providers:     map[string]v1alpha1.Provider{},
		bindings:      map[string]v1alpha1.Binding{},
		registrations: map[string]*registration{},
		logins:        map[string]*login{},
		changes:       map[changeKey]changeMark{},
		wake:          make(chan struct{}),
		tools:         newTools(),
	}
	if err := s.start(); err != nil {
		return nil, err
	}
	return s, nil
}

// start begins a start of the daemon: a new boot, so every cursor and revision before it expires
// (WATCH-5), a new signing key (CRED-3), no registrations (REG-6) and no host child running. It then reads
// what DMN-4 kept, under the directories' objects and bindings (OBJ-6, BIND-3).
func (s *service) start() error {
	s.boot, s.startedAt = randomHex(8), s.opts.Now()
	key, err := newSigningKey(s.opts.Now())
	if err != nil {
		return err
	}
	s.keys = []*signingKey{key}
	s.host = v1alpha1.Host{
		State: v1alpha1.HostStopped, Since: s.opts.Now().UTC().Truncate(time.Second),
		Message: "the host child has not started",
	}
	// SetLoginFolders adds those of the engines with login folders. No session runs at a start (LOGIN-9).
	s.logins = map[string]*login{}
	kept, err := s.load()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.placeID = kept.PlaceID; s.placeID == "" {
		s.placeID = newUUID()
	}
	if kept.BotUIDs != nil {
		s.botUIDs = kept.BotUIDs
	}
	for _, name := range kept.ConfinedBots {
		s.botConfined[name] = true
	}
	if kept.WorksFor != nil {
		s.worksFor = kept.WorksFor
	}
	if kept.Isolation != nil {
		s.said = kept.Isolation
	}
	if kept.Homes != nil {
		s.homes = kept.Homes
	}
	dropped := s.scanBindingsLocked()
	dropped = s.restoreBindingsLocked(kept.Bindings) || dropped
	dropped = s.scanDeclarationsLocked() || dropped
	dropped = s.restoreObjectsLocked(kept.Objects) || dropped
	dropped = s.restoreStoppedLocked(kept.Stopped, kept.Stopping) || dropped
	dropped = s.settleSidesLocked() || dropped
	dropped = s.restoreToolsLocked(kept.Tools) || dropped
	// What an upgrade finds in the classes is kept at once, so that a class gone later takes no Bot's
	// home with it.
	dropped = s.holdHomesLocked() || dropped
	if kept.DeveloperMode {
		s.developerModeChangedLocked()
		dropped = true
	}
	if !s.unread {
		if err := s.dropAbsentLocked(); err != nil {
			return err
		}
	}
	if kept.PlaceID == "" || dropped {
		if err := s.saveLocked(); err != nil {
			return err
		}
	}
	return nil
}

// dropAbsentLocked drops what the daemon keeps of Bots the place holds no more. s.mu is held.
func (s *service) dropAbsentLocked() error {
	for _, names := range []map[string]string{s.botUIDs, s.worksFor} {
		for name := range names {
			if _, ok := s.objects[v1alpha1.KindBot+"/"+name]; !ok && !s.withheld[name] {
				s.forgetUIDLocked(name)
			}
		}
	}
	if err := s.sweepMessagesLocked(); err != nil {
		return err
	}

	return s.sweepAttachmentsLocked()
}

func (s *service) Run(ctx context.Context) {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			s.mu.Lock()
			s.stopToolsLocked()
			s.mu.Unlock()
			return
		case <-ticker.C:
			s.Rescan()
			s.mu.Lock()
			s.ageRegistrationsLocked()
			s.rotateKeysLocked()
			s.purgeChangesLocked()
			s.ageLocked()
			s.completeStopsLocked()
			s.ageLoginsLocked()
			s.refreshAccountBotsLocked()
			s.watchIsolationLocked()
			s.mu.Unlock()
			s.sweepOwnLogins()
		}
	}
}

// changed records a change of one resource and wakes every changes request. s.mu is held.
func (s *service) changed(typ, key string) {
	s.seq++
	s.changes[changeKey{typ, key}] = changeMark{seq: s.seq, at: s.opts.Now()}
	close(s.wake)
	s.wake = make(chan struct{})
}

// position is the current position: a revision as OBJ-1 makes one, and a cursor's tail. s.mu is
// held.
func (s *service) position() string { return s.boot + "." + strconv.FormatUint(s.seq, 10) }
