package bot

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
)

// Service runs one Bot, or hosts several of one namespace, each in a part of its own (ADR 0047).
type Service interface {
	// Run reads the Bot, then runs the Bot until ctx ends, obtaining its garam token where a connector
	// and a credential file are configured, and driving its first attachment's workspace where a
	// connector and a workspace credential file are, its adapter's session with it. It returns nil when ctx ends, and an error wrapping ErrBotInvalid for a Bot file that
	// failed the start. Given BotsDir, it hosts the Bots there instead, a part each, as host.go says,
	// and given HostingURL the Bots its place assigns it, as assigned.go says.
	Run(ctx context.Context) error
}

// Options are what a Service runs on.
type Options struct {
	// BotFile is the path of the file holding the one Bot to run.
	BotFile string
	// BotsDir, given in place of BotFile, makes the process a host of several Bots: one per file there,
	// in interface 1's file form, read again every BotsInterval (ADR 0047 decision 1).
	BotsDir string
	// Namespace is the one namespace a host of several runs Bots of. A Bot naming none is of it.
	Namespace string
	// BotsInterval is how often a host of several reads BotsDir again.
	BotsInterval time.Duration
	// HostingURL, given in place of BotFile and BotsDir, makes the process a host of the Bots its place
	// assigns it by interface 9, a part each. Given with BotFile, the process runs that one Bot and
	// reports its availability there alone (HOST-2). It takes HostingTrustFile, the certificates the server
	// is trusted by, and HostingCredentialFile, the place's credential naming the host, both read again
	// for each request.
	HostingURL            string
	HostingTrustFile      string
	HostingCredentialFile string
	// ConnectorURL is the base URL of the place's connector, which answers the bot's controller token
	// (interface 6). Empty runs the bot with no controller token.
	ConnectorURL string
	// ConnectorTrustFile holds the certificates the connector is trusted by, read again as it changes.
	ConnectorTrustFile string
	// CredentialFile holds the place's credential naming the bot for interface 6, read again for each
	// request. Empty, the bot runs with no controller token.
	CredentialFile string
	// WorkspaceCredentialFile holds the place's credential naming the bot for interface 7, read again
	// for each request. Empty, or for a Bot with no attachment, the bot runs with no workspace.
	WorkspaceCredentialFile string
	// ToolSubjectDir holds the bot's own token for each federated tool of its workspace, a file named
	// by the tool, read again for each session tokens call (TOK-1). Empty, the call carries none.
	ToolSubjectDir string
	// InboxDir is the directory of message files the bot's workspace is given tasks from, one task per
	// file, until G4. Empty, its session is opened and given no task.
	InboxDir string
	// MessagesDir holds the records of the messages a daemon gave the bot, which the driver ends with
	// each task's outcome and result. Empty, none is kept.
	MessagesDir string
	// LoginFolders is set where the daemon's Bots run on login folders (bot ADR 0109), over which it
	// stops a workspace.
	LoginFolders bool
	// ControllerBindingFile holds the controller binding a Bot of a binding is given (runtime.md §The
	// controller binding): its messages are the chat turns of the binding's message source, under
	// the binding's origin and trust, addressed to the Bot's source (interface 1's OWN-2). It needs
	// CredentialFile, the bot's controller token, and excludes InboxDir.
	ControllerBindingFile string
	// BindingCredentialDir holds the place's credential for each controller binding's interface 6
	// server, one file named by the binding, read again for each request. A host of an assignment then
	// obtains the token of each Bot whose assignment carries a binding from that binding's server.
	BindingCredentialDir string
	// TaskHooks answers, for each Bot run, who is told of its tasks and the flag that drains it, either
	// of them nil for none. It is called each time a Bot starts, and a host of several calls it from its
	// parts. A Bot with no workspace has no task.
	TaskHooks func(BotRef) (TaskReporter, *Drain)
	// Wake is the Bot's count of the times its login came back; nil where its place says none.
	Wake *Wake
	// Environments answers, for each Bot run, where its messages' tasks' environments are read from
	// (interface 9's ENV-3). Nil, or answering nil, a task is given none.
	Environments func(BotRef) EnvironmentSource
	// Stops are the messages the place stopped, where one says which.
	Stops *Stops
	// Credentials answers what the host presents to the place that assigned it the Bot.
	Credentials func() []string
	// Files answers, for each Bot run, where its messages' files are put in its workspace (interface
	// 9's FILES-3). Nil, or answering nil, a task is given none.
	Files func(BotRef) FileSource
	// Suggestions hands on what a Bot's harness suggests the person says next, for a message a daemon
	// gave. Nil, none is asked for.
	Suggestions func(BotRef) func(ctx context.Context, message, text string) error
	// Sleep waits d, or until ctx ends. Time's own where nil.
	Sleep func(ctx context.Context, d time.Duration) error
	// StatusFile is the path the status contract's file is written at.
	StatusFile string
	// TaskWait is how long the process, given BotFile, goes on once ctx has ended while the Bot has a task in hand: it
	// takes no other, and ends as that one does (bot ADR 0154). Zero, it ends at once.
	TaskWait time.Duration
	// HeartbeatInterval is how often the status file is rewritten.
	HeartbeatInterval time.Duration
	// Now is the clock.
	Now func() time.Time
	// Logger receives what the process reports.
	Logger *slog.Logger
}

type service struct {
	options Options
	// started, where set, is called once the Bot runs and its status is first written: a host's part
	// is then running.
	started func()
	// What a host of an assignment gives a part: the name its connector requests carry in Garam-Bot,
	// whether the harness uses the user's own login (interface 9's PLACE-1), and who is told each
	// availability the part computes.
	botHeader string
	userLogin bool
	// binding is the controller binding the assignment carries for the Bot, nil for one the place
	// declared.
	binding json.RawMessage
	// newKey makes the Bot's key; NewKey where nil, which a host of one leaves it.
	newKey func() (*ecdsa.PrivateKey, error)
	// drain is the flag that has a process of one Bot take no other task as it ends; nil where it ends at once.
	drain     *Drain
	available func(a Availability, generation int64)
}

// retryWait is how long a host child waits for its daemon to say whether a task that failed at an
// engine account runs again (ADR 0072): the daemon answers as it takes the task's failure report.
const retryWait = 15 * time.Second

// NewService returns a Service running on options.
func NewService(options Options) Service {
	return &service{options: options}
}

func (s *service) Run(ctx context.Context) error {
	o := s.options
	// time.NewTicker panics on a period that is not positive, so one is refused before anything is
	// read or written.
	if o.HeartbeatInterval <= 0 {
		return fmt.Errorf("heartbeat interval %s: want a positive duration", o.HeartbeatInterval)
	}
	if o.HostingURL != "" && o.BotFile == "" {
		return s.assigned(ctx)
	}
	if o.HostingURL == "" && (o.HostingTrustFile != "" || o.HostingCredentialFile != "" || o.BindingCredentialDir != "") {
		return errNoHostingURL
	}
	if o.HostingURL != "" && o.BotsDir != "" {
		return errHostingSources
	}
	if o.BotsDir != "" {
		return s.host(ctx)
	}
	bot, err := readBot(o.BotFile)
	if err != nil {
		return err
	}
	if o.TaskWait > 0 {
		s.drain = &Drain{}
		var end context.CancelFunc
		ctx, end = s.drain.outlasting(ctx, o.TaskWait)
		defer end()
	}
	if o.HostingURL != "" {
		return s.reportsFile(ctx, bot)
	}

	return s.runBot(ctx, bot)
}

// runBot runs bot until ctx ends.
func (s *service) runBot(ctx context.Context, bot *v1alpha1.Bot) error {
	o := s.options
	var stops []func()
	binding, err := readMessageBinding(o.ControllerBindingFile)
	if err != nil {
		return err
	}
	token, space, err := s.placeClients(bot, binding)
	if err != nil {
		return err
	}
	messages, controller, err := s.messages(bot, binding, token)
	if err != nil {
		return err
	}
	background := func(run func(context.Context)) {
		ctx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		stops = append(stops, func() {
			stop()
			<-done
		})
		go func() {
			defer close(done)
			run(ctx)
		}()
	}
	defer func() {
		for _, stop := range stops {
			stop()
		}
	}()
	if token != nil {
		background(func(ctx context.Context) {
			token.Run(ctx, func(err error) {
				o.Logger.Warn("garam token not obtained; keeping the token held", "error", err)
			})
		})
	}
	ref := BotRef{Namespace: bot.Namespace, Name: bot.Name, Generation: bot.Generation}
	var driver *Driver
	if space != nil {
		background(func(ctx context.Context) {
			space.Run(ctx, func(err error) {
				o.Logger.Warn("workspace not ready; retrying", "attachment", space.cfg.Attachment, "error", err)
			})
		})
		config := DriverConfig{
			Bot: bot, Place: space, Messages: messages, Sleep: o.Sleep, Logger: o.Logger, UserLogin: s.userLogin, Drain: s.drain,
		}
		config.Now = o.Now
		if o.MessagesDir != "" {
			config.Records = NewMessageRecords(o.MessagesDir)
			config.RetryWait, config.LoginFolders = retryWait, o.LoginFolders
		}
		if o.TaskHooks != nil {
			config.Tasks, config.Drain = o.TaskHooks(ref)
		}
		config.Stops = o.Stops
		config.Credentials = credentials(o, s.binding, token, space)
		if o.Environments != nil {
			config.Environments = o.Environments(ref)
		}
		if o.Files != nil {
			config.Files = o.Files(ref)
		}
		if o.Suggestions != nil {
			config.Suggestions = o.Suggestions(ref)
		}
		if driver, err = NewDriver(config); err != nil {
			return err
		}
		if source, ok := messages.(*ChatSource); ok {
			source.Forgets(driver.ForgetConversation)
			source.Takes(driver.TakesWork)
		}
		background(driver.Run)
	}
	if controller != nil {
		wait := o.Sleep
		if wait == nil {
			wait = sleep
		}
		working := func() bool { return driver != nil && driver.Status().State == agent.SessionWorking }
		p := &presence{controller: controller, working: working, now: o.Now, sleep: wait, logger: o.Logger}
		background(p.run)
	}
	var availability Availability
	write := func(state State) error {
		now := o.Now()
		status := Status{State: state, Heartbeat: now, Bot: ref}
		if token != nil {
			tokenStatus := token.Status()
			status.Token = &tokenStatus
		}
		if space != nil {
			spaceStatus := space.Status()
			status.Workspace = &spaceStatus
			sessionStatus := driver.Status()
			status.Session = &sessionStatus
		}
		current := AvailabilityOf(status, messages != nil)
		if current.Available != availability.Available || current.Reason != availability.Reason {
			current.Since = now
			availability = current
		}
		status.Availability = availability
		if s.available != nil {
			s.available(availability, ref.Generation)
		}

		return WriteStatus(o.StatusFile, status)
	}
	if err := write(StateRunning); err != nil {
		return err
	}
	if s.started != nil {
		s.started()
	}
	o.Logger.Info("bot running", "namespace", ref.Namespace, "name", ref.Name, "generation", ref.Generation,
		"harness", bot.Spec.Agent.Harness, "controllerToken", token != nil, "workspace", space != nil)

	heartbeat := time.NewTicker(o.HeartbeatInterval)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			o.Logger.Info("bot stopping", "namespace", ref.Namespace, "name", ref.Name)

			return write(StateStopped)
		case <-heartbeat.C:
			if err := write(StateRunning); err != nil {
				// A heartbeat that cannot be written lets the status go stale, which the probe reports.
				o.Logger.Error("status not written", "error", err)
			}
		}
	}
}

// credentials answers the credentials the host holds for the Bot now: its own, its place's, the
// Bot's token and what it last wrote into the workspace.
func credentials(o Options, binding []byte, token *TokenSource, space *Workspace) func() []string {
	files := []string{o.CredentialFile, o.WorkspaceCredentialFile}
	if o.BindingCredentialDir != "" && binding != nil {
		if controller, err := parseControllerBinding(binding, o.BindingCredentialDir); err == nil {
			files = append(files, controller.credentialFile)
		}
	}
	return func() []string {
		held := space.Secrets()
		if token != nil {
			held = append(held, token.Token())
		}
		if o.Credentials != nil {
			held = append(held, o.Credentials()...)
		}
		for _, name := range files {
			if name != "" {
				held = append(held, readCredential(name)...)
			}
		}
		return held
	}
}

// placeClients builds what reaches the place's connector and the Bot's controller, both bound to one
// key the process makes (KEY-1): interface 6's token source, of the Bot's controller binding where the
// host holds a credential for it and else of a given credential file, and interface 7's workspace of
// the Bot's first attachment where a workspace credential file is given and the Bot has one.
func (s *service) placeClients(bot *v1alpha1.Bot, binding *messageBinding) (*TokenSource, *Workspace, error) {
	o := s.options
	var controller *controllerBinding
	if o.BindingCredentialDir != "" && s.binding != nil {
		var err error
		if controller, err = parseControllerBinding(s.binding, o.BindingCredentialDir); err != nil {
			return nil, nil, err
		}
	}
	if o.ConnectorURL == "" {
		if o.CredentialFile != "" || o.WorkspaceCredentialFile != "" {
			return nil, nil, errNoConnector
		}
		if controller == nil {
			return nil, nil, nil
		}
	} else if o.ConnectorTrustFile == "" || (o.CredentialFile == "" && o.WorkspaceCredentialFile == "") {
		return nil, nil, errNoPlace
	}
	newKey := s.newKey
	if newKey == nil {
		newKey = NewKey
	}
	key, err := newKey()
	if err != nil {
		return nil, nil, err
	}
	var token *TokenSource
	switch {
	case controller != nil:
		token = controller.tokenSource(key, o.Now, o.Sleep)
	case o.CredentialFile != "":
		if token, err = NewTokenSource(o.ConnectorURL, o.ConnectorTrustFile, o.CredentialFile, key, o.Now, o.Sleep); err != nil {
			return nil, nil, err
		}
	}
	if token != nil {
		token.bot = s.botHeader
	}
	var space *Workspace
	if o.WorkspaceCredentialFile != "" && len(bot.Spec.Workspaces) > 0 {
		space, err = NewWorkspace(WorkspaceConfig{
			URL: o.ConnectorURL, TrustFile: o.ConnectorTrustFile, CredentialFile: o.WorkspaceCredentialFile,
			SubjectDir: o.ToolSubjectDir, Attachment: bot.Spec.Workspaces[0].Name, Key: key, Now: o.Now, Sleep: o.Sleep, Bot: s.botHeader,
			Services: bot.Spec.Permissions.Services, UserLogin: s.userLogin, Wake: o.Wake,
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return token, space, nil
}

// messages is the bot's message source: the chat of its controller binding where it is given one, the
// inbox where that is, and none otherwise. It answers the client of that controller too, nil where there is
// none.
func (s *service) messages(bot *v1alpha1.Bot, binding *messageBinding, token *TokenSource) (MessageSource, *ControllerClient, error) {
	o := s.options
	switch {
	case binding == nil && o.InboxDir != "":
		return NewInbox(o.InboxDir, 0, o.Sleep, o.Logger), nil, nil
	case binding == nil:
		return nil, nil, nil
	case token == nil:
		return nil, nil, errBindingToken
	case o.InboxDir != "":
		return nil, nil, errTwoSources
	}
	management, err := v1alpha1.ManagementOf(bot)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrBotInvalid, err)
	}
	source, controlled := management.Source()
	if !controlled || source.Controller != binding.Name {
		// A Bot its binding does not name would poll what its controller holds for another.
		return nil, nil, fmt.Errorf("%w: the Bot is not of the controller binding %s, so it has no source there", ErrBotInvalid, binding.Name)
	}
	controller, err := NewControllerClient(ControllerConfig{
		URL: binding.MessageSourceURL, Origin: binding.MessageOrigin, RootFile: binding.TrustFile,
		Address: source.Record, Identity: token, Logger: o.Logger,
	})
	if err != nil {
		return nil, nil, err
	}
	return NewChatSource(controller), controller, nil
}

// The controller binding's configurations that fail the start.
var (
	errBindingToken = errors.New("--controller-binding-file needs --credential-file, the bot's controller token")
	errTwoSources   = errors.New("--controller-binding-file and --inbox-dir are two message sources; give one")
)

// errNoConnector is a credential file given with no connector to present it to.
var errNoConnector = errors.New("--credential-file and --workspace-credential-file need --connector-url")

func readBot(path string) (*v1alpha1.Bot, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: %w", ErrBotInvalid, errNoPath)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBotInvalid, err)
	}
	object, err := manifest.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrBotInvalid, path, err)
	}
	bot, ok := object.(*v1alpha1.Bot)
	if !ok {
		return nil, fmt.Errorf("%w: %s holds a %s, not a Bot", ErrBotInvalid, path, object.GetObjectKind().GroupVersionKind().Kind)
	}

	return bot, nil
}

var errNoPath = errors.New("no path given")
