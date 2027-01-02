package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

const (
	// DefaultAudience is the audience a Bot's workspace credential names (ADR 0099 decision 1).
	DefaultAudience = "garam-workspace"
	// DefaultMaxDials is the cap on the dials open in all (DIAL-3).
	DefaultMaxDials = 256
	// defaultRecheck is how often the authority of open dials and pins is read again (DIAL-4, PIN-1).
	defaultRecheck = 2 * time.Second
	// openTimeout bounds the reads of the key pins as the server starts.
	openTimeout = 10 * time.Second
	// defaultDialTimeout is how long a dial waits for its provider to connect.
	defaultDialTimeout = 30 * time.Second
)

// Place is what the connector runs of one workspace provider: the provider, and what its workspaces
// reach and may send to (ADR 0099 decision 7).
type Place struct {
	Provider workspace.Provider
	// ModelURL is the egress gateway's LLM listener its workspaces reach their model at, and
	// ToolProxyURL the tool proxy each tool's URL is below.
	ModelURL     string
	ToolProxyURL string
	// Egress are the rules every workspace of the provider is given.
	Egress []workspace.EgressRule
	// HarnessContext is what its workspaces' harness adapters are told of how much to send their model
	// (bot ADR 0111): harnesscontext.Search or Upfront. Empty, they are told nothing.
	HarnessContext string
	// GatewayProxyURL is the egress gateway's forward proxy, which a workspace of a provider that serves
	// gateway hosts is given as its HTTPS_PROXY, and GatewayHosts the host:port destinations it may
	// CONNECT to through it (GATE-1): the tool proxy's, where the place's tool proxy is a Service of the
	// cluster the workspace cannot reach directly. Empty, the workspace is given neither.
	GatewayProxyURL string
	GatewayHosts    []string
	// Model answers its workspaces' model keys, and Tools their tool tokens. A place without Model answers every session tokens call waiting_for_gateway, and one
	// without Tools answers a Bot that declares tools so (TOK-1).
	Model ModelIssuer
	Tools ToolIssuer
	// Controllers serves the controller-mode tools the place's tool proxy relays to it. Nil serves
	// none, and so does a place without Tools.
	Controllers ControllerIssuer
	// EgressHost says what its workspaces may reach, and is nil at a place whose workspaces leave by no
	// gateway that reads it: a Bot's service is then held unavailable, and what the Bot declares it may
	// reach is not applied (bot ADR 0108).
	EgressHost EgressHost
	// Boxes is set at a place whose workspaces are given placeholders, and the tokens to the gateway as a
	// container of the bot's body asks for one (bot ADR 0153 decision 11). Nil, a workspace is given its
	// tokens.
	Boxes Boxes
	// Providers names the model providers of the place's cluster, whose names a service cannot take. Nil,
	// none is.
	Providers ProviderNames
	// Plugins carries the Bots' plugins on its workspaces, and is nil at a place that carries none
	// (bot ADR 0098).
	Plugins PluginHost
	// Principals names whom each of its workspaces acts for, for the egress gateway's token broker, and
	// is nil at a place whose gateway asks no broker (garam root ADR-0344).
	Principals PrincipalHost
	// Announced answers whether the cluster announces a capability of mica's lib/capabilityapi that
	// garam knows (cluster-connection REP-16), by name. Model needs egress and Plugins needs plugins: a
	// place whose cluster does not announce one acts as a place with none. Nil answers every
	// capability, which is a place whose cluster's announcement is not read.
	Announced func(capability string) bool
	// AnnouncedInternet answers whether the cluster announces internet-egress, and whether its
	// announcement was read. A capability not read is not off, as it is under Announced: a workspace then
	// keeps what it was given, and a new one is not given the internet. Nil is never read.
	AnnouncedInternet func() (announced, read bool)
}

// Capabilities garam turns on by what the cluster announces.
const (
	capabilityPlugins = "plugins"
	capabilityEgress  = "egress"
	// CapabilityInternetEgress is the one AnnouncedInternet answers for.
	CapabilityInternetEgress = "internet-egress"
)

// plugins is the place's plugin host, or nil where it has none or its cluster does not announce plugins.
func (p Place) plugins() PluginHost {
	if !p.serves(capabilityPlugins) {
		return nil
	}
	return p.Plugins
}

// model is the place's model issuer, or nil where it has none or its cluster does not announce egress.
func (p Place) model() ModelIssuer {
	if !p.serves(capabilityEgress) {
		return nil
	}
	return p.Model
}

// serves answers whether the place acts on capability: its cluster announces it, or what it announces is
// not read.
func (p Place) serves(capability string) bool {
	return p.Announced == nil || p.Announced(capability)
}

// PrincipalHost is a place's provider that names on each workspace whom it acts for: the agent-sandbox
// provider on mvmd, whose node agent passes the name to the egress gateway (mvmd ADR 0174 item 2).
type PrincipalHost interface {
	// SetPrincipal writes principal on the workspace, and an empty one takes it off.
	SetPrincipal(ctx context.Context, name workspace.Name, principal string) error
}

// Config is what a Service is built from.
type Config struct {
	Release Release
	// Namespaces are the watched namespaces. A Bot of any other is unknown (BOT-1).
	Namespaces []string
	// Audience is the audience a credential names for this server, DefaultAudience when empty.
	Audience string
	// PlaceAudiences are the audiences the place's other services accept: at a cluster, interface 6's,
	// 5's and 8's, and the API server's --api-audiences. A federated tool of one of them, of Audience,
	// or of the API server's issuer is held unavailable, so no Bot has its own credential for one of
	// them sent to a tool's issuer (TOK-1).
	PlaceAudiences []string
	// ServiceAudiences are the audiences no service a Bot declares may name, PlaceAudiences among them. A
	// service of one of them, of Audience, or of the API server's issuer is held unavailable (interface 1
	// SVC-2).
	ServiceAudiences []string
	// Origins are the https://host[:port] the processes reach the server at, which a proof's htu names.
	Origins []string
	Keys    Keys
	Pods    Pods
	Bots    Bots
	// LiveBots reads a Bot live, for the deletion sweep alone.
	LiveBots LiveBots
	// Pins keeps the key each workload instance is pinned to, across a restart (ADR 0131). None keeps them
	// in memory, and refuses every credential issued before the Service was made.
	Pins keypins.Stores
	// HostingPins keeps the keys pinned for interface 9, apart from Pins since a host's key is another
	// than its part's (KEY-1), in the same place, so one is not lost without the other. None keeps them
	// in memory, as Pins does.
	HostingPins keypins.Stores
	// Hosts reads and writes the Bots' Available condition, which is not written where nil, and
	// AvailabilityEvery is how often it is judged again, 10 seconds by default (interface 9 REP-3).
	Hosts             Hosts
	AvailabilityEvery time.Duration
	// Places are the providers the connector runs, by name, and Provider the one of them a new
	// workspace is made at. The sweep deletes a gone Bot's workspace at any of them.
	Places   map[string]Place
	Provider string
	// Engines is set where bodies are on, and nil where they are off: each Bot is then served the harness it
	// declares.
	Engines *Engines
	// DefaultResources are what a workspace is given of each resource its Bot asks none of, each more
	// than zero.
	DefaultResources workspace.Resources
	// Images are the workspace image of each harness, repository@sha256:<digest> (ADR 0099 decision 8).
	Images map[string]string
	// MaxDials caps the dials open in all, DefaultMaxDials when 0 or less.
	MaxDials int
	Log      *slog.Logger
	// Now is the clock. BindingFresh is how long a credential's binding to its instance is kept, at
	// most and by default 10 seconds, Recheck how often open dials' authority is read again, 2
	// seconds by default, and SweepEvery how often the deletion sweep runs, a minute by default.
	Now          func() time.Time
	BindingFresh time.Duration
	Recheck      time.Duration
	SweepEvery   time.Duration
	// PluginStatus writes what the places read of each Bot's plugins to its status, and PluginsEvery
	// is how often the plugin lists, and what each workspace may reach, are given, 15 seconds by default. Without PluginStatus
	// the lists are given and nothing is written (PLUG-1, PLUG-2).
	PluginStatus PluginStatusWriter
	PluginsEvery time.Duration
	// DialTimeout is how long a dial waits for its provider to connect, 30 seconds by default.
	DialTimeout time.Duration
	// Principal answers whom a Bot's workspaces act for, the bot's GRN where this record applied the
	// Bot from a declaration it holds, and empty for any other Bot. Nil names no one (garam root ADR-0344).
	Principal func(bot Bot) string
	// Identity answers what garam calls a Bot and its owner, where this record applied the Bot from a
	// declaration it holds, and nil for any other Bot. Nil names neither (WS-1).
	Identity func(bot Bot) *access.Identity
}

// Service serves interface 7 to the bots' processes of the watched namespaces, and takes their reports
// of interface 9 (HOST-2).
type Service interface {
	// Handler answers interface 7's calls, and interface 9's report of availability.
	Handler() http.Handler
	// Run closes idle dials, closes dials whose authority ended, drops the pins of instances that are
	// gone, deletes the workspaces of Bots that are gone, and writes each Bot's Available condition, until
	// ctx ends (DIAL-3, DIAL-4, PIN-1, ADR 0099 decision 6, interface 9 REP-3).
	Run(ctx context.Context) error
	// Tool answers the tool name as WS-1 answers it now to the Bot of uid at the place provider, and false
	// where it does not. Its error says that it cannot be told now.
	Tool(ctx context.Context, bot Bot, uid, provider, name string) (PlaceTool, bool, error)
	// Endpoints answers the tools WS-1 answers the Bot of uid at the place provider, each with its address at the
	// tool proxy, and none for a Bot that is not that one. Its error says that they cannot be told now.
	Endpoints(ctx context.Context, bot Bot, uid, provider string) ([]access.Tool, error)
	// StopWorkspaces stops the workspaces of the Bot of uid, and every process in them, and keeps their data. The
	// Bot's process starts one again as it next acquires it. It asks still before each, and stops no more once that
	// is false.
	StopWorkspaces(ctx context.Context, bot Bot, uid string, still func() bool) error
}

type service struct {
	cfg         Config
	namespaces  map[string]bool
	credentials *credentials
	bindings    *bindings
	proofs      *proofs
	pins        *pins
	// hosting admits the hosts of interface 9, and hosted holds what each last reported.
	hosting    door
	hosted     *hosted
	botLimits  *limits
	instLimits *limits
	dials      *dials
	reads      *reads
	sweeper    *sweeper
	// halted is each paused Bot whose workspaces were seen stopped, by its UID. The availability pass alone uses it.
	halted map[Bot]string
	// calls are those served now, and settled the workspace the last pass over the Bots' engines came to, empty
	// where it came to all.
	calls   *calls
	settled workspace.Name
	unnamed *unnamed
	// pinsFailed is whether the last recheck of the pins failed.
	pinsFailed atomic.Bool
}

// NewService returns a Service under cfg.
func NewService(cfg Config) (Service, error) {
	if cfg.Keys == nil || cfg.Pods == nil || cfg.Bots == nil || cfg.LiveBots == nil {
		return nil, errors.New("Keys, Pods, Bots and LiveBots are required")
	}
	if cfg.Release.Namespace == "" || cfg.Release.Name == "" {
		return nil, errors.New("the release is required")
	}
	if _, runs := cfg.Places[cfg.Provider]; !runs {
		return nil, fmt.Errorf("workspaces are made at the provider %q, which is none of Places", cfg.Provider)
	}
	if err := cfg.Engines.check(cfg.Places); err != nil {
		return nil, err
	}
	if d := cfg.DefaultResources; d.CPU == 0 || d.MemoryBytes == 0 || d.DiskBytes == 0 {
		return nil, errors.New("DefaultResources names a CPU, a memory and a disk, each more than zero")
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Audience == "" {
		cfg.Audience = DefaultAudience
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.MaxDials <= 0 {
		cfg.MaxDials = DefaultMaxDials
	}
	if cfg.Recheck <= 0 {
		cfg.Recheck = defaultRecheck
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = defaultDialTimeout
	}
	if cfg.PluginsEvery <= 0 {
		cfg.PluginsEvery = defaultPluginsEvery
	}
	if cfg.AvailabilityEvery <= 0 {
		cfg.AvailabilityEvery = defaultAvailabilityEvery
	}
	if cfg.SweepEvery <= 0 {
		cfg.SweepEvery = defaultSweepEvery
	}
	started := cfg.Now()
	proofs, err := newProofs(cfg.Origins, cfg.Now, started)
	if err != nil {
		return nil, fmt.Errorf("the origins: %w", err)
	}
	namespaces := make(map[string]bool, len(cfg.Namespaces))
	for _, namespace := range cfg.Namespaces {
		namespaces[namespace] = true
	}
	if len(cfg.Pins) == 0 {
		cfg.Pins = keypins.Stores{keypins.NewMemory(started)}
	}
	pins := newPins(cfg.Pins, cfg.Now)
	// Kept beside interface 7's pins, interface 9's are lost only with them, so a credential is taken from
	// when those began: a connector that first serves the interface refuses none its Bots already hold.
	hostingPins, hostingSince := newPins(cfg.HostingPins, cfg.Now), pins.begun
	if len(cfg.HostingPins) == 0 {
		hostingPins = newPins(keypins.Stores{keypins.NewMemory(started)}, cfg.Now)
		hostingSince = hostingPins.begun
	}
	return &service{
		cfg:         cfg,
		namespaces:  namespaces,
		credentials: newCredentials(cfg.Keys, cfg.Audience, cfg.Now, pins.begun),
		bindings:    newBindings(cfg.Pods, cfg.BindingFresh, cfg.Now),
		proofs:      proofs,
		pins:        pins,
		hosting: door{
			credentials: newCredentials(cfg.Keys, hosting.ClusterAudience, cfg.Now, hostingSince),
			pins:        hostingPins,
			limits:      newLimits("the instance's request limit", instanceEvery, instanceBurst, cfg.Now),
		},
		hosted:     newHosted(),
		botLimits:  newLimits("the bot's limit", botEvery, botBurst, cfg.Now),
		instLimits: newLimits("the instance's request limit", instanceEvery, instanceBurst, cfg.Now),
		dials:      newDials(cfg.MaxDials, cfg.Now),
		reads:      newReads(),
		sweeper:    newSweeper(),
		halted:     map[Bot]string{},
		calls:      newCalls(),
		unnamed:    newUnnamed(),
	}, nil
}

func (s *service) Run(ctx context.Context) error {
	defer s.dials.closeWhere(func(*dial) bool { return true })
	var loops sync.WaitGroup
	every := func(period time.Duration, pass func(context.Context)) {
		loops.Go(func() {
			tick := time.NewTicker(period)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					pass(ctx)
				}
			}
		})
	}
	// The pins begin with the server and not with a Bot's first call, or a credential issued between the two
	// would be refused.
	loops.Go(func() {
		bounded(openTimeout, func(ctx context.Context) {
			s.pinsKept(errors.Join(s.pins.openAll(ctx), s.hosting.pins.openAll(ctx)))
		})(ctx)
	})
	// The local passes read nothing, so no stuck read delays the idle close (DIAL-3).
	every(s.cfg.Recheck, func(context.Context) {
		s.dials.closeIdle()
		s.proofs.forget()
		s.bindings.forget()
		s.botLimits.forgetFull()
		s.instLimits.forgetFull()
		s.hosting.limits.forgetFull()
	})
	// Each pass that reads is bounded by its period, and none waits on another.
	every(s.cfg.Recheck, bounded(s.cfg.Recheck, s.recheckDials))
	every(s.cfg.Recheck, bounded(s.cfg.Recheck, s.recheckPins))
	if s.cfg.Hosts != nil {
		loops.Go(func() { s.judgeHosts(ctx) })
	}
	every(s.cfg.SweepEvery, bounded(s.cfg.SweepEvery, func(ctx context.Context) { s.sweep(ctx, 0) }))
	every(s.cfg.PluginsEvery, bounded(s.cfg.PluginsEvery, s.syncPlugins))
	every(s.cfg.PluginsEvery, bounded(s.cfg.PluginsEvery, s.syncEgress))
	if s.cfg.Engines != nil {
		every(s.cfg.PluginsEvery, bounded(s.cfg.PluginsEvery, s.syncEngines))
	}
	<-ctx.Done()
	loops.Wait()
	return ctx.Err()
}

// bounded is pass with a deadline of period.
func bounded(period time.Duration, pass func(context.Context)) func(context.Context) {
	return func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(ctx, period)
		defer cancel()
		pass(ctx)
	}
}

// spaceKey is a workspace, by its place's provider and its name.
type spaceKey struct {
	provider string
	name     workspace.Name
}

// rechecked holds what one pass of recheckDials has read, so each Bot, Pod and workspace is read once
// however many dials it carries.
type rechecked struct {
	bots   map[Bot]read[Declared]
	pods   map[podKey]read[Pod]
	spaces map[spaceKey]read[workspace.Workspace]
}

// read is one answer of a read: the value, whether it exists, and the error.
type read[T any] struct {
	value  T
	exists bool
	err    error
}

// recheckDials closes each open dial whose instance ended, whose Bot is gone or made again, or whose
// workspace stopped or is deleted (DIAL-4). A read that fails keeps the dial until the next pass.
func (s *service) recheckDials(ctx context.Context) {
	r := rechecked{bots: map[Bot]read[Declared]{}, pods: map[podKey]read[Pod]{}, spaces: map[spaceKey]read[workspace.Workspace]{}}
	for _, d := range s.dials.snapshot() {
		if s.lapsed(ctx, d, r) {
			s.dials.release(d)
		}
	}
}

// lapsed answers whether the dial's authority has ended, reading the Bot, then the Pod, then the
// workspace, so a dial whose instance ended is closed without a provider being asked.
func (s *service) lapsed(ctx context.Context, d *dial, r rechecked) bool {
	bot, ok := r.bots[d.bot]
	if !ok {
		bot.value, bot.exists, bot.err = s.cfg.Bots.Bot(ctx, d.bot)
		r.bots[d.bot] = bot
	}
	if bot.err != nil {
		return false
	}
	if !bot.exists || bot.value.UID != d.botUID {
		return true
	}
	key := d.instance.key()
	pod, ok := r.pods[key]
	if !ok {
		pod.value, pod.exists, pod.err = s.bindings.pod(ctx, key, false)
		r.pods[key] = pod
	}
	if pod.err != nil {
		return false
	}
	if !pod.exists || pod.value.UID != d.instance.pod || pod.value.Container != d.instance.container {
		return true
	}
	place, ok := s.cfg.Places[d.provider]
	if !ok {
		return true
	}
	space := spaceKey{d.provider, d.workspace}
	ws, ok := r.spaces[space]
	if !ok {
		ws.value, ws.err = s.reads.get(ctx, space, place.Provider)
		r.spaces[space] = ws
	}
	if errors.Is(ws.err, workspace.ErrNotFound) {
		return true
	}
	return ws.err == nil && ws.value.Status.Phase != workspace.PhaseRunning
}

// recheckPins drops the pins of the Pods that are gone (PIN-1), those a connector before this one kept
// among them. A Pod is gone where the API server, asked after its pin was seen, holds none of its UID: a
// read that fails, or one made earlier, drops nothing. What could not be read or dropped is again in the
// next pass. A Pod of a namespace no longer watched is not read, and its pin stays: the connector may hold
// no right there, and the namespace may be watched again.
func (s *service) recheckPins(ctx context.Context) {
	doors := []door{{pins: s.pins, limits: s.instLimits}, s.hosting}
	failed := make([]error, 0, 2*len(doors))
	for _, d := range doors {
		failed = append(failed, d.pins.openAll(ctx))
		var gone []pinnedPod
		for _, pinned := range d.pins.pods() {
			if !s.namespaces[pinned.bot.Namespace] || s.holds(ctx, pinned, false) || s.holds(ctx, pinned, true) {
				continue
			}
			gone = append(gone, pinned)
			d.limits.forget(pinned.uid)
		}
		failed = append(failed, d.pins.drop(ctx, gone))
	}
	s.pinsKept(errors.Join(failed...))
}

// holds answers whether the API server holds the Pod pinned, read again where again is set, and true where
// it did not answer.
func (s *service) holds(ctx context.Context, pinned pinnedPod, again bool) bool {
	pod, exists, err := s.bindings.pod(ctx, pinned.key(), again)
	return err != nil || (exists && pod.UID == pinned.uid)
}

// pinsKept logs the first pass that could not keep the pins, and the first after it that could.
func (s *service) pinsKept(err error) {
	switch failed := err != nil; {
	case s.pinsFailed.Swap(failed) == failed:
	case failed:
		s.cfg.Log.Warn("the key pins of gone Pods are not dropped", "error", err)
	default:
		s.cfg.Log.Info("the key pins of gone Pods are dropped again")
	}
}
