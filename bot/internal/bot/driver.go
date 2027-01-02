package bot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/internal/botsession"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// sessionID is the one session the bot's process opens.
const sessionID = botsession.ID

// The session's reasons, as the status names why no task runs.
const (
	// ReasonWaitingForWorkspace: the workspace does not yet run with the adapter's token written, or
	// with the session's tokens written once the adapter's harness is checked.
	ReasonWaitingForWorkspace = "waitingForWorkspace"
	// ReasonHarnessMismatch: the adapter runs another harness than spec.agent.harness names.
	ReasonHarnessMismatch = "harnessMismatch"
	// ReasonAdapterUnavailable: the adapter is not reached, or refuses.
	ReasonAdapterUnavailable = "adapterUnavailable"
	// ReasonSourceUnavailable: the message source fails, asks to be polled later, or does not answer
	// a message's environment.
	ReasonSourceUnavailable = "messageSourceUnavailable"
	// ReasonRunEnding: a process of the run before does not end, and no task is given before it has.
	ReasonRunEnding = "runEnding"
)

// readyPoll is how often the driver looks again at a workspace that is not ready, so a session opens
// soon after it is.
const readyPoll = 500 * time.Millisecond

// maxAttempts is how many times the adapter may refuse a message's task as invalid or as conflicting
// with another task of its identifier before the message is rejected.
const maxAttempts = 3

// DriverConfig is what a Driver runs on.
type DriverConfig struct {
	Bot   *v1alpha1.Bot
	Place AdapterPlace
	// Messages is where the tasks come from. Nil, the session is opened and given no task.
	Messages MessageSource
	// Tasks is told of each message handled. Nil, no one is.
	Tasks TaskReporter
	// Environments answers the variables each message's task is given (interface 9's ENV-3). Nil, a
	// task is given none.
	Environments EnvironmentSource
	// Files puts the files each message carries in the Bot's workspace before its task is given
	// (interface 9's FILES-3). Nil, a task is given none.
	Files FileSource
	// Records keeps the outcome and result of each message a daemon holds a record of. Nil, none is
	// kept.
	Records *MessageRecords
	// Now is the clock a record's end is read from. Nil, it is time.Now.
	Now func() time.Time
	// Stops are the messages the place stopped (interface 9's STEPS-4). Nil, none is.
	Stops *Stops
	// Credentials answers the credentials the host holds now, which no step of a task may show. Nil,
	// none is held.
	Credentials func() []string
	// Drain stops the driver taking messages while it is set. Nil, it never is.
	Drain *Drain
	// UserLogin has the session's harness use the user's own login in place of the model gateway
	// (interface 2's MODEL-1), as a host at a PC sets it (interface 9's PLACE-1).
	UserLogin bool
	// RetryWait is how long the driver waits for the daemon's answer when a task failed with nothing done
	// that a second run could not repeat (ADR 0072). Zero, a failed task is not asked about.
	RetryWait time.Duration
	// LoginFolders is set where the place's Bots run on login folders (bot ADR 0109): the daemon then
	// says in Records that it stops the workspace over its engine's login, and the driver keeps there that
	// a task called a tool.
	LoginFolders bool
	Sleep        func(ctx context.Context, d time.Duration) error
	Logger       *slog.Logger
	// TracerProvider makes each task's span. Nil, it is the process's (otel.GetTracerProvider).
	TracerProvider trace.TracerProvider
	// Suggestions hands what a harness suggests the person says next to whoever gave the message, which
	// its source does not answer itself. Nil, no message a daemon gave asks for one.
	Suggestions func(ctx context.Context, message, text string) error
}

// EnvironmentSource answers the variables the task of the message whose identifier is message is
// given (interface 9's ENV-3). What it answers is held only until the task is given, and its error
// names no value.
type EnvironmentSource interface {
	Environment(ctx context.Context, message string) (map[string]string, error)
}

// FileSource has the files of the message whose identifier is message put in the Bot's workspace and
// answers where each is (interface 9's FILES-3). It answers none for a message that carries none, and
// ErrNoHome where the Bot has no workspace to put them in.
type FileSource interface {
	Files(ctx context.Context, message string) ([]hosting.MessageFile, error)
}

// ErrMessageDone is a message whose task the place ended, which is given to no adapter again
// (interface 9's ENV-4).
var ErrMessageDone = errors.New("the message's task ended at the place")

// ErrNoHome is a message's files that the place cannot put in a workspace, for the Bot has none
// (interface 9's FILES-1).
var ErrNoHome = errors.New("the place has no workspace of the Bot to put the message's files in")

// messageUnavailable is a give that could not read what its message carries, its environment or its
// files, so gave nothing.
type messageUnavailable struct {
	what string
	err  error
}

func (e *messageUnavailable) Error() string {
	return "read the message's " + e.what + ": " + e.err.Error()
}

func (e *messageUnavailable) Unwrap() error { return e.err }

// Driver is interface 2's caller for the Bot (ADR 0043 decision 7): it checks the adapter's harness,
// opens the session bot, gives a task per message, one at a time, and long-polls the events to each
// task's end. No input, event content, adapter message or token reaches a log line or the status.
type Driver struct {
	cfg    DriverConfig
	client *adapterClient
	source backoff

	// next is the events cursor of the session, current the message taken and not yet done, and given
	// whether the adapter has its task on the connection this serve opened. ended holds the end of each
	// task the session's events showed, so a task that ended before it was given, or while another
	// was current, is not waited on. said holds the text of each task's message events, where Records
	// keeps it or the source takes an answer. refused counts the refusals of the current message's task.
	next    uint64
	current *Message
	given   bool
	release string
	ended   map[string]agent.Outcome
	said    map[string][]string
	refused int
	// causes holds what the session named as the cause of each task's failure, where it named one.
	causes map[string]agent.Cause
	// words are what each task's model said, of what said holds: without the engine's own notices.
	words map[string][]string
	// run is the adapter's identifier of the current message's task: the message's, and for a run that
	// follows a failed one another of its own. acted holds the runs whose events showed a tool call, and
	// reported whether the failed run's end was told to the Tasks already.
	run      string
	attempt  int
	acted    map[string]bool
	reported bool
	// anew holds the runs whose conversation began anew, told the runs whose end the source was told, and
	// carried those that ended in a session before with an end it was not told: garam may hand such a message
	// out after another, in a session opened since.
	anew, told, carried map[string]bool
	// left is the run that ended last beside the current one: of those before it, the only one whose message may
	// still come. recalled is set once a kept end was looked for of the current run.
	left     string
	recalled bool
	// fresh is set where the session was opened anew and no task was given in it, and lost is what the
	// current run had said in the session before.
	fresh bool
	lost  []string
	// unused is set from when the session is opened anew until a task is given in it.
	unused bool
	// info is what the adapter answered of itself on this connection, and model the session's as opened.
	info  agent.Info
	model agent.Model
	// body is the session's spec as it is opened. found is set while a session that was there already may
	// hold what is not read yet of the current message, and outgrown where it is of another spec: it is read
	// to the end of what it runs, and then opened again under body.
	body            []byte
	found, outgrown bool
	// reused is set where the current message's identifier may have been another's before, as a file's name in an
	// inbox may, so what the session holds of that identifier is not the message's.
	reused bool
	// asked is set once the source was asked for the messages whose task a driver before began.
	asked bool
	// called is set once a run of the current message called a tool, in this session or one before.
	called bool
	// cutAt is when the current run was first seen to have failed in a workspace that is being stopped
	// over its login, zero where it was not.
	cutAt time.Time
	// items are the workers and subagents the current run's harness runs, oldest first (interface 9's
	// ITEM-2).
	items []*runItem
	// hearing is the wait for a person's stop of the current message, nil where none is under way.
	hearing *hearing
	// steps are the current run's, and stopped says that the adapter was asked to end it.
	steps   runSteps
	stopped bool
	// handed is set once the current message's task may have reached the adapter. workAsked is when the
	// source was last asked whether work that nobody typed may go on, and workStopped whether it said no.
	handed      bool
	workAsked   time.Time
	workStopped bool
	// ranOver is whether the place said that the current run stands no more.
	ranOver bool
	// span is the current message's task's span, ended with it.
	span trace.Span
	// suggestion is what the current run's harness suggests the person says next. It is held here until
	// the message ends, and is written to no record, status or log line.
	suggestion string

	mu     sync.Mutex
	status SessionStatus
}

// SessionStatus is what the status file says of the session: its state, why no task runs where none
// can, the last task's end, and how many messages ended each way.
type SessionStatus struct {
	State     agent.SessionState `json:"state,omitempty"`
	Reason    string             `json:"reason,omitempty"`
	LastTask  *TaskStatus        `json:"lastTask,omitempty"`
	Completed int                `json:"completed"`
	Failed    int                `json:"failed"`
	Stopped   int                `json:"stopped"`
	Rejected  int                `json:"rejected"`
}

// TaskStatus is a task's end: its identifier and outcome. The adapter's reason is its own text, and is
// kept out with the rest of what the harness says.
type TaskStatus struct {
	ID      string        `json:"id"`
	Outcome agent.Outcome `json:"outcome"`
}

// NewDriver returns a Driver under cfg.
func NewDriver(cfg DriverConfig) (*Driver, error) {
	if cfg.Bot == nil || cfg.Place == nil {
		return nil, errors.New("a driver needs the Bot and its workspace")
	}
	if cfg.Messages == nil {
		cfg.Messages = noMessages{}
	}
	if cfg.Tasks == nil {
		cfg.Tasks = noReports{}
	}
	if cfg.Drain == nil {
		cfg.Drain = &Drain{}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleep
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.TracerProvider == nil {
		cfg.TracerProvider = otel.GetTracerProvider()
	}
	return &Driver{
		cfg:    cfg,
		client: newAdapterClient(&redialer{dial: cfg.Place.Dial, sleep: cfg.Sleep, again: cfg.Place.Redialled}, cfg.Place.AdapterTokens),
		ended:  map[string]agent.Outcome{},
		causes: map[string]agent.Cause{},
		words:  map[string][]string{},
		said:   map[string][]string{},
		acted:  map[string]bool{},
		anew:   map[string]bool{},
		told:   map[string]bool{},
	}, nil
}

// Status answers the session's status.
func (d *Driver) Status() SessionStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.status
}

// errNotReady is a workspace not yet ready for the next step.
var errNotReady = errors.New("the workspace is not ready")

// Run drives the adapter until ctx ends, reading on from the last event it read. A failure leaves it
// running, and the session is opened again:
//   - every readyPoll while the workspace is not ready;
//   - at once where the adapter was not reached, the dial itself waiting DIAL-2's back-off;
//   - otherwise after a back-off from 1 second doubling to 60, reset once the session moves. An
//     adapter that refuses both its tokens, as one restarted with an empty token directory does, has
//     the workspace's tokens written again first.
//
// A task still in hand when ctx ends is not reported ended: the workspace may run it on, and the Bot's next
// Driver reads its events from the first and tells the end.
func (d *Driver) Run(ctx context.Context) {
	defer d.deafen()
	retry := backoff{}
	for ctx.Err() == nil {
		err := d.serve(ctx, retry.reset)
		if ctx.Err() != nil {
			return
		}
		wait := readyPoll
		switch {
		case errors.Is(err, errNotReady):
		case errors.Is(err, errUnreached):
			d.cfg.Logger.Warn("adapter not reached; dialling again", "error", err)
			continue
		default:
			d.cfg.Logger.Warn("session not driven; retrying", "reason", d.Status().Reason, "error", err)
			var refused *adapterRefusal
			if errors.As(err, &refused) && refused.Status == http.StatusUnauthorized {
				d.cfg.Place.Rewrite()
			}
			wait = retry.next(err)
		}
		if d.cfg.Sleep(ctx, wait) != nil {
			return
		}
	}
}

func (d *Driver) setReason(reason string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status.Reason = reason
}

func (d *Driver) setState(state agent.SessionState) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status.State = state
}

// serve checks the adapter's harness once its token is written, opens the session once its tokens are,
// and drives its tasks until a call fails. progressed is told each time the session moves, a task
// given or an event read, so the back-off starts again; opening the session alone is not a move, so a
// task refused on every connection is retried less and less often.
func (d *Driver) serve(ctx context.Context, progressed func()) error {
	d.given = false
	if written, writing := d.cfg.Place.AdapterTokens(); written == "" && writing == "" {
		d.setReason(ReasonWaitingForWorkspace)
		return errNotReady
	}
	var info agent.Info
	if _, err := d.client.call(ctx, http.MethodGet, "info", nil, &info); err != nil {
		d.setReason(ReasonAdapterUnavailable)
		return err
	}
	if info.Harness != d.cfg.Bot.Spec.Agent.Harness {
		d.setReason(ReasonHarnessMismatch)
		return fmt.Errorf("the adapter runs the harness %q, and the Bot names %q", info.Harness, d.cfg.Bot.Spec.Agent.Harness)
	}
	// An adapter before 0.4.0 refuses the member (WIRE-1), and without it the session would not use
	// the login the place asks for.
	if d.cfg.UserLogin && !releaseAtLeast(info.SpecRelease, 0, 4) {
		d.setReason(ReasonAdapterUnavailable)
		return fmt.Errorf("the adapter of release %q takes no user's login, added in 0.4.0", info.SpecRelease)
	}
	// An adapter before 0.9.0 has no home to write the declared configuration into, and the Bot does
	// not run without it (DEF-2, ADR 0074 decision 4).
	if len(d.cfg.Bot.Spec.Persona.Config) > 0 && !releaseAtLeast(info.SpecRelease, 0, 9) {
		d.setReason(ReasonAdapterUnavailable)
		return fmt.Errorf("the adapter of release %q writes no harness configuration, added in 0.9.0", info.SpecRelease)
	}
	// An adapter before 0.15.0 refuses the member (WIRE-1), and a confined Bot runs in no session that is
	// not (CONF-1).
	if d.cfg.Bot.Spec.Agent.Confined && !releaseAtLeast(info.SpecRelease, 0, 15) {
		d.setReason(ReasonAdapterUnavailable)
		return fmt.Errorf("the adapter of release %q confines no harness, added in 0.15.0", info.SpecRelease)
	}
	d.release = info.SpecRelease
	space, ready := d.cfg.Place.Session()
	if !ready {
		d.setReason(ReasonWaitingForWorkspace)
		return errNotReady
	}
	// With no model named and no login to use, the session would name none, which the adapter
	// refuses (SES-1): it is not asked.
	if space.Model.BaseURL == "" && !d.cfg.UserLogin {
		if d.Status().Reason != ReasonAdapterUnavailable {
			d.cfg.Logger.Warn("session not opened: the workspace names no model and there is no login to use")
		}
		d.setReason(ReasonAdapterUnavailable)
		return errNotReady
	}
	// An adapter before 0.23.0 refuses the member (WIRE-1), and would
	// ask the cloud in another form.
	if space.Model.Cloud != nil && !releaseAtLeast(info.SpecRelease, 0, 23) {
		d.setReason(ReasonAdapterUnavailable)
		return fmt.Errorf("the adapter of release %q asks no cloud's own model API, added in 0.23.0", info.SpecRelease)
	}
	d.info = info
	if err := d.open(ctx, d.spec(space, info)); err != nil {
		d.setReason(ReasonAdapterUnavailable)
		return err
	}
	if d.found {
		if err := d.stopLeft(ctx); err != nil {
			d.setReason(ReasonAdapterUnavailable)
			return err
		}
	}
	d.setReason("")
	for {
		if err := d.step(ctx, progressed); err != nil {
			var unavailable *messageUnavailable
			switch {
			case errors.Is(err, errNotReady):
				d.setReason(ReasonWaitingForWorkspace)
			case ctx.Err() == nil && !errors.As(err, &unavailable):
				d.setReason(ReasonAdapterUnavailable)
			}
			return err
		}
	}
}

// home is the definition persona declares, which the adapter writes into the Bot's home.
func home(persona v1alpha1.Persona) *agent.Home {
	h := &agent.Home{Soul: persona.Soul, Instructions: persona.Instructions}
	for _, f := range persona.Config {
		h.Config = append(h.Config, agent.HomeFile{Path: f.Path, Content: f.Content})
	}

	return h
}

// runs is the model the harness runs where the Bot declares declared: declared itself, unless the place names
// the models its route is for and that is none of them (WS-1).
func runs(place access.Model, declared string) string {
	if len(place.Runs) == 0 || slices.Contains(place.Runs, declared) {
		return declared
	}

	return place.Runs[0]
}

// spec is the session's spec: the Bot, its instructions, the egress gateway's listener the workspace
// reaches its model at with the file its key is written to (MODEL-1), and the tools it reaches, each
// with the token file its token is written to. An adapter of a release before 0.11.0 refuses the key
// file (WIRE-1), so its session is refused rather than run on the model gateway it knew. Where the
// place gives a tool's trust, its file is named to an adapter of 0.3.0 or later, which knows the member
// (TOOL-2, WIRE-1); an earlier one verifies against its system's roots. A tool at a socket is named to an adapter of 0.7.0 or later alone (TOOL-3).
// A service the place reaches by a route of its egress gateway is named to an adapter that answers it,
// with the placeholder the place gave (SVC-1, SVC-2 of interfaces 1 and 2).
func (d *Driver) spec(space access.Workspace, info agent.Info) agent.SessionSpec {
	bot := d.cfg.Bot
	spec := agent.SessionSpec{
		Bot:          agent.Bot{Name: bot.Name},
		Instructions: bot.Spec.Persona.Instructions,
		Model:        agent.Model{BaseURL: space.Model.BaseURL, KeyFile: ModelKeyPath, Name: runs(space.Model, bot.Spec.Agent.Model)},
	}
	if c := space.Model.Cloud; c != nil {
		spec.Model.Cloud = &agent.Cloud{API: c.API, Region: c.Region, Project: c.Project}
	}
	if releaseAtLeast(info.SpecRelease, 0, 9) {
		// The Bot's home holds its whole definition, as its declaration states it, and the session
		// carries no instructions of its own (HOME-1, ADR 0059 decision 4, ADR 0074).
		spec.Home = home(bot.Spec.Persona)
		spec.Confined = bot.Spec.Agent.Confined
		spec.Instructions = ""
	} else if soul := bot.Spec.Persona.Soul; soul != "" {
		// An earlier adapter has no home to write the SOUL into, so its instructions begin with it
		// (DEF-1, ADR 0074 decision 3).
		spec.Instructions = strings.TrimSpace(soul + "\n\n" + spec.Instructions)
	}
	// A workspace that names a model has its harness reach it there, also at a PC, where an llm
	// secret its Machine binds stands in for the owner's login (interface 12 LINK-6).
	if d.cfg.UserLogin && space.Model.BaseURL == "" {
		spec.Model = agent.Model{UserLogin: true, Name: bot.Spec.Agent.Model}
	}
	for _, tool := range space.Tools {
		named := agent.Tool{Name: tool.Name, URL: tool.URL, TokenFile: ToolTokenPath(tool.Name)}
		if tool.Socket != "" {
			// A tool at a socket is named to an adapter that knows the member alone (TOOL-3); an
			// earlier one would refuse the session, so its harness goes without the tool.
			if !releaseAtLeast(info.SpecRelease, 0, 7) {
				continue
			}
			named.URL, named.Socket = "", tool.Socket
		}
		if tool.Trust != "" && releaseAtLeast(info.SpecRelease, 0, 3) {
			named.TrustFile = ToolTrustPath(tool.Name)
		}
		spec.Tools = append(spec.Tools, named)
	}
	// An adapter of 0.25.0 or later takes what the controller calls the bot, which a body's alone shows its
	// harness: every other harness is told by its tool servers (IDENT-1).
	if id := space.Identity; id != nil && info.Harness == bodyHarness && releaseAtLeast(info.SpecRelease, 0, 25) {
		spec.Identity = &agent.Identity{Name: id.Name, Owner: id.Owner}
	}
	// A service is named without a token file from release 0.12.0 on (SVC-1); an earlier adapter
	// would refuse the session or wait for a file, so its harness goes without the service.
	if releaseAtLeast(info.SpecRelease, 0, 12) {
		for _, s := range d.cfg.Place.Services() {
			// The place names the stand-in the workspace's client sends, or reaches the service by none:
			// the runtime holds no other and writes no file for a service the place does not reach.
			if placeholder := space.Services[s.Name]; placeholder != "" && slices.Contains(info.Services, s.Name) {
				spec.Services = append(spec.Services, agent.Service{Name: s.Name, URL: s.Server, Placeholder: placeholder})
			}
		}
	}
	return spec
}

// open opens the session bot under spec. One the adapter holds already, from an earlier process or
// connection, may run the current message's task or hold its end, which is read before the task is given
// (catchUp). One of another spec is kept until then, and opened again under spec after.
func (d *Driver) open(ctx context.Context, spec agent.SessionSpec) error {
	// Without HTML escaping a string of the declaration's definition is at most twice its UTF-8 in
	// the body, which keeps the spec under the adapter's 1 MiB (ADR 0074 decision 2).
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(spec); err != nil {
		return err
	}
	d.body = bytes.TrimSuffix(encoded.Bytes(), []byte("\n"))
	d.model = spec.Model

	return d.put(ctx)
}

// reopen deletes the session of another spec, which holds nothing of the current message, and opens it under
// the Bot's.
func (d *Driver) reopen(ctx context.Context) error {
	if _, err := d.client.call(ctx, http.MethodDelete, "sessions/"+sessionID, nil, nil); err != nil {
		return err
	}

	return d.put(ctx)
}

// put opens the session. One opened anew numbers its events from 1 and holds no task, so the current task is
// given to it again: after a workspace restart, a task runs a second time.
func (d *Driver) put(ctx context.Context) error {
	status, err := d.client.call(ctx, http.MethodPut, "sessions/"+sessionID, d.body, nil)
	var refused *adapterRefusal
	d.outgrown = errors.As(err, &refused) && refused.Code == agent.CodeConflict
	if err != nil && !d.outgrown {
		return err
	}
	d.found = d.outgrown || status != http.StatusCreated
	if !d.found {
		d.fresh, d.unused, d.lost = true, true, d.said[d.run]
		d.next = 0
		if err := d.keepLeft(); err != nil {
			d.cfg.Logger.Error("the end of a task that nobody was told of is not kept; a host started anew may run it again", "task", d.left, "error", err)
		}
		d.carry()
		d.cfg.Logger.Info("session opened", "session", sessionID)
	}
	return nil
}

// carry drops what the session before showed of its tasks, but for each that ended and is not the current one:
// where its end was not told, its message comes again and runs no second time.
func (d *Driver) carry() {
	d.carried = map[string]bool{}
	for run := range d.ended {
		if run != d.run && !d.told[run] {
			d.carried[run] = true
		}
	}
	gone := func(run string) bool { return !d.carried[run] }
	maps.DeleteFunc(d.ended, func(run string, _ agent.Outcome) bool { return gone(run) })
	maps.DeleteFunc(d.said, func(run string, _ []string) bool { return gone(run) })
	maps.DeleteFunc(d.causes, func(run string, _ agent.Cause) bool { return gone(run) })
	maps.DeleteFunc(d.words, func(run string, _ []string) bool { return gone(run) })
	for _, of := range []map[string]bool{d.acted, d.anew, d.told} {
		maps.DeleteFunc(of, func(run string, _ bool) bool { return gone(run) })
	}
}

// catchUp reads what the session, found there, holds: every event so far, and whether it runs the current
// message's task, which is then as good as given. A session of another spec that runs none is opened again
// once the current message's end was not in it.
func (d *Driver) catchUp(ctx context.Context) error {
	var session agent.Session
	if _, err := d.client.call(ctx, http.MethodGet, "sessions/"+sessionID, nil, &session); err != nil {
		return err
	}
	for {
		before := d.next
		if err := d.read(ctx, 0); err != nil {
			return err
		}
		if d.next == before {
			break
		}
	}
	if session.State == agent.SessionWorking && session.Task == d.run {
		// The way of a process before this one ends with it, and the run goes on with one of its own.
		// One of a run that stands no more is stopped by the next step.
		err := d.cfg.Place.BeginRun(ctx, d.run, d.current.run, d.endsRuns())
		if d.ranOver = errors.Is(err, ErrRunOver); err != nil && !d.ranOver {
			return err
		}
		d.given = true
		d.noteGiven(false)
	}
	if _, ended := d.ended[d.run]; ended || session.Task != "" {
		// Another spec's is looked at again once what it runs has ended.
		d.found = d.outgrown
		return nil
	}
	d.found = false
	if d.outgrown {
		return d.reopen(ctx)
	}

	return nil
}

// reopenUnused opens a session of another spec that was given no task anew, before a message waits for it.
func (d *Driver) reopenUnused(ctx context.Context) error {
	var session agent.Session
	if _, err := d.client.call(ctx, http.MethodGet, "sessions/"+sessionID, nil, &session); err != nil {
		return err
	}
	if _, next, err := d.client.events(ctx, sessionID, 0, 0); err != nil || next > 0 || session.Task != "" {
		return err
	}

	return d.reopen(ctx)
}

// followModel opens the session again where the place now names another route to the model, or another model of
// it, than the session was opened with, before a task is given in it, and reports whether it did. A session that
// runs a task keeps it, and one that goes from a login to a route or back is of another workspace.
func (d *Driver) followModel(ctx context.Context) (bool, error) {
	space, ready := d.cfg.Place.Session()
	if !ready || space.Model.BaseURL == "" || d.model.BaseURL == "" {
		return false, nil
	}
	spec := d.spec(space, d.info)
	if reflect.DeepEqual(spec.Model, d.model) {
		return false, nil
	}
	var session agent.Session
	if _, err := d.client.call(ctx, http.MethodGet, "sessions/"+sessionID, nil, &session); err != nil || session.Task != "" {
		return false, err
	}
	if _, err := d.client.call(ctx, http.MethodDelete, "sessions/"+sessionID, nil, nil); err != nil {
		return false, err
	}

	return true, d.open(ctx, spec)
}

// step takes the next message where none is current, gives its task where the adapter does not have
// it, and reads the session's events once, holding up to MaxWait for one.
func (d *Driver) step(ctx context.Context, progressed func()) error {
	if d.current == nil {
		if d.outgrown {
			if err := d.reopenUnused(ctx); err != nil {
				return err
			}
		}
		m, err := d.take(ctx)
		if err != nil {
			return err
		}
		attempt, done, err := d.kept(ctx, m)
		if err != nil || done {
			return err
		}
		if d.reused && d.cfg.Records != nil {
			if err := d.cfg.Records.dropEnd(m.ID); err != nil {
				return err
			}
		}
		d.recalled = false
		d.current, d.given, d.refused, d.run, d.attempt = &m, false, 0, m.ID, attempt
		if attempt > 0 {
			d.run = taskRun(m.ID, attempt)
		}
		if d.reused && d.carried[d.run] {
			delete(d.ended, d.run)
			delete(d.said, d.run)
			delete(d.acted, d.run)
		}
		d.span = d.startTask(ctx, m)
		// The message's identifier names the task of the Bot's tool calls (interface 9's TASK-1).
		message := ""
		if ValidTaskID(m.ID) {
			message = m.ID
		}
		d.cfg.Tasks.TaskStarted(summaryOf(m), message)
		if !taskID.MatchString(m.ID) || m.Content == nil {
			d.cfg.Logger.Warn("message is no task; rejected", "task", m.ID)
			return d.finish(ctx, OutcomeRejected)
		}
		if turn, ok := m.Content.(Chat); ok && !d.bodyTakes(turn) {
			d.cfg.Logger.Warn("turn is not one the body takes; not given to it", "task", m.ID,
				"kind", turn.Kind, "outside", turn.Outside)
			d.said[d.run] = []string{NoticeNotAPersons}
			return d.finish(ctx, OutcomeRejected)
		}
	}
	if !d.recalled {
		if err := d.recall(); err != nil {
			return err
		}
	}
	if d.found && d.reused {
		d.found = false
		if d.outgrown {
			if err := d.reopen(ctx); err != nil {
				return err
			}
		}
	}
	d.hear(ctx)
	stops, over, halt := d.cfg.Stops.next(), d.cfg.Place.RunOver(), d.halt()
	if d.steps.redactor == nil && (d.found || d.given) {
		d.knowEnvironment(ctx)
	}
	if _, ended := d.ended[d.run]; d.found && !ended {
		if err := d.catchUp(ctx); err != nil {
			return err
		}
	}
	if d.fresh {
		if d.cutOff() {
			d.cfg.Logger.Warn("work was cut off with its workspace; not run again", "task", d.current.ID)
			return d.leave(ctx)
		}
		if ended, err := d.cutShort(ctx); err != nil || ended {
			return err
		}
		d.fresh = false
	}
	if outcome, ok := d.ended[d.run]; ok {
		d.cfg.Place.EndRun(ctx)
		// The session ended the task before: given by an earlier process, or ended while another
		// task was current.
		if cut, err := d.cutByLogin(ctx, outcome); err != nil || cut {
			return err
		}
		return d.settle(ctx, outcome)
	}
	// A stopped message is never begun (STEPS-4), nor is a run that stands no more given again.
	stop := d.runOver() || d.cfg.Stops.has(d.current.ID) || d.halted()
	if stop && !d.given {
		return d.finish(ctx, agent.OutcomeStopped)
	}
	if !d.given && !d.outgrown {
		if moved, err := d.followModel(ctx); err != nil || moved {
			return err
		}
		if err := d.give(ctx); err != nil {
			var refused *adapterRefusal
			if !errors.As(err, &refused) || refused.Code != agent.CodeBusy {
				return err
			}
			// Another task of the session runs, given by an earlier process: its end is read below,
			// and the current one is given after it.
		} else {
			progressed()
		}
		if d.current == nil {
			return nil
		}
	}
	d.setState(agent.SessionWorking)
	before := d.next
	if (stop || d.workOver(ctx)) && !d.stopped {
		held, err := d.stopTask(ctx)
		if err != nil {
			return err
		}
		if !held {
			return d.finish(ctx, agent.OutcomeStopped)
		}
		d.stopped = true
	}
	if d.stopped {
		stops, over, halt = nil, nil, nil
	}
	if err := d.readUntilStopped(ctx, stops, over, halt, d.eventsWait()); err != nil {
		return err
	}
	if d.next > before {
		progressed()
	}
	if outcome, ok := d.ended[d.run]; ok && d.given {
		d.cfg.Place.EndRun(ctx)
		if cut, err := d.cutByLogin(ctx, outcome); err != nil || cut {
			return err
		}
		return d.settle(ctx, outcome)
	}
	return nil
}

// recall notes the end of the current message's task that a workspace of before kept as it ended, so that the
// task is not run again.
func (d *Driver) recall() error {
	if _, known := d.ended[d.run]; !known && d.cfg.Records != nil {
		events, err := d.cfg.Records.EndOf(d.run)
		if err != nil {
			return err
		}
		d.note(events)
	}
	d.recalled = true

	return nil
}

// keepLeft keeps the end of the run left on disk: its session is gone, and this host may end before its message
// comes.
func (d *Driver) keepLeft() error {
	run := d.left
	if run == "" || run == d.run || d.told[run] || d.cfg.Records == nil {
		return nil
	}
	var events []agent.Event
	if text := cut(strings.Join(d.said[run], "\n\n")); text != "" {
		events = append(events, agent.Event{Task: run, Type: agent.EventMessage, Text: text})
	}
	if d.anew[run] {
		events = append(events, agent.Event{Task: run, Type: agent.EventConversationStarted})
	}
	if d.acted[run] {
		events = append(events, agent.Event{Task: run, Type: agent.EventToolCall})
	}
	if _, err := d.cfg.Records.KeepEnd(append(events, agent.Event{Task: run, Type: agent.EventTaskDone, Outcome: d.ended[run], Cause: d.causes[run]})); err != nil {
		return err
	}
	d.left = ""

	return nil
}

// read reads the session's events after the last one read, holding up to wait seconds for one.
func (d *Driver) read(ctx context.Context, wait int) error {
	events, next, err := d.client.events(ctx, sessionID, d.next, wait)
	if err != nil {
		return err
	}
	d.next = next
	if d.steps.redactor != nil && d.cfg.Credentials != nil && len(events) > 0 {
		d.steps.know(d.cfg.Credentials())
	}
	d.note(events)

	return nil
}

// note keeps what events tell: what each task said, whether it called a tool, and its end.
func (d *Driver) note(events []agent.Event) {
	d.noteActed(events)
	for _, event := range events {
		d.cfg.Logger.Info("event", "task", event.Task, "type", event.Type)
		// A subagent's words are its own, not the task's answer (interface 2's SUB-1).
		if event.Type == agent.EventMessage && d.keepsSaid() && event.Parent == "" {
			d.said[event.Task] = joined(d.said[event.Task], event)
			if !event.Notice {
				d.words[event.Task] = joined(d.words[event.Task], event)
			}
		}
		if event.Task == d.run {
			d.trackItem(event)
			d.trackStep(event)
			if event.Type == agent.EventUsage && event.Usage != nil {
				d.cfg.Tasks.Usage(*event.Usage)
			}
			if event.Type == agent.EventSuggestion {
				d.suggestion = event.Text
			}
		}
		if event.Type == agent.EventConversationStarted {
			d.anew[event.Task] = true
			if event.Task == d.run {
				d.noteAnew()
			}
		}
		if event.Type == agent.EventToolCall || event.Type == agent.EventToolResult {
			d.acted[event.Task] = true
		}
		if event.Type == agent.EventTaskDone {
			d.ended[event.Task] = event.Outcome
			d.causes[event.Task] = event.Cause
			if event.Task != d.run {
				d.left = event.Task
			}
			if event.Outcome == agent.OutcomeFailed {
				d.cfg.Logger.Warn("task failed", "task", event.Task, "reason", failureReason(event.Reason))
			}
		}
	}
}

// joined is said with the message event tells: a long one comes as several events, and is one
// (interface 2's STEP-3).
func joined(said []string, event agent.Event) []string {
	if event.Continued && len(said) > 0 {
		said[len(said)-1] += event.Text
		return said
	}
	return append(said, event.Text)
}

// noteActed keeps that the current message called a tool, at its first call, and on disk for a later
// host too. A record that cannot be written stops no task.
func (d *Driver) noteActed(events []agent.Event) {
	if d.called || !slices.ContainsFunc(events, func(e agent.Event) bool {
		return e.Task == d.run && (e.Type == agent.EventToolCall || e.Type == agent.EventToolResult)
	}) {
		return
	}
	d.called = true
	if !d.watchesLogin() {
		return
	}
	if err := d.cfg.Records.Acted(d.current.ID); err != nil {
		d.cfg.Logger.Error("that a task called a tool was not kept; a host started anew may run it again where its login ends", "task", d.current.ID, "error", err)
	}
}

// watchesLogin reports whether the daemon may stop the current message's run over its engine's login.
func (d *Driver) watchesLogin() bool {
	return d.cfg.LoginFolders && d.cfg.Records != nil && ValidTaskID(d.current.ID)
}

// loginStopWait is how long a failed run waits for the end of a workspace that the daemon said it stops.
// Past it the workspace was not stopped after all, and the failure is the run's own.
const loginStopWait = time.Minute

// cutByLogin answers whether the current run failed because the daemon stops the workspace over the
// engine's login: the engine ends with the workspace, and its adapter reports a failure before it does.
// A run that called a tool ends there. For one that called none it answers errNotReady until the
// session of the workspace's next start, where the task is given again.
func (d *Driver) cutByLogin(ctx context.Context, outcome agent.Outcome) (bool, error) {
	if outcome != agent.OutcomeFailed {
		return false, nil
	}
	stopped, acted, err := d.loginStopped()
	if err != nil || !stopped {
		return false, err
	}
	if acted {
		return true, d.endByLogin(ctx, d.said[d.run])
	}
	if d.cutAt.IsZero() {
		d.cutAt = d.cfg.Now()
	}
	if d.cfg.Now().Sub(d.cutAt) >= loginStopWait {
		return false, d.cfg.Records.LoginStopSeen()
	}
	return false, errNotReady
}

// cutShort ends the current message in a session opened anew where its run called a tool before the
// daemon stopped the workspace over the engine's login: run again, it would do that twice (bot ADR
// 0109). It answers whether it did. A run that called none is given again, once the login is there, also
// where it failed as its workspace ended. One that completed before is no such run.
func (d *Driver) cutShort(ctx context.Context) (bool, error) {
	if err := d.recall(); err != nil {
		return false, err
	}
	outcome, ended := d.ended[d.run]
	if ended && outcome != agent.OutcomeFailed {
		return false, nil
	}
	stopped, acted, err := d.loginStopped()
	if err != nil || !stopped {
		return false, err
	}
	d.cutAt = time.Time{}
	if acted {
		if ended {
			d.lost = d.said[d.run]
		}
		return true, d.endByLogin(ctx, d.lost)
	}
	if ended {
		if err := d.cfg.Records.dropEnd(d.current.ID); err != nil {
			return false, err
		}
		delete(d.ended, d.run)
		delete(d.said, d.run)
	}
	return false, d.cfg.Records.LoginStopSeen()
}

func (d *Driver) loginStopped() (stopped, acted bool, err error) {
	if !d.watchesLogin() {
		return false, false, nil
	}
	stopped, acted, err = d.cfg.Records.CutShort(d.current.ID)
	return stopped, acted || d.called, err
}

// endByLogin ends the current message as one its engine's login cut short, having said said.
func (d *Driver) endByLogin(ctx context.Context, said []string) error {
	d.cfg.Logger.Warn("task stopped with its engine's login after it called a tool; not run again", "task", d.current.ID)
	if err := d.cfg.Records.EndedByLogin(d.current.ID); err != nil {
		return err
	}
	d.said[d.run] = said
	if err := d.finish(ctx, agent.OutcomeFailed); err != nil {
		return err
	}
	return d.cfg.Records.LoginStopSeen()
}

// keepsSaid answers whether the text of a task's message events is kept: where Records keeps it, or
// where the source takes a task's answer (ADR 0105).
func (d *Driver) keepsSaid() bool {
	_, answers := d.cfg.Messages.(Answerer)
	return d.cfg.Records != nil || answers
}

// retryPoll is how often the driver reads the record for the daemon's answer to a failed task.
const retryPoll = 200 * time.Millisecond

// settle ends the current task as outcome, unless it failed having done nothing a second run could not
// repeat and the daemon moved the Bot to another engine account: then the message runs again and
// its record shows the last run's result alone (ADR 0072). A run counts as having done nothing where its
// events show no tool call and at most one message, the engine's own notice; a harness's edits to its
// workspace are not in its events, so a run that said more is not run again.
func (d *Driver) settle(ctx context.Context, outcome agent.Outcome) error {
	if outcome == agent.OutcomeFailed && d.cfg.RetryWait > 0 && d.cfg.Records != nil && ValidTaskID(d.current.ID) &&
		!d.acted[d.run] && len(d.said[d.run]) <= 1 {
		again, err := d.askAgain(ctx)
		if err != nil {
			return err
		}
		if again {
			return nil
		}
		// A message stopped while its retry was awaited ends as stopped, not as the run before did.
		if d.cfg.Stops.has(d.current.ID) {
			outcome = agent.OutcomeStopped
		}
	}
	return d.finish(ctx, outcome)
}

// askAgain tells the daemon the task failed and waits up to RetryWait for its answer, and where the
// answer is to run it again, starts the task over under an identifier of its own. A message the daemon
// holds no record of, an answer that does not come and one that says no leave the failure as the end.
func (d *Driver) askAgain(ctx context.Context) (bool, error) {
	m := *d.current
	if err := d.cfg.Records.Ask(m.ID, strings.Join(d.said[d.run], "\n\n")); err != nil {
		if errors.Is(err, ErrNoMessage) {
			return false, nil
		}
		return false, err
	}
	d.endItems()
	d.endSteps()
	d.cfg.Tasks.TaskEnded(TaskFailed, nil)
	d.reported = true
	deadline := d.cfg.Now().Add(d.cfg.RetryWait)
	for {
		record, err := d.cfg.Records.Get(m.ID)
		if err != nil {
			return false, err
		}
		// A stop ends the wait (STEPS-4).
		if d.cfg.Stops.has(m.ID) {
			return false, nil
		}
		if record.Retry == RetryRun {
			d.attempt = record.Attempt
			d.cfg.Logger.Info("task failed at an account; run again", "task", m.ID, "attempt", d.attempt)
			d.run, d.suggestion = taskRun(m.ID, d.attempt), ""
			d.given, d.refused, d.reported = false, 0, false
			d.steps, d.stopped = runSteps{}, false
			d.cfg.Tasks.TaskStarted(summaryOf(m), m.ID)
			return true, nil
		}
		if record.Retry != RetryAsked || !d.cfg.Now().Before(deadline) {
			return false, nil
		}
		if err := d.cfg.Sleep(ctx, retryPoll); err != nil {
			return false, err
		}
	}
}

// confinedConversation is the one conversation of a confined Bot's tasks. The Bot's workspace is its own,
// so the name tells nothing apart there and is no secret.
const confinedConversation = "confined-conversation"

// taskRun is the adapter's identifier of the attempt-th run again of the message id's task, of at most
// 128 characters like any task's.
func taskRun(id string, attempt int) string {
	run := fmt.Sprintf("retry%d.%s", attempt, id)
	if len(run) <= 128 {
		return run
	}
	// A longer identifier keeps the head of the message's and a hash of the whole, so two messages whose
	// identifiers share a head do not share a run's.
	sum := sha256.Sum256([]byte(id))
	return run[:128-17] + "." + hex.EncodeToString(sum[:8])
}

// filesNote tells the harness where the files of its message are in its workspace.
func filesNote(files []hosting.MessageFile) string {
	var note strings.Builder
	note.WriteString("The message carries these files, put in your workspace:")
	for _, f := range files {
		fmt.Fprintf(&note, "\n- %s (%d bytes", f.Path, f.Size)
		if f.Type != "" {
			note.WriteString(", " + f.Type)
		}
		note.WriteString(")")
	}
	return note.String()
}

// give gives the current message's task. A task given before, on an earlier connection or by an
// earlier process, is given again idempotently, and runs nothing a second time (TASK-1). A task the
// adapter refuses as invalid, or as conflicting with another of its identifier, maxAttempts times
// rejects the message.
//
// A message of interface 12's identifier is given the environment the source answers for it each time
// its task is given, held in memory only until then (interface 9's ENV-3). While the source does not
// answer, the task is not given. An adapter before 0.8.0 refuses the member (WIRE-1), so a message
// whose environment is not empty is rejected there rather than run without it.
//
// A Bot that names a worker model has it given with each task (WMODEL-1), and an adapter before 0.8.0
// rejects the message likewise, rather than run the task on another model.
func (d *Driver) give(ctx context.Context) error {
	task := agent.TaskRequest{ID: d.run, Input: d.current.Content.input()}
	if releaseAtLeast(d.release, 0, 9) {
		// Under a home the identifier is also the task's worktree and branch (HOME-3), so one that
		// is no safe name is rejected as one TASK-1 does not admit is.
		if err := task.CheckHome(); err != nil {
			d.cfg.Logger.Warn("the task identifier is no safe worktree name; message rejected", "task", d.run, "reason", err)
			return d.finish(ctx, OutcomeRejected)
		}
	}
	if d.cfg.Environments != nil && ValidTaskID(d.current.ID) {
		// Asking the place what a task begins with begins its turn (interface 12's MSG-20), so it is not asked
		// while the session runs another.
		if other, err := d.runsAnother(ctx); err != nil {
			return err
		} else if other {
			return &adapterRefusal{Status: http.StatusConflict, Code: agent.CodeBusy}
		}
		env, err := d.cfg.Environments.Environment(ctx, d.current.ID)
		if errors.Is(err, ErrMessageDone) {
			// The place ended it, or was asked to forget it, while it waited here.
			d.cfg.Logger.Info("message ended at the place; dropped", "task", d.current.ID)
			return d.finish(ctx, agent.OutcomeStopped)
		}
		if err != nil {
			d.setReason(ReasonSourceUnavailable)
			return &messageUnavailable{what: "environment", err: err}
		}
		d.know(env)
		if len(env) > 0 && !releaseAtLeast(d.release, 0, 8) {
			d.cfg.Logger.Warn("the adapter takes no task environment, added in 0.8.0; message rejected", "task", d.current.ID)
			return d.finish(ctx, OutcomeRejected)
		}
		task.Environment = env
	} else {
		d.know(nil)
	}
	var files string
	if d.cfg.Files != nil && ValidTaskID(d.current.ID) {
		put, err := d.cfg.Files.Files(ctx, d.current.ID)
		if errors.Is(err, ErrNoHome) {
			d.cfg.Logger.Warn("the Bot has no workspace to put the message's files in; message rejected", "task", d.current.ID)
			return d.finish(ctx, OutcomeRejected)
		}
		if err != nil {
			d.setReason(ReasonSourceUnavailable)
			return &messageUnavailable{what: "files", err: err}
		}
		if len(put) > 0 {
			// The names are single components without a control character, so the note is lines.
			files = filesNote(put)
		}
	}
	task.Input = d.inputs(task.Input, files)
	// Read once the place has answered all it is asked for: what the message's client had it forget
	// meanwhile is in the record no more.
	record, err := d.record()
	if err != nil {
		return err
	}
	// A chat turn, a message whose client named its conversation, and every task of a confined Bot (CONF-1) are
	// of a conversation. An adapter before 0.13.0 refuses the member (WIRE-1), so its turns are each a
	// conversation of their own, as they were.
	if releaseAtLeast(d.release, 0, 13) {
		task.Conversation = record.Conversation
		if turn, ok := d.current.Content.(Chat); ok {
			task.Conversation = turn.Conversation
		}
	}
	if d.cfg.Bot.Spec.Agent.Confined {
		task.Conversation = confinedConversation
	} else if record.Conversation != "" && task.Conversation == record.Conversation && releaseAtLeast(d.release, 0, 19) {
		// An adapter before 0.19.0 refuses the member, and begins the conversation without it.
		task.Earlier = record.Earlier
	}
	if model := d.cfg.Bot.Spec.Agent.WorkerModel; model != "" {
		if !releaseAtLeast(d.release, 0, 8) {
			d.cfg.Logger.Warn("the adapter takes no task model, added in 0.8.0; message rejected", "task", d.current.ID)
			return d.finish(ctx, OutcomeRejected)
		}
		space, _ := d.cfg.Place.Session()
		task.Model = runs(space.Model, model)
	}
	// An adapter before 0.18.0 refuses the member (WIRE-1), and gives no suggestion.
	if releaseAtLeast(d.release, 0, 18) {
		task.Suggest = d.current.suggest || d.cfg.Suggestions != nil && record.Suggest
	}
	body, err := json.Marshal(task)
	if err != nil {
		return err
	}
	if d.workOnTheWrongAdapter() {
		d.cfg.Logger.Warn("the adapter gives a run no way any more; work is left to be handed out again", "task", d.current.ID)
		return d.leave(ctx)
	}
	if stopped, err := d.beginRun(ctx); err != nil {
		return err
	} else if stopped {
		return d.finish(ctx, agent.OutcomeStopped)
	}
	if may, err := d.mayBegin(ctx); err != nil {
		return err
	} else if !may {
		return d.leave(ctx)
	}
	d.handed = true
	_, err = d.client.call(ctx, http.MethodPost, "sessions/"+sessionID+"/tasks", body, nil)
	var refused *adapterRefusal
	if errors.As(err, &refused) && refused.Code == agent.CodeConflict && releaseAtLeast(d.release, 0, 18) {
		// An earlier process may have given the turn with the other answer to whether it asks for a
		// suggestion, which is nothing else of the turn.
		task.Suggest = !task.Suggest
		if body, err = json.Marshal(task); err != nil {
			return err
		}
		_, err = d.client.call(ctx, http.MethodPost, "sessions/"+sessionID+"/tasks", body, nil)
	}
	if errors.As(err, &refused) && refused.Code == agent.CodeConflict && task.Conversation != "" {
		// The adapter may hold the turn as an earlier process gave it, before garam or that process named
		// conversations: it is the same turn, whose end is waited for as any other's.
		task.Conversation, task.Earlier, task.Suggest = "", "", false
		if body, err = json.Marshal(task); err != nil {
			return err
		}
		_, err = d.client.call(ctx, http.MethodPost, "sessions/"+sessionID+"/tasks", body, nil)
	}
	if errors.As(err, &refused) && (refused.Code == agent.CodeInvalid || refused.Code == agent.CodeConflict) {
		d.refused++
		if d.refused >= maxAttempts {
			d.cfg.Logger.Warn("task refused; message rejected", "task", d.current.ID, "code", refused.Code, "attempts", d.refused)
			return d.finish(ctx, OutcomeRejected)
		}
	}
	if err != nil {
		return err
	}
	d.given = true
	d.noteGiven(d.unused)
	d.unused = false
	d.cfg.Logger.Info("task given", "task", d.current.ID)
	return nil
}

// endingPoll is how often the driver looks whether what a run left has ended, and endingTold after how
// many looks the status says that it has not.
const (
	endingPoll = time.Second
	endingTold = 10
)

// saysEnding is whether the adapter's session reads `ending` (interface 2's LEFT-1).
func (d *Driver) saysEnding() bool { return releaseAtLeast(d.release, 0, 21) }

// runsAnother reports whether the adapter's session runs a task that is not the current run.
func (d *Driver) runsAnother(ctx context.Context) (bool, error) {
	var session agent.Session
	if _, err := d.client.call(ctx, http.MethodGet, "sessions/"+sessionID, nil, &session); err != nil {
		return false, err
	}

	return session.Task != "" && session.Task != d.run, nil
}

// beginRun gives the current run its own way once nothing of a run before is left, for a process of
// that one could read its tokens otherwise. It reports whether the message was stopped meanwhile, as one
// whose run garam says stands no more is, and
// answers a session that runs another task as the adapter does. Where the adapter cannot tell what is
// left, the run has no way of its own.
func (d *Driver) beginRun(ctx context.Context) (stopped bool, err error) {
	for looks := 0; d.saysEnding(); looks++ {
		var session agent.Session
		if _, err := d.client.call(ctx, http.MethodGet, "sessions/"+sessionID, nil, &session); err != nil {
			return false, err
		}
		if session.Task != "" && session.Task != d.run {
			return false, &adapterRefusal{Status: http.StatusConflict, Code: agent.CodeBusy}
		}
		if session.State != agent.SessionEnding {
			break
		}
		if d.cfg.Stops.has(d.current.ID) || d.halted() {
			if session.Task != "" {
				// A process before this one gave it, and it waits at the adapter.
				_, err = d.stopTask(ctx)
			}
			return true, err
		}
		if looks == endingTold {
			d.cfg.Logger.Warn("a process of the run before does not end; the task waits", "task", d.current.ID)
			d.setReason(ReasonRunEnding)
			defer d.setReason("")
		}
		if err := d.cfg.Sleep(ctx, endingPoll); err != nil {
			return false, err
		}
	}

	err = d.cfg.Place.BeginRun(ctx, d.run, d.current.run, d.endsRuns())
	if errors.Is(err, ErrRunOver) {
		d.ranOver = true
		return true, nil
	}

	return false, err
}

// endsRuns is whether the adapter tells when nothing of a run is left.
func (d *Driver) endsRuns() bool { return d.saysEnding() && d.info.SeesLeft }

// noteGiven keeps that the adapter has the current run, anew where its session held no task before. A record
// that cannot be written stops no task.
func (d *Driver) noteGiven(anew bool) {
	if d.cfg.Records == nil || !ValidTaskID(d.current.ID) {
		return
	}
	if err := d.cfg.Records.Gave(d.current.ID, d.run, anew); err != nil {
		d.cfg.Logger.Error("that a task was given was not kept; its message may not say that it runs again", "task", d.current.ID, "error", err)
	}
}

// know has the current run's steps reported, with the task's environment env and the host's
// credentials taken out of them.
func (d *Driver) know(env map[string]string) {
	values := slices.Collect(maps.Values(env))
	if d.cfg.Credentials != nil {
		values = append(values, d.cfg.Credentials()...)
	}
	d.steps.know(values)
}

// knowEnvironment reads the environment of a run given before this driver, whose steps are reported
// only once it is known.
func (d *Driver) knowEnvironment(ctx context.Context) {
	if d.cfg.Environments == nil || !ValidTaskID(d.current.ID) {
		d.know(nil)
		return
	}
	if other, err := d.runsAnother(ctx); err != nil || other {
		return
	}
	env, err := d.cfg.Environments.Environment(ctx, d.current.ID)
	if err != nil {
		d.cfg.Logger.Warn("the task's environment is not read; its steps are not reported", "task", d.current.ID, "error", err)
		return
	}
	d.know(env)
}

// ErrKeepsNoConversation is an adapter that continues no conversation, so holds none to forget.
var ErrKeepsNoConversation = errors.New("the adapter keeps no conversation, added in 0.13.0")

// ForgetConversation has the Bot's workspace remove what it holds of the conversation garam named, its
// records and its worktree (interface 2's CONV-3). The adapter refuses it while a task runs, so a caller
// tries again. The error carries nothing of what was said.
func (d *Driver) ForgetConversation(ctx context.Context, conversation string) error {
	if err := agent.CheckConversation(conversation); err != nil {
		return err
	}
	var info agent.Info
	if _, err := d.client.call(ctx, http.MethodGet, "info", nil, &info); err != nil {
		return err
	}
	if !releaseAtLeast(info.SpecRelease, 0, 13) {
		return ErrKeepsNoConversation
	}
	if _, err := d.client.call(ctx, http.MethodPost, "sessions/"+sessionID+"/conversations/"+conversation+"/forget", nil, nil); err != nil || d.cfg.Records == nil {
		return err
	}

	// Which conversation a kept end is of is not kept. The session shows the last task's still, whose workspace
	// may keep it once more.
	last, err := d.lastEnded(ctx)
	if err != nil {
		return err
	}

	return d.cfg.Records.ForgetEnds(last)
}

// lastEnded is the run the session ended last, empty for none.
func (d *Driver) lastEnded(ctx context.Context) (string, error) {
	last := ""
	for after := uint64(0); ; {
		events, next, err := d.client.events(ctx, sessionID, after, 0)
		if err != nil {
			return "", err
		}
		for _, e := range events {
			if e.Type == agent.EventTaskDone {
				last = e.Task
			}
		}
		if next <= after {
			return last, nil
		}
		after = next
	}
}

// giver is a source that gives a message by its identifier, as an inbox does.
type giver interface {
	Give(id string) (Message, bool, error)
}

// bodyHarness is the harness of a Bot's body on Adam.
const bodyHarness = "adam"

// begun is a message whose task a driver before began and that has no end yet, which goes on before any other
// begins. While the drain is set it is the one to resume alone.
func (d *Driver) begun() (Message, bool, error) {
	source, ok := d.cfg.Messages.(giver)
	if !ok || d.asked {
		return Message{}, false, nil
	}
	var ids []string
	resume := d.cfg.Drain.resumes()
	switch {
	case resume != "":
		ids = []string{resume}
	case d.cfg.Drain.takesNew() && d.cfg.Records != nil:
		ids = d.cfg.Records.Unfinished()
	}
	for _, id := range ids {
		m, held, err := source.Give(id)
		if err != nil || held {
			return m, held, err
		}
	}
	d.asked = true
	if resume != "" {
		d.cfg.Drain.finished(resume)
		d.unheld(resume)
	}

	return Message{}, false, nil
}

// unheld ends the task in hand of another driver whose message the source does not give again.
func (d *Driver) unheld(message string) {
	d.cfg.Logger.Warn("the message of the task in hand is not given again; its task is over", "task", message)
	d.cfg.Tasks.TaskEnded(TaskCancelled, nil)
}

// tokenWaiter is a source that asks with a token, which it may hold none of for a time.
type tokenWaiter interface {
	// TokenObtained is a channel closed once a token is obtained after this call.
	TokenObtained() <-chan struct{}
}

// take answers the source's next message, waiting while the drain is set. While the source fails it is polled again after a back-off
// from 1 second doubling to 60, and while it asks to be polled later, after the time it asks, at most
// 60 seconds (REN-1). One that has no token is polled again as soon as one is obtained, since that wait has a
// back-off of its own, which the two would add up.
func (d *Driver) take(ctx context.Context) (Message, error) {
	d.setState(agent.SessionIdle)
	waiter, _ := d.cfg.Messages.(tokenWaiter)
	for {
		var obtained <-chan struct{}
		if waiter != nil {
			// Taken before the poll, so a token obtained while it fails is not missed.
			obtained = waiter.TokenObtained()
		}
		m, held, err := d.begun()
		if held {
			d.cfg.Drain.holds(true)
		}
		if err == nil && !held {
			m, err = d.cfg.Drain.next(ctx, d.cfg.Messages, d.unheld)
		}
		if err == nil {
			d.source.reset()
			d.setReason("")
			return m, nil
		}
		if ctx.Err() != nil {
			return Message{}, err
		}
		d.setReason(ReasonSourceUnavailable)
		if waiter != nil && errors.Is(err, errNoControllerToken) {
			d.cfg.Logger.Warn("the bot holds no token to poll its messages with; polling as one is obtained")
			if _, err := sleepUntil(ctx, d.cfg.Sleep, lastWait, obtained); err != nil {
				return Message{}, err
			}
			continue
		}
		wait := d.source.next(err)
		var later *RetryLater
		if errors.As(err, &later) && later.After > 0 {
			wait = min(later.After, lastWait)
		} else {
			d.cfg.Logger.Warn("message source failed; polling again", "error", err)
		}
		if err := d.cfg.Sleep(ctx, wait); err != nil {
			return Message{}, err
		}
	}
}

// finish records the current message's end and acknowledges it to the source.
func (d *Driver) finish(ctx context.Context, outcome agent.Outcome) error {
	m := *d.current
	d.cfg.Place.EndRun(ctx)
	// Before the record says the task is done, so a client that reads it done finds the suggestion.
	d.handSuggestion(ctx, m, outcome)
	if err := d.keep(m.ID, outcome); err != nil {
		return err
	}
	d.cfg.Logger.Info("task done", "task", m.ID, "outcome", outcome)
	if d.reported {
		d.cfg.Tasks.TaskSettled()
	}
	d.mu.Lock()
	d.status.LastTask = &TaskStatus{ID: m.ID, Outcome: outcome}
	switch outcome {
	case agent.OutcomeCompleted:
		d.status.Completed++
	case agent.OutcomeStopped:
		d.status.Stopped++
	case OutcomeRejected:
		d.status.Rejected++
	default:
		d.status.Failed++
	}
	d.status.State = agent.SessionIdle
	d.mu.Unlock()
	if answerer, ok := d.cfg.Messages.(Answerer); ok {
		m.renewed, m.stopped = d.anew[d.run], d.workStopped || d.ranOver || d.cfg.Stops.has(m.ID) || d.halted()
		if err := answerer.Answer(ctx, m, Ended{
			Outcome: outcome, Cause: d.causes[d.run],
			Said: strings.Join(d.said[d.run], "\n\n"), Words: strings.Join(d.words[d.run], "\n\n"),
		}); err != nil {
			d.cfg.Logger.Error("message not answered", "task", m.ID, "error", err)
		}
	}
	if err := d.cfg.Messages.Done(ctx, m, outcome); err != nil {
		d.cfg.Logger.Error("message not acknowledged", "task", m.ID, "error", err)
	}
	d.letGo(outcome)
	return nil
}

// letGo has no message current any more.
func (d *Driver) letGo(outcome agent.Outcome) {
	d.deafen()
	d.cfg.Drain.finished(d.current.ID)
	if !d.reported {
		d.endItems()
		d.endSteps()
		d.cfg.Tasks.TaskEnded(taskOutcome(outcome), nil)
	}
	delete(d.said, d.run)
	delete(d.words, d.run)
	delete(d.causes, d.run)
	delete(d.acted, d.run)
	delete(d.anew, d.run)
	d.told[d.run] = true
	endTask(d.span, outcome)
	d.current, d.span, d.given, d.refused, d.run, d.attempt, d.reported = nil, nil, false, 0, "", 0, false
	d.called, d.cutAt, d.suggestion = false, time.Time{}, ""
	d.steps, d.stopped = runSteps{}, false
	d.handed, d.workAsked, d.workStopped, d.ranOver = false, time.Time{}, false, false
}

// suggestionTaker is a source that posts the suggestion of its own message's task with the answer, and
// answers whether m is one of its own.
type suggestionTaker interface {
	suggested(m Message, text string) bool
}

// record is the record of the current message, an empty one for a message no daemon gave.
func (d *Driver) record() (MessageRecord, error) {
	if d.cfg.Records == nil || !ValidTaskID(d.current.ID) {
		return MessageRecord{}, nil
	}
	record, err := d.cfg.Records.Get(d.current.ID)
	if errors.Is(err, ErrNoMessage) {
		return MessageRecord{}, nil
	}
	return record, err
}

// noteAnew keeps that the conversation of the current message began with its task. A record that cannot be
// written stops no task.
func (d *Driver) noteAnew() {
	if d.cfg.Records == nil || !ValidTaskID(d.current.ID) {
		return
	}
	if err := d.cfg.Records.StartedConversation(d.current.ID); err != nil {
		d.cfg.Logger.Error("that a conversation began anew was not kept; its message does not say so", "task", d.current.ID, "error", err)
	}
}

// handSuggestion hands on the suggestion of a completed task, to the source that answers the message or
// to whoever gave it. One that cannot be handed on is dropped: nothing waits for it.
func (d *Driver) handSuggestion(ctx context.Context, m Message, outcome agent.Outcome) {
	text := d.suggestion
	d.suggestion = ""
	// An adapter is not trusted to hold to SUGG-1's bounds.
	if outcome != agent.OutcomeCompleted || !agent.ShowableSuggestion(text) {
		return
	}
	if taker, ok := d.cfg.Messages.(suggestionTaker); ok && taker.suggested(m, text) {
		return
	}
	if d.cfg.Suggestions == nil {
		return
	}
	if err := d.cfg.Suggestions(ctx, m.ID, text); err != nil {
		d.cfg.Logger.Warn("the next-message suggestion was not handed on", "task", m.ID, "error", err)
	}
}

// tracerName names the spans the driver makes.
const tracerName = "github.com/garamsh/garam/bot/internal/bot"

// startTask starts the span of m's task: a child of the request garam stored m under where m carries
// its traceparent, so one trace runs from that request to the task's end, and a trace of its own
// otherwise. The span names the task and nothing of what the message says (garam#2961).
func (d *Driver) startTask(ctx context.Context, m Message) trace.Span {
	if m.Trace != "" {
		ctx = propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": m.Trace})
	}
	_, span := d.cfg.TracerProvider.Tracer(tracerName).Start(ctx, "bot task",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("garam.task.id", m.ID)))
	return span
}

// endTask ends span with the task's outcome, an error where the task did not complete or stop.
func endTask(span trace.Span, outcome agent.Outcome) {
	if span == nil {
		return
	}
	span.SetAttributes(attribute.String("garam.task.outcome", string(outcome)))
	if outcome != agent.OutcomeCompleted && outcome != agent.OutcomeStopped {
		span.SetStatus(codes.Error, "task "+string(outcome))
	}
	span.End()
}

// keep records the end of id's task before its message is acknowledged. A failure leaves the message
// current, to be finished again.
func (d *Driver) keep(id string, outcome agent.Outcome) error {
	if d.cfg.Records == nil {
		return nil
	}
	if outcome == OutcomeRejected {
		outcome = agent.OutcomeFailed
	}
	if d.causes[d.run] == agent.CauseCredentialRefused {
		if err := d.cfg.Records.RefusedCredential(id); err != nil {
			return err
		}
	}
	return d.cfg.Records.Finish(id, outcome, strings.Join(d.said[d.run], "\n\n"), d.cfg.Now().UTC())
}

// kept acknowledges a message whose record is already done, one an earlier process ended and did not
// acknowledge, and answers whether it was one, and otherwise how often its task was run again.
func (d *Driver) kept(ctx context.Context, m Message) (attempt int, done bool, err error) {
	_, d.reused = d.cfg.Messages.(giver)
	if d.cfg.Records == nil || !taskID.MatchString(m.ID) {
		return 0, false, nil
	}
	record, err := d.cfg.Records.Get(m.ID)
	d.reused = d.reused && errors.Is(err, ErrNoMessage)
	if errors.Is(err, ErrNoMessage) || (err == nil && record.Outcome == "") {
		return record.Attempt, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if err := d.cfg.Messages.Done(ctx, m, record.Outcome); err != nil {
		d.cfg.Logger.Error("message not acknowledged", "task", m.ID, "error", err)
	}
	return 0, true, nil
}

// inputs is what the task of the current message says: its content's inputs, with files, the note of its
// files, beside them, empty for none. A body of an adapter of 0.24.0 or later is told who speaks
// (ORIGIN-1). A person's files are noted in their own text, and beside a line nobody typed the names of
// files are material, for others chose them.
func (d *Driver) inputs(content []agent.Input, files string) []agent.Input {
	origins := d.namesOrigins()
	turn, chat := d.current.Content.(Chat)
	if origins && chat {
		content = turn.heard()
	}
	inputs := slices.Clone(content)
	if origins && inputs[0].Origin == "" {
		// What is no chat turn is its owner's own instruction.
		inputs[0].Origin = agent.OriginPerson
	}
	if files == "" {
		return inputs
	}
	note := agent.Input{Text: files}
	if origins {
		if inputs[0].Origin == agent.OriginPerson {
			inputs[0].Text += "\n\n" + files
			return inputs
		}
		note.Origin = agent.OriginMaterial
	}
	return append(inputs, note)
}

// namesOrigins is whether the adapter is a body's that is told who speaks. Another harness is given its
// task as before, and an adapter before 0.24.0 refuses the member (WIRE-1).
func (d *Driver) namesOrigins() bool {
	return d.info.Harness == bodyHarness && releaseAtLeast(d.release, 0, 24)
}

// bodyTakes is whether the harness is given turn: every turn where it is no body, a person's own words at
// an adapter that cannot be told who speaks, and every turn of a known kind otherwise.
func (d *Driver) bodyTakes(turn Chat) bool {
	if d.info.Harness != bodyHarness {
		return true
	}
	if !d.namesOrigins() {
		return turn.personal()
	}
	_, known := turn.speaks()
	return known
}

// releaseAtLeast answers whether release, a SpecRelease of the form major.minor.patch, is
// major.minor or later. A release that is not of that form is not.
func releaseAtLeast(release string, major, minor int) bool {
	parts := strings.Split(release, ".")
	if len(parts) != 3 {
		return false
	}
	numbers := make([]int, 0, 3)
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return false
		}
		numbers = append(numbers, n)
	}
	return numbers[0] > major || numbers[0] == major && numbers[1] >= minor
}
