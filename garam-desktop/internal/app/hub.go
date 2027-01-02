package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	asksqlite "github.com/garamsh/garam/garam-desktop/internal/ask/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/automation/filestore"
	automationsqlite "github.com/garamsh/garam/garam-desktop/internal/automation/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	botaccesssqlite "github.com/garamsh/garam/garam-desktop/internal/botaccess/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	bottooldaemon "github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	connectormcp "github.com/garamsh/garam/garam-desktop/internal/connectors/mcp"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/oauth"
	connectorsqlite "github.com/garamsh/garam/garam-desktop/internal/connectors/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	documentgoja "github.com/garamsh/garam/garam-desktop/internal/document/goja"
	documentsqlite "github.com/garamsh/garam/garam-desktop/internal/document/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	erranddaemon "github.com/garamsh/garam/garam-desktop/internal/errand/daemon"
	errandsqlite "github.com/garamsh/garam/garam-desktop/internal/errand/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	givenworksqlite "github.com/garamsh/garam/garam-desktop/internal/givenwork/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/material"
	materialsqlite "github.com/garamsh/garam/garam-desktop/internal/material/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	organizationsqlite "github.com/garamsh/garam/garam-desktop/internal/organization/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	orgpolicysqlite "github.com/garamsh/garam/garam-desktop/internal/orgpolicy/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
	outsidedaemon "github.com/garamsh/garam/garam-desktop/internal/outside/daemon"
	outsidesqlite "github.com/garamsh/garam/garam-desktop/internal/outside/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantdaemon "github.com/garamsh/garam/garam-desktop/internal/participant/daemon"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	registeredbotsqlite "github.com/garamsh/garam/garam-desktop/internal/registeredbot/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	secretsqlite "github.com/garamsh/garam/garam-desktop/internal/secret/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	siteaddresssqlite "github.com/garamsh/garam/garam-desktop/internal/siteaddress/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
	skillsqlite "github.com/garamsh/garam/garam-desktop/internal/skill/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	workersqlite "github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
)

// Hub is the hub's services as the app wires them (ADR-0219): the one
// graph cmd/garam-desktop runs and tests/scenario drives.
type Hub struct {
	// TaskWakes is nil on a PC that keeps no Cowork.
	TaskWakes *bottool.TaskWakes
	// taskRecords are the personal tasks once tasksMoved says so, nil
	// where none are kept.
	taskRecords  *personaltask.Store
	tasksMoved   func() bool
	Participants participant.Service
	Permissions  permission.Service
	Messages     message.Service
	// TellRuns tells garam once how the runs of this PC's bots go on and
	// which ended.
	TellRuns func(ctx context.Context) error
	// Apart is botrun.Service's.
	Apart bottool.Apart
	// Runs are the runs the workers' turns are told to garam in, and read
	// from (NewWorkerRuns).
	Runs worker.Runs
	// Workers is the workers' service the tools use, nil where there is no
	// daemon. The app holds no other, since its Run and a stop share one
	// lock.
	Workers *worker.Service
	// WakeBarrier says why a bot can neither wake nor be woken.
	WakeBarrier WakeBarrier
	// GitHubWaits ends bots' waits for GitHub while the app runs it.
	GitHubWaits *githubwait.Service
	Automations automation.Service
	// Lister is the tools served to bots, which the form of an automation
	// picks from.
	Lister    ToolLister
	Documents document.Service
	// Tasks are the personal Cowork's (ADR-0377 decision 18), nil on a
	// PC that keeps no Cowork.
	Tasks *document.TaskService
	// HeldTasks are what bots send others in tasks that waits for the
	// owner, nil where the hub is given nowhere to keep them.
	// Cards are what bots ask the owner with (ADR-0432).
	Cards     *cardask.Service
	HeldTasks *bottool.HeldTasks
	// BotComments is what this PC's bots read and write about the
	// owner's pages, nil on a PC that keeps no Cowork.
	BotComments *BotComments
	Connectors  connectors.Service
	// WorkerApps reads what of an organization a bot's workers can be
	// given.
	WorkerApps *WorkerConnectionService
	// Skills is the person's own skills.
	Skills skill.Service
	// Board is the platform as each registered bot itself reads and
	// moves the organization's products and orders (ADR-0275).
	Board   bottool.Board
	Secrets secret.Service
	// Addresses are the addresses inside a network that the owner
	// confirmed for the names the bots' secrets, services and model keys
	// go to (ADR-0449, ADR-0454).
	Addresses *SiteAddresses
	// LLMUsage reads the model usage mvmd's LLM gateway reports into
	// what the secrets show of each bot given a model key (ADR-0304).
	LLMUsage *LLMUsage
	// Organizations are the organizations this PC joined (ADR-0225).
	Organizations organization.Service
	// Decisions are what the organizations decide about the bots shown
	// to them (bot ADR 0080).
	Decisions orgpolicy.Service
	// Registered are the bots this PC runs for organizations
	// (ADR-0258).
	Registered registeredbot.Service
	// GivenWork starts the registered bots on what waits in their Inbox;
	// nil where garam is told of no run.
	GivenWork *givenwork.Service
	// record is what is kept of the owner's chats, which their other
	// devices are served from.
	record chatRecord
	// Material is the organization of what each bot handled
	// (ADR-0262).
	Material material.Service
	// Access is the PC's rule table for who opens whose bot, and the
	// record of each open (ADR-0258).
	Access botaccess.Service
	// Tools serves the bots' calls of the hub's tools over the daemon
	// while it runs.
	Tools *bottooldaemon.Server
	// Applications sends the applications to register a bot that the
	// owner confirms in the Inbox, once the page's registered bots'
	// service is given to it (ADR-0335).
	Applications *Applications
	// Apps binds each registered bot the app connections its
	// organization allows it in the egress gateway, and Broker answers
	// the gateway's requests for their tokens (ADR-0346). Both are nil on
	// a PC with no gateway or no account.
	Apps   *tokenbroker.Binder
	Broker *tokenbroker.Broker
	// Errands runs the tasks given to the owner's personal bots
	// (ADR-0398), nil on a PC with no account.
	Errands *errand.Service
	// requested reads the requests from outside that have not ended.
	requested automation.Tasks
	// PersonalRemovals are HubParts.PersonalRemovals as the hub holds them.
	PersonalRemovals *PersonalRemovals
	// SweepRequests removes the confined Bots of requests from outside
	// that an earlier run left. It is run once, when no other app has
	// this hub.
	SweepRequests func(context.Context)
}

// HubParts is what the hub is given from outside it.
type HubParts struct {
	// PublicSkills is garam's public list, which a bot finds skills in;
	// nil finds none there. Tongue is the language they are named in.
	PublicSkills SkillList
	Tongue       func(context.Context) Tongue
	// OrgSkills reads an organization's skill for the person's own bots;
	// nil reads none.
	OrgSkills skill.Organizations
	// PersonalRemovals are the deleted personal bots whose record garam
	// still holds, which the binder binds no bot of the name to; nil
	// holds none.
	PersonalRemovals *PersonalRemovals
	// Daemon is the place's daemon, which the bots are reached through.
	Daemon *place.Client
	// WorkerTools has each bot served the tools for its workers, and each
	// worker the tools it has (ADR-0505). Off, no bot is told of any.
	WorkerTools bool
	// NewChats has the hub begin further chats of a bot. Off, each bot has
	// its first chat alone.
	NewChats bool
	// WorkersChanged is called when how a worker reads has changed, nil
	// for nobody.
	WorkersChanged func()
	// Keyring keeps the connectors' tokens.
	Keyring connectors.Keyring
	// Values keeps the secrets' values.
	Values secret.Keyring
	// Cloud reads the cloud the owner's settings of Claude Code name
	// (CloudOf); nil has none.
	Cloud func() (*secret.CloudSettings, error)
	// Sites carries the requests bots send with a secret. Where it is nil
	// they go to the addresses Hub.Addresses allows alone.
	Sites http.RoundTripper
	// Addresses changes how the names those go to are looked up.
	Addresses []siteaddress.Option
	// Now tells the time, and Sleep paces the tools' server.
	Now   func() time.Time
	Sleep place.Sleep
	// Account is the account signed in on garam.sh, which joining an
	// organization reads. Nil is an account never signed in.
	Account organization.Account
	// Registered is garam.sh as registered bots use it. Nil is a PC
	// with no account, where every call asks to sign in.
	Registered registeredbot.Platform
	// Seats is the place a seat's bot is made in; nil accepts no seat.
	Seats SeatPlace
	// Errands is garam.sh as the errands of the owner's personal bots use
	// it. Nil is a PC with no account, which runs none.
	Errands errand.Garam
	// Notify shows a notice on the screen: a personal bot opened a bot
	// of an organization that is none of its own. Nil shows none.
	Notify func(Notice)
	// TokenServices are the connections the token broker exchanges for
	// itself under a bot's GRN, by name (ADR-0372), and binds to every
	// bot of the PC. Nil has the broker exchange none.
	TokenServices map[string]tokenbroker.Service
	// Egress is the place a registered bot's declared egress is narrowed
	// in; nil has the PC narrow none.
	Egress EgressPlace
	// NotifyEnded shows that a registration ended. Nil shows none.
	NotifyEnded func(EndedNotice)
	// Isolation says how a bot working in a kind is isolated on this PC.
	// Nil says on_this_pc.
	Isolation func(ctx context.Context, kind participant.WorkspaceKind) string
	// Automations is the folder the owner's automations are kept in as
	// files (ADR-0320), filestore.Dir of the hub's database.
	Automations string
	// Cowork is the personal Cowork kept on this PC, which the owner's
	// bots work in through the hub's tools (ADR-0295). Nil serves them
	// none.
	Cowork document.NodeStore
	// Tasks are the pages of that Cowork as its tasks are kept, nil
	// where Cowork is.
	Tasks document.TaskPages
	// TaskRecords are the personal tasks as the bots' tools keep them,
	// nil where Tasks is.
	TaskRecords *personaltask.Store
	// TasksMoved says the records hold the personal tasks. Nil means they
	// do.
	TasksMoved func() bool
	// InboxMarks keeps the marks a bot sets on the rows of the personal
	// tasks. Nil has its notices hold none of them.
	InboxMarks inbox.Repository
	// HeldTasks keeps what a bot sends another in a task until the owner
	// approves it, sealed. Nil keeps none, and refuses what would wait.
	HeldTasks bottool.HeldStore
	// Comments are what is said about the pages of Cowork as this PC
	// keeps it, nil where Cowork is.
	Comments OwnComments
	// DecisionMaxAge is how long an organization's decision fetched
	// stands while garam.sh cannot be reached; zero is
	// orgpolicy.DefaultMaxAge.
	DecisionMaxAge time.Duration
	// EgressDir is the folder of the egress gateway the app runs (bot ADR
	// 0096); empty, the hub keeps no secret in a gateway.
	EgressDir string
	// EgressLinux has that gateway be the one of garam's Linux, where this
	// PC runs none itself, with EgressDir its copy (ADR-0477).
	EgressLinux *EgressLinux
}

// EgressLinux is the way to the egress gateway of garam's Linux.
type EgressLinux struct {
	Folder bridge.Folder
	// Holds says whether this PC has a Linux that may hold anything: one
	// that was set up and not wholly removed, or whose holder runs. While
	// it has none the hub reaches no gateway.
	Holds func() bool
	// NotTakenBack is told that the Linux may hold what was revoked, and
	// TakeBack is set to what takes it back.
	NotTakenBack func()
	TakeBack     func(ctx context.Context) error
}

// DecisionMaxAgeVariable names the environment variable that sets
// HubParts.DecisionMaxAge, a Go duration such as "12h".
const DecisionMaxAgeVariable = "GARAM_DECISION_MAX_AGE"

// DecisionMaxAgeFromEnvironment reads the setting through getenv: zero
// where it is unset, and an error where it is not a positive duration.
func DecisionMaxAgeFromEnvironment(getenv func(string) string) (time.Duration, error) {
	value := getenv(DecisionMaxAgeVariable)
	if value == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s %q is not a positive duration such as \"12h\"", DecisionMaxAgeVariable, value)
	}
	return d, nil
}

// NewHub wires the hub over db, whose migrations are applied, and keeps
// the owner under name unless it is kept.
func NewHub(ctx context.Context, db *sql.DB, name string, parts HubParts) (Hub, error) {
	secretRepository := secretsqlite.New(db)
	asking := &lateCards{}
	cloud := &lateCloud{}
	waking := &lateWakes{}
	participants := participant.Service(cloudParticipants{cloud: cloud, Service: cardedParticipants{
		Service: participant.NewService(participantsqlite.New(db), participantdaemon.New(parts.Daemon),
			participant.WithKeyModels(keyModels(secretRepository))), cards: asking, wakes: waking,
	}})
	cardRepository := asksqlite.New(db)
	if err := participants.EnsureOwner(ctx, name); err != nil {
		return Hub{}, err
	}
	recorder := &lateMaterial{}
	kept := recordedMessages{Repository: messagesqlite.New(db), material: recorder}
	account := parts.Account
	if account == nil {
		account = AccountOrganizations{}
	}
	organizations := organization.NewService(organizationsqlite.New(db), participants, account, parts.Now)
	// The organization a bot is registered with decides its tools, sites
	// and secrets over the PC's own rules (bot ADR 0080, 0082). The
	// registrations are made after the messages, which this needs.
	registrations := &lateRegistrations{}
	platform, ok := account.(orgpolicy.Platform)
	if !ok {
		platform = AccountOrganizations{}
	}
	decisions := orgpolicy.NewService(platform, registrations, orgpolicysqlite.New(db), parts.Now,
		orgpolicy.WithMaxAge(parts.DecisionMaxAge))
	permissions := permission.NewService(permissionsqlite.New(db), participants, kept, parts.Now,
		permission.WithOrganizations(decisions), permission.WithRegistrations(registrations),
		permission.WithIsolation(isolatedBots(parts.Seats)),
		permission.WithAskers(func(ctx context.Context, bot, asker string) (bool, error) {
			askers, err := kept.Askers(ctx, bot)
			return slices.ContainsFunc(askers, func(a message.Asker) bool { return a.Bot == asker }), err
		}),
		permission.WithModelKeys(func(ctx context.Context, id string) (bool, error) {
			k, err := secretRepository.Get(ctx, id)
			return err == nil && k.Kind == secret.KindModel, err
		}))
	applications := &Applications{}
	runs := engines{Client: parts.Daemon, participants: participants, keys: secretRepository, grants: permissions, gateway: parts.EgressDir,
		model: func(ctx context.Context, bot string) (string, error) {
			d, err := parts.Daemon.Describe(ctx, bot)
			return d.Settings.Definition.Model, err
		}}
	// A request from outside is done by a confined Bot, which what is made
	// after the messages goes into.
	requestBots := outsidesqlite.New(db)
	requests := outside.New(messagedaemon.New(parts.Daemon), kept, requestBots, parts.Now)
	// The secrets are made after the messages, which they need, and before
	// anything is delivered.
	var secrets secret.Service
	wakeBarrier := func(ctx context.Context, bot string) (string, error) {
		standing, _, err := registrations.Standing(ctx, bot)
		switch {
		case err != nil:
			return "", err
		case standing != permission.StandingNone:
			return WakeRegistered, nil
		}
		switch on, known := isolatedBots(parts.Seats)(ctx, bot); {
		case !known:
			return "", errWakeIsolationUnknown
		case !on:
			return WakeNotIsolated, nil
		}
		return "", nil
	}
	hereAlone := KeptHere(registrations.Standing, parts.Seats)
	botRuns := &lateRuns{}
	// given is made after the registrations and the runs.
	var given *givenwork.Service
	var ownerName func(context.Context) string
	if signed, ok := account.(AccountOrganizations); ok && signed.Client != nil {
		ownerName = NewOwnName(participants, signed.Client, parts.Now).Nickname
	}
	chats := &chatBots{standing: func(ctx context.Context, bot string) (permission.Standing, error) {
		standing, _, err := registrations.Standing(ctx, bot)
		return standing, err
	}}
	if parts.Daemon != nil {
		chats.place = parts.Daemon
	}
	// Made further down, and read by a deletion of a chat, which nothing
	// asks for before this returns.
	var workers *worker.Service
	options := []message.Option{
		message.WithChatCloses(func(ctx context.Context, bot, chat string, until time.Time) (func(), error) {
			if workers == nil {
				return nil, nil
			}
			release := workers.HoldChat(chat)
			return release, workers.DismissChat(ctx, bot, chat, until)
		}),
		message.WithChatBots(chats.apart), message.WithChatGone(chats.gone), message.WithChatSweep(chats.sweep), message.WithChatRest(chats.rest),
		message.WithOwnerName(ownerName),
		message.WithRegistrar(applications), message.WithEngines(runs), message.WithKeptHere(hereAlone), message.WithRuns(botRuns),
		message.WithTold(botRuns.told),
		// What the owner says of a worker names one of the bot's own.
		// Nothing here tells a lead how a turn ended, which is the
		// Teller's Run.
		message.WithWorkers(worker.NewTeller(workersqlite.New(db), nil)),
		message.WithGivenWaiting(func(bot string) (waits bool, lateSince time.Time) {
			if given == nil {
				return false, time.Time{}
			}
			return given.Waiting(bot)
		}),
		message.WithGivenStill(func(ctx context.Context, bot, turn string, work message.GivenWork) (bool, error) {
			if given == nil {
				return false, nil
			}
			return given.Still(ctx, bot, turn, work)
		}),
		// Only a bot of this PC that no organization registered and that
		// runs isolated wakes and is woken (ADR-0450 decisions 6 and 8).
		message.WithWaking(func(ctx context.Context, bot string) (bool, error) {
			barrier, err := wakeBarrier(ctx, bot)
			return err == nil && barrier == "", err
		}),
		// A meeting of the owner's and a wait of its own wake a bot that
		// runs without isolation too, and no registered one.
		message.WithOwnWakes(func(ctx context.Context, bot string) (bool, error) {
			barrier, err := wakeBarrier(ctx, bot)
			if errors.Is(err, errWakeIsolationUnknown) {
				return true, nil
			}
			return err == nil && barrier != WakeRegistered, err
		}),
		message.WithIsolation(isolationOf(parts.Seats)),
		message.WithKeySpent(func(ctx context.Context, bot string) (bool, error) {
			spent, err := secrets.Spent(ctx)
			return spent[bot], err
		}),
		message.WithUntold(func(ctx context.Context, bot, chat, body string) (message.Untold, error) {
			return asking.untold(ctx, bot, chat, body)
		}),
		message.WithStopped(func(ctx context.Context, id string) error { return asking.stopped(ctx, id) }),
		message.WithOpenCards(func(ctx context.Context, bot, chat string) (bool, error) {
			return cardask.HasOpen(ctx, cardRepository, bot, chat)
		}),
	}
	if parts.NewChats {
		options = append(options, message.WithNewChats())
	}
	messages := message.NewService(kept, participants, permissions, requests, parts.Now, options...)
	waking.messages = messages
	chats.rows = messages.ChatSides
	chats.bots = func(ctx context.Context) ([]string, error) {
		all, err := participants.List(ctx)
		bots := []string{}
		for _, p := range all {
			if p.Kind == participant.KindBot {
				bots = append(bots, p.ID)
			}
		}
		return bots, err
	}
	platform2 := parts.Registered
	if platform2 == nil {
		platform2 = signedOutPlatform{}
	}
	orgHub := registeredHub{
		participants: participants, organizations: organizations, messages: messages,
		isolation: parts.Isolation, ended: parts.NotifyEnded, egress: parts.Egress,
		owners: &ownerGrants{},
		seats:  parts.Seats, writing: &sync.Map{},
	}
	pc, err := store.PC(ctx, db)
	if err != nil {
		return Hub{}, err
	}
	// Memory is nil on a PC that keeps no Cowork.
	orgHub.memory, _ = parts.Cowork.(document.MemoryAdopter)
	// The automations are made after the registrations, and are told of
	// each one kept.
	var automated atomic.Pointer[automation.Service]
	registered := registeredbot.NewService(noticedRegistrations{
		Repository: registeredbotsqlite.New(db),
		noticed: func() {
			if a := automated.Load(); a != nil {
				(*a).Purge()
			}
		},
	}, platform2, orgHub, organizations, parts.Now, seatPC(pc), registeredbot.WithRuns(botRuns))
	botRuns.make(db, platform2, registered, messages, parts.Now)
	if p, ok := platform2.(givenwork.Platform); ok && botRuns.service != nil {
		given = givenwork.NewService(givenworksqlite.New(db),
			givenBots{registered: registered, ai: orgHub.AI, givenKey: runs.GivenKey, isolated: isolatedBots(parts.Seats)},
			p, botRuns.service, messages, parts.Now)
		waking.given = given
	}
	// A locked keyring can raise an unlock prompt or wait for one, so the
	// cleanup runs beside the start and never holds it.
	go func() {
		if err := forgetLegacyCredentials(ctx, registered, parts.Values); err != nil {
			slog.WarnContext(ctx, "an earlier release's registered bot credential could not be removed from the keyring", "error", err)
		}
	}()
	registrations.registered, registrations.standing = registered, registered
	if parts.Daemon != nil {
		parts.Daemon.GuardStarts(registered.MayStart)
	}
	access := botaccess.NewService(botaccesssqlite.New(db),
		accessPrincipals{registered: registered, organizations: organizations}, registered, parts.Now)
	opens := Opens{Access: access, Participants: participants, Notify: parts.Notify}
	// Every chat and mail between bots, and the owner's to a bot, goes
	// through the rule table (ADR-0258).
	gated := Gated{Service: messages, Opens: opens}
	engine, err := documentgoja.New()
	if err != nil {
		return Hub{}, err
	}
	documents := document.NewService(documentsqlite.New(db), participants, engine, parts.Now)
	handled := material.NewService(materialsqlite.New(db),
		materialPrincipals{participants: participants, registered: registered}, documentAuthors{documents: documents}, parts.Now)
	recorder.material = handled
	connected := connectors.NewService(connectorsqlite.New(db), parts.Keyring, permissions, messages,
		connectormcp.New(), oauth.New(), connectors.GitHub, connectors.Notion)
	connected = connectors.WithOrganizations(connected, connectorOrganizations{registrations: registrations, platform: platform2})
	// The model usage the egress gateway records is read from its records
	// while the app runs (bot ADR 0096), and the tokens of the day are
	// kept, which hold the owner's limits (ADR-0444).
	ledger := secret.NewLedger(secretRepository)
	gatewayOpts := []secret.Option{secret.WithUsage(ledger)}
	var gateway *egress.Gateway
	// following is nil where the hub runs no gateway.
	var following followingGateway
	addresses := newSiteAddresses(siteaddresssqlite.New(db), func(ctx context.Context) (map[siteaddress.Use][]string, error) {
		return sitesInUse(ctx, secretRepository, parts.TokenServices)
	}, parts.Addresses)
	if parts.EgressDir != "" {
		var kept secret.Gateway
		if linux := parts.EgressLinux; linux != nil {
			gateway = egress.NewInLinux(parts.EgressDir, linux.Folder, addresses.Confirmed)
			gateway.OnNotTakenBack(linux.NotTakenBack)
			held := heldGateway{gateway: gateway, holds: linux.Holds}
			linux.TakeBack = held.TakeBack
			kept, following = held, held
		} else {
			gateway = egress.New(parts.EgressDir, addresses.Confirmed)
			kept, following = gateway, gateway
		}
		addresses.gateway = following
		gatewayOpts = append(gatewayOpts, secret.WithGateway(kept))
	}
	workspaces := errandsqlite.New(db)
	sites := parts.Sites
	if sites == nil {
		sites = siteaddress.Transport(addresses)
	}
	secrets = secret.NewService(secretRepository, parts.Values, permissions, messages, sites,
		append(gatewayOpts,
			// A bot's copy in the egress gateway follows the permission check,
			// its organization's decision included (ADR-0296, bot ADR 0096).
			secret.WithCheck(func(ctx context.Context, bot, id string) (bool, time.Time, error) {
				answer, until, err := permissions.CheckUntil(ctx, bot, permission.ActionSecretUse, id, permission.About{})
				return answer == permission.AnswerAllow, until, err
			}),
			secret.WithOrganizations(func(ctx context.Context, bot string) (bool, error) {
				_, _, registered, err := registrations.Registration(ctx, bot)
				return registered, err
			}),
			secret.WithErrands(errandBots(workspaces, requestBots)),
			secret.WithChats(chats.sides),
			secret.WithCloud(parts.Cloud),
			secret.WithSides(workerSides{workersqlite.New(db)}),
			secret.WithClock(parts.Now))...)
	cloud.secrets = secrets
	automations, err := automationsOf(ctx, db, parts.Automations, participants, messages, runs, parts.Now,
		automation.WithRegistrations(registeredBots{registered}.Registered),
		automation.WithUnisolated(namedUnisolated(parts.Seats)))
	if err != nil {
		return Hub{}, err
	}
	automated.Store(&automations)
	orgHub.owners.connectors, orgHub.owners.secrets = connected, secrets
	var local localBots
	if parts.Daemon != nil {
		local = parts.Daemon
	}
	apps, broker := appsOf(platform2, registered, following, local, participants, parts.TokenServices, parts.PersonalRemovals, botRuns.InHand)
	ownKept := skill.NewService(skillsqlite.New(db), ownBots(participants, registeredBots{registered}.Registered), parts.Now)
	offers := skillOffers{kept: ownKept, list: parts.PublicSkills, tongue: parts.Tongue}
	toolOptions := []bottool.Option{
		bottool.WithRuns(botRuns.In),
		bottool.WithRunInHand(botRuns.InHand),
		bottool.WithAutomations(automationTasks{messages: kept, automations: automations}),
		bottool.WithApplications(applicationAsks{
			messages: messages, organizations: organizations, registered: registeredBots{registered}, souls: soulsOf(parts.Daemon),
		}),
		bottool.WithChannels(registrations.channel),
		bottool.WithContacts(contactsOf(platform2, registered)),
		bottool.WithOrganizationConnections(connectionsOf(platform2, registered)),
		bottool.WithCallTurns(func(ctx context.Context, bot, turn, call string) error {
			if given == nil {
				return nil
			}
			return given.KeepCall(ctx, bot, call, turn)
		}),
		bottool.WithSkills(skillsOf(platform2, registered)),
		bottool.WithOwnSkills(ownSkills{skills: ownKept, orgs: parts.OrgSkills}),
		bottool.WithSkillFinder(offers),
		bottool.WithRemotes(registered.Remote),
		bottool.WithLeftMemory(registered.LeftAtGaram),
		bottool.WithKeptHere(hereAlone),
		bottool.WithUnisolated(unisolatedBots(parts.Seats)),
	}
	if apps != nil {
		toolOptions = append(toolOptions, bottool.WithAppConnections(appConnections{binder: apps}))
	}
	restricted := registeredBots{registered}.Registered
	awaited := githubwait.New(messages, connected, func(ctx context.Context, bot, id string) (bool, error) {
		answer, err := permissions.Check(ctx, bot, permission.ActionToolCall, id, permission.About{})
		return answer == permission.AnswerAllow, err
	}, automationTasks{messages: kept, automations: automations}.PermitsConnector, githubwait.API, parts.Now)
	toolOptions = append(toolOptions, bottool.WithGitHubWaits(awaited))
	board := boardOf(platform2, registered)
	coworks := bottool.Coworks{
		Organization: coworkOf(platform2, registered), OrganizationTasks: botTasksOf(platform2, registered),
		OrganizationComments: botCommentsOf(platform2, registered), Shown: shownOf(platform2, registered),
	}
	tasks := tasksOf(parts.Tasks, participants, kept, parts.Now)
	var botComments *BotComments
	if parts.Cowork != nil {
		personal := bottool.PersonalCowork{Nodes: parts.Cowork}
		coworks.Personal = personal
		// A registered bot's memory is kept on this PC, as a personal
		// bot's is (ADR-0394 decision 9).
		coworks.Organization = bottool.MemoryHere{Cowork: coworks.Organization, Here: personal}
		if tasks != nil {
			if parts.TaskRecords != nil {
				coworks.PersonalTasks = bottool.PersonalTasks{Store: parts.TaskRecords, People: participants, Cowork: personal, Moved: parts.TasksMoved}
			}
		}
		if tasks != nil && parts.Comments != nil {
			botComments = NewBotComments(parts.Tasks, parts.Comments, tasks, participants)
			coworks.PersonalComments = botComments
			if parts.TaskRecords != nil && parts.InboxMarks != nil && parts.TasksMoved != nil {
				botComments.WithTaskRows(inbox.Tasks{Store: parts.TaskRecords, People: participants},
					parts.InboxMarks, parts.TasksMoved)
			}
		}
	}
	var held *bottool.HeldTasks
	if parts.HeldTasks != nil {
		held = bottool.NewHeldTasks(parts.HeldTasks, coworks, restricted, func(ctx context.Context, bot, to string) error {
			return permissions.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionMailSend, Resource: to})
		}, parts.Now)
		held.OnDone(messages.Happened)
		held.WithApart(botRuns.Apart)
		toolOptions = append(toolOptions, bottool.WithHeldTasks(held))
	}
	// Its zero value answers no question, where no task is kept.
	cardTasks, _ := coworks.PersonalTasks.(bottool.PersonalTasks)
	cards := cardask.NewService(cardRepository, messages, permissions, cardWorld{
		participants: participants, messages: kept, restricted: restricted, contacts: contactsOf(platform2, registered),
		shown: coworks.Shown, connectors: connected, held: held, tasks: cardTasks, skills: offers,
		organization: func(ctx context.Context, bot string) (string, error) {
			id, _, ok, err := registered.Standing(ctx, bot)
			switch {
			case err != nil:
				return "", err
			case !ok:
				return "", organization.ErrUnknown
			}
			return organizations.Named(ctx, id)
		},
	}, parts.Now)
	asking.service = cards
	var taskWakes *bottool.TaskWakes
	if parts.TaskRecords != nil {
		taskWakes = bottool.NewTaskWakes(parts.TaskRecords, messages, cards.Answered)
	}
	toolOptions = append(toolOptions, bottool.WithCards(cards))
	usage := llmUsageOf(gateway, ledger, secrets, addresses)
	var errands *errand.Service
	var served []bottooldaemon.Option
	if parts.Errands != nil {
		errands = errand.NewService(parts.Errands, erranddaemon.New(parts.Daemon), errandKeys{secrets: secrets, usage: usage}, workspaces, errand.NewName)
		served = append(served, bottooldaemon.WithErrands(errands))
	}
	served = append(served, bottooldaemon.WithOutside(requests), bottooldaemon.WithChats(messages))
	if parts.Daemon != nil {
		atWork := func() int { return 0 }
		if errands != nil {
			atWork = errands.AtWork
		}
		var narrow func(context.Context, string, string) error
		if parts.Egress != nil {
			narrow = NewEgressNarrower(registered, decisions, parts.Egress).NarrowWorker
		}
		workers = NewWorkerRuns(db, parts.Daemon, secrets, messages, botRuns, atWork, parts.WorkersChanged, narrow, parts.Now)
		if parts.WorkerTools {
			toolOptions = append(toolOptions, bottool.WithWorkers(bottool.WorkerParts{
				Workers: workers, Turns: messages, Secrets: secrets, Models: participants,
				Connectors: connected, Automations: automations, Origins: botRuns,
			}))
			var over []bottool.WorkerSideOption
			if c := connectionsOf(platform2, registered); c != nil {
				over = append(over, bottool.WithWorkerConnections(c, botRuns.In))
			}
			served = append(served, bottooldaemon.WithWorkers(
				bottool.NewWorkerSide(workers, connected, automations, over...)))
		}
	}
	requests.Fill(outside.Parts{
		Owners: requestOwners{engines: runs, bots: registeredBots{registered}, errands: errands,
			unisolated: unisolatedBots(parts.Seats)},
		Place: outsidedaemon.New(parts.Daemon), Keys: errandKeys{secrets: secrets, usage: usage},
		Automations: automations, Name: errand.NewName,
	})
	hubTools := bottool.NewService(gated, participants, documents, board, coworks, connected, secrets,
		restricted, toolOptions...)
	automations.Watch(awaited)
	tools := bottooldaemon.New(recordedTools{material: recorder, opens: &DocumentOpens{Opens: opens, Documents: documents}, Service: hubTools},
		participants, parts.Daemon, parts.Sleep, served...)
	botRuns.ready = tools.Ready
	chats.follow, chats.ready = secrets.FollowChats, tools.ReadyChat
	if workers != nil && parts.WorkerTools {
		workers.ReadyBy(tools.ReadyWorker)
	}
	// Once the workers are made and a chat's side Bot can be removed:
	// finishing a deletion dismisses the chat's workers and removes it.
	go finishDeletions(ctx, messages.ResumeDeletions, cards.ForgetChat, deletionCheck)
	published := publishedBots{Service: participants, tools: tools}
	return Hub{
		TaskWakes:        taskWakes,
		TellRuns:         botRuns.Pass,
		GivenWork:        given,
		Apart:            botRuns.Apart,
		Runs:             botRuns,
		Workers:          workers,
		taskRecords:      parts.TaskRecords,
		tasksMoved:       parts.TasksMoved,
		record:           kept,
		Board:            board,
		Organizations:    organizations,
		Decisions:        secretDecisions{Service: decisions, secrets: secrets},
		Participants:     published,
		Permissions:      permissions,
		Messages:         gated,
		WakeBarrier:      wakeBarrier,
		GitHubWaits:      awaited,
		Registered:       registered,
		Applications:     applications,
		Access:           access,
		Material:         handled,
		Automations:      automations,
		Lister:           hubTools,
		Documents:        documents,
		Tasks:            tasks,
		HeldTasks:        held,
		Cards:            cards,
		BotComments:      botComments,
		Connectors:       connected,
		WorkerApps:       NewWorkerConnectionService(registered, platform2),
		Skills:           ownKept,
		Secrets:          fittedSecrets{Service: secrets, runs: runs},
		Addresses:        addresses,
		LLMUsage:         usage,
		Apps:             apps,
		Broker:           broker,
		Errands:          errands,
		requested:        requestedTasks{messages: kept},
		PersonalRemovals: parts.PersonalRemovals,
		Tools:            tools,
		SweepRequests: func(ctx context.Context) {
			if parts.Daemon != nil {
				sweepRequests(ctx, requests, parts.Sleep)
			}
		},
	}, nil
}

// automationsOf opens the owner's automations kept as files in dir and
// moves the ones the hub's database kept before into it, once
// (ADR-0320). A conversion cut short is taken up at the next start, and
// the app opens meanwhile.
func automationsOf(
	ctx context.Context, db *sql.DB, dir string, participants participant.Service, messages message.Service,
	engines automation.Engines, now func() time.Time, options ...automation.Option,
) (automation.Service, error) {
	if dir == "" {
		return nil, errors.New("the hub is given no folder for its automations")
	}
	files, err := filestore.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := automation.ConvertLegacy(ctx, automationsqlite.New(db), files, dir); err != nil {
		slog.ErrorContext(ctx, "the automations of before were not all converted to files", "error", err)
	}
	return automation.NewService(files, participants, messages, engines, now, options...), nil
}

// automationTasks says what the task a bot has in hand may call where
// an automation's firing gave it.
type automationTasks struct {
	messages    message.Repository
	automations automation.Service
}

// Permits implements bottool.Automations.
func (a automationTasks) Permits(ctx context.Context, task, tool string) (bool, error) {
	m, err := a.messages.Message(ctx, task)
	if errors.Is(err, message.ErrUnknown) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if m.Automation == "" {
		return true, nil
	}
	return a.automations.AllowsTool(ctx, m.Automation, tool)
}

// PermitsConnector is Permits of any tool of a connector.
func (a automationTasks) PermitsConnector(ctx context.Context, task, connector string) (bool, error) {
	m, err := a.messages.Message(ctx, task)
	if errors.Is(err, message.ErrUnknown) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if m.Automation == "" {
		return true, nil
	}
	return a.automations.AllowsConnector(ctx, m.Automation, connector)
}

// llmUsageOf is the reading of gateway's records into ledger, which
// secrets holds its limits against, and of what it refused, which
// addresses looks up again; nil where the hub runs no gateway.
func llmUsageOf(gateway *egress.Gateway, ledger *secret.Ledger, secrets secret.Service, addresses *SiteAddresses) *LLMUsage {
	if gateway == nil {
		return nil
	}
	return NewLLMUsage(gateway, ledger, secrets.HoldLimits, addresses.Refused, slog.Default().With("component", "llm-usage"))
}
