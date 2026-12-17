package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/automation/filestore"
	automationsqlite "github.com/garamsh/garam/garam-desktop/internal/automation/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	botaccesssqlite "github.com/garamsh/garam/garam-desktop/internal/botaccess/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	bottooldaemon "github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	connectormcp "github.com/garamsh/garam/garam-desktop/internal/connectors/mcp"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/oauth"
	connectorsqlite "github.com/garamsh/garam/garam-desktop/internal/connectors/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	documentgoja "github.com/garamsh/garam/garam-desktop/internal/document/goja"
	documentsqlite "github.com/garamsh/garam/garam-desktop/internal/document/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/hostedbot"
	hostedbotsqlite "github.com/garamsh/garam/garam-desktop/internal/hostedbot/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/material"
	materialsqlite "github.com/garamsh/garam/garam-desktop/internal/material/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	mvmdsqlite "github.com/garamsh/garam/garam-desktop/internal/mvmd/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	organizationsqlite "github.com/garamsh/garam/garam-desktop/internal/organization/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	orgpolicysqlite "github.com/garamsh/garam/garam-desktop/internal/orgpolicy/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantdaemon "github.com/garamsh/garam/garam-desktop/internal/participant/daemon"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	registeredbotsqlite "github.com/garamsh/garam/garam-desktop/internal/registeredbot/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	secretsqlite "github.com/garamsh/garam/garam-desktop/internal/secret/sqlite"
)

// Hub is the hub's services as the app wires them (ADR-0219): the one
// graph cmd/garam-desktop runs and tests/scenario drives.
type Hub struct {
	Participants participant.Service
	Permissions  permission.Service
	Messages     message.Service
	Automations  automation.Service
	Documents    document.Service
	Connectors   connectors.Service
	// Board is the platform as each registered bot itself reads and
	// moves the organization's products and orders (ADR-0275).
	Board   bottool.Board
	Secrets secret.Service
	// Mvmd is whether this PC runs mvmd for garam, whose egress gateway
	// the secrets keep their HTTP values in.
	Mvmd *mvmd.Service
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
	// Hosted are the bots this PC hosts for organizations that asked
	// the person to create them (ADR-0315).
	Hosted hostedbot.Service
	// Material is the organization of what each bot handled
	// (ADR-0262).
	Material material.Service
	// Access is the PC's rule table for who opens whose bot, and the
	// record of each open (ADR-0258).
	Access botaccess.Service
	// Tools serves the bots' calls of the hub's tools over the daemon
	// while it runs.
	Tools *bottooldaemon.Server
}

// HubParts is what the hub is given from outside it.
type HubParts struct {
	// Daemon is the place's daemon, which the bots are reached through.
	Daemon *place.Client
	// Keyring keeps the connectors' tokens.
	Keyring connectors.Keyring
	// Values keeps the secrets' values.
	Values secret.Keyring
	// Sites carries the requests bots send with a secret, and
	// http.DefaultTransport where it is nil.
	Sites http.RoundTripper
	// Now tells the time, and Sleep paces the tools' server.
	Now   func() time.Time
	Sleep place.Sleep
	// Account is the account signed in on garam.sh, which joining an
	// organization reads. Nil is an account never signed in.
	Account organization.Account
	// Registered is garam.sh as registered bots use it. Nil is a PC
	// with no account, where every call asks to sign in.
	Registered registeredbot.Platform
	// Hosted is garam.sh as hosted bots use it. Nil is a PC with no
	// account, where every call asks to sign in.
	Hosted hostedbot.Platform
	// Notify shows a notice on the screen: a personal bot opened a bot
	// of an organization that is none of its own. Nil shows none.
	Notify func(Notice)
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
	// DecisionMaxAge is how long an organization's decision fetched
	// stands while garam.sh cannot be reached; zero is
	// orgpolicy.DefaultMaxAge.
	DecisionMaxAge time.Duration
	// Setup runs mvmd's setup through pkexec, and mvmd.ExecRunner where
	// it is nil; Login is the user garam runs as, whose the caller files
	// become.
	Setup mvmd.Runner
	Login string
	// EgressDir is the folder of the egress gateway the app runs (bot ADR
	// 0096); empty, the hub keeps no secret in a gateway.
	EgressDir string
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
	participants := participant.NewService(participantsqlite.New(db), participantdaemon.New(parts.Daemon))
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
		permission.WithOrganizations(decisions), permission.WithRegistrations(registrations))
	// The secrets ask the messages for a grant, so a message reads its
	// bot's environment from them once both are made.
	var secrets secret.Service
	environment := func(ctx context.Context, bot string) (map[string]string, error) {
		return botEnvironment(ctx, secrets, bot)
	}
	messages := message.NewService(kept, participants, permissions, messagedaemon.New(parts.Daemon, environment), parts.Now)
	platform2 := parts.Registered
	if platform2 == nil {
		platform2 = signedOutPlatform{}
	}
	orgHub := registeredHub{
		participants: participants, organizations: organizations, messages: messages,
		isolation: parts.Isolation, ended: parts.NotifyEnded, egress: parts.Egress,
		offered: &receivedOffer{},
	}
	registered := registeredbot.NewService(registeredbotsqlite.New(db), platform2, keyringCredentials{values: parts.Values},
		orgHub, organizations, parts.Now)
	hostingPlatform := parts.Hosted
	if hostingPlatform == nil {
		hostingPlatform = signedOutHosting{}
	}
	hosted := hostedbot.NewService(hostedbotsqlite.New(db), hostingPlatform, hostedCredentials{values: parts.Values},
		hostedHub{registeredHub: orgHub, daemon: parts.Daemon}, HostName, parts.Now)
	// A hosted bot is an organization's bot as a registered one is: the
	// rules that keep those from the owner's own bots hold for it too.
	organizationBots := orgBots{registered: registered, hosted: hosted}
	registrations.registered, registrations.standing = registered, organizationBots
	access := botaccess.NewService(botaccesssqlite.New(db),
		accessPrincipals{registered: organizationBots, organizations: organizations}, registered, parts.Now)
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
		materialPrincipals{participants: participants, registered: organizationBots}, documentAuthors{documents: documents}, parts.Now)
	recorder.material = handled
	connected := connectors.NewService(connectorsqlite.New(db), parts.Keyring, permissions, messages,
		connectormcp.New(), oauth.New(), connectors.GitHub)
	hostRepository := mvmdsqlite.New(db)
	setupRunner, now := parts.Setup, parts.Now
	if setupRunner == nil {
		setupRunner = mvmd.ExecRunner{}
	}
	if now == nil {
		now = time.Now
	}
	// The model usage the egress gateway records is kept in memory, read
	// from the gateway's records while the app runs (bot ADR 0096).
	ledger := secret.NewLedger()
	gatewayOpts := []secret.Option{secret.WithUsage(ledger)}
	var gateway *egress.Gateway
	if parts.EgressDir != "" {
		gateway = egress.New(parts.EgressDir)
		gatewayOpts = append(gatewayOpts, secret.WithGateway(gateway))
	}
	secrets, err = secret.NewService(secretsqlite.New(db), parts.Values, permissions, messages, parts.Sites,
		agent.ReservedEnvironmentName, append(gatewayOpts,
			// A bot's copy in the egress gateway follows the permission check,
			// its organization's decision included, and a bot on mvmd is given
			// stand-ins (ADR-0296).
			secret.WithCheck(func(ctx context.Context, bot, id string) (bool, error) {
				answer, err := permissions.Check(ctx, bot, permission.ActionSecretUse, id, permission.About{})
				return answer == permission.AnswerAllow, err
			}),
			secret.WithStandIns(func(ctx context.Context, bot string) (bool, error) {
				return onMvmd(ctx, parts.Daemon, bot)
			}))...)
	if err != nil {
		return Hub{}, err
	}
	host := mvmd.NewService(hostRepository, setupRunner, mvmd.Mvmctl, parts.Login, now)
	automations, err := automationsOf(ctx, db, parts.Automations, participants, messages, parts.Now)
	if err != nil {
		return Hub{}, err
	}
	orgHub.offered.automations = automations
	board := boardOf(platform2, registered)
	coworks := bottool.Coworks{Organization: coworkOf(platform2, registered)}
	if parts.Cowork != nil {
		coworks.Personal = bottool.PersonalCowork{Nodes: parts.Cowork}
	}
	return Hub{
		Board:         board,
		Organizations: organizations,
		Decisions:     decisions,
		Participants:  participants,
		Permissions:   permissions,
		Messages:      gated,
		Registered:    registered,
		Hosted:        hosted,
		Access:        access,
		Material:      handled,
		Automations:   automations,
		Documents:     documents,
		Connectors:    connected,
		Secrets:       secrets,
		Mvmd:          host,
		LLMUsage:      llmUsageOf(gateway, ledger),
		Tools: bottooldaemon.New(recordedTools{material: recorder, opens: &DocumentOpens{Opens: opens, Documents: documents}, Service: bottool.NewService(gated, participants, documents, board, coworks, connected, secrets,
			registeredBots{organizationBots}.Registered, bottool.WithAutomations(automationTasks{messages: kept, automations: automations}))},
			participants, parts.Daemon, parts.Sleep),
	}, nil
}

// automationsOf opens the owner's automations kept as files in dir and
// moves the ones the hub's database kept before into it, once
// (ADR-0320). A conversion cut short is taken up at the next start, and
// the app opens meanwhile.
func automationsOf(
	ctx context.Context, db *sql.DB, dir string, participants participant.Service, messages message.Service,
	now func() time.Time,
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
	return automation.NewService(files, participants, messages, now), nil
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
	return a.automations.Permits(ctx, m.Automation, tool)
}

// botEnvironment is the variables a message to bot is given, the values
// of the secrets it is given with a variable. A grant kept under a name
// the harness now reserves ends the message refused, naming the variable
// and no value, and the Secrets page shows the grant to rename or take
// back (garam#2601).
func botEnvironment(ctx context.Context, secrets secret.Service, bot string) (map[string]string, error) {
	values, err := secrets.Environment(ctx, bot)
	if errors.Is(err, secret.ErrEnvRefused) {
		return nil, fmt.Errorf("%w: %w", message.ErrRefused, err)
	}
	if err != nil {
		return nil, err
	}
	env := make(map[string]string, len(values))
	for name, value := range values {
		env[name] = string(value)
	}
	return env, nil
}

// llmUsageOf is the reading of gateway's records into ledger, and nil
// where the hub runs no gateway.
func llmUsageOf(gateway *egress.Gateway, ledger *secret.Ledger) *LLMUsage {
	if gateway == nil {
		return nil
	}
	return NewLLMUsage(gateway, ledger, slog.Default().With("component", "llm-usage"))
}
