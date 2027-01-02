package daemon

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// BotsMemory is what holds all Bots' memory together. Its BotsMemory answers nil while it holds them to
// no limit.
type BotsMemory interface {
	BotsMemory() *v1alpha1.BotsMemory
	SetBotsMemory(ctx context.Context, limit uint64) error
}

// Options configure a Service.
type Options struct {
	// BotsMemory holds the limit of all Bots' memory together (PLACE-4), nil where the place has none.
	BotsMemory BotsMemory
	// Namespace is the one namespace the place holds, a DNS label; "default" where empty.
	Namespace string
	// Kind is the place's kind, v1alpha1.PlacePC, which is also the default where empty.
	Kind string
	// EngineManaged reports whether the PC holds settings of a harness from its administrator,
	// hostworkspace.EngineManaged where nil.
	EngineManaged func(harness string) bool
	// StateDir is the directory the place is kept in across restarts (DMN-4). Only the daemon's
	// account may read it.
	StateDir string
	// DeclarationsDir holds the objects of origin file, one per file (DMN-5). A missing directory
	// holds none.
	DeclarationsDir string
	// BindingsDir holds the bindings of origin file, one JSON binding per .json file (BIND-3). A
	// missing directory holds none.
	BindingsDir string
	// Version is the daemon's build, as discovery answers it (VER-2).
	Version string
	// Logger receives what the place reports; slog.Default() where nil.
	Logger *slog.Logger
	// Now is the clock; time.Now where nil.
	Now func() time.Time
	// WorkspaceNetwork is whether the place's workspace provider has its network on. Where it is, a
	// Bot that declares permissions.egress has its workspace narrowed to the hosts it names: the
	// daemon resolves them and writes the addresses the place's rule allows into the spec (NET-1). A
	// Bot that declares none has its workspace from a provider with no network.
	WorkspaceNetwork bool
	// OpenRunsNamedLater is set where Service.SetOpenRuns names the providers once they are linked: until
	// then no run is taken to have ended (OBJ-12).
	OpenRunsNamedLater bool
	// Unisolates reports whether the owner turned off, at this PC, the isolation of the Bot of an identity
	// (garam ADR-0451). HostProvider names the provider whose workspaces can then run with no sandbox.
	// Nil, every Bot is isolated.
	Unisolates func(uid string) bool
	// IsolationRefused is set for a place that fetches engines (garam ADR-0503): one that runs with no
	// sandbox could write the engines the others run, so no Bot's isolation is off there, and one whose
	// owner turned it off before does not work until they turn it on again.
	IsolationRefused bool
	HostProvider     string
	// SharingProvider names the provider that gives a workspace the data volume of another (interface 3's
	// SHARE-1), which a Bot that works for another as a chat has its workspace from. Empty, none does.
	SharingProvider string
	// EgressResolver resolves a declared egress host to its addresses; the host's own resolver where
	// nil. The conformance fixture names a stand-in, so no test reaches DNS.
	EgressResolver func(host string) ([]netip.Addr, error)
	// HostAddresses gives the addresses of the machine the daemon runs on, each with its network's prefix
	// length; those of its interfaces where nil.
	HostAddresses func() ([]netip.Prefix, error)
	// WorkspaceProviders are the workspace providers the daemon links, by the name a WorkspaceClass
	// names, each with the image of each harness's workspaces as it runs them. A Bot has a workspace
	// where its class's provider is among them and names an image, empty for the host's own tools,
	// for its harness. Empty, the daemon links none and no Bot has a workspace.
	WorkspaceProviders map[string]map[string]string
	// DefaultProvider is the provider of a new Bot's workspace where nothing names one; host-sandbox
	// where empty.
	DefaultProvider string
	// LoginOwners are the uids the place names as its login's (T-5). Empty, no peer reaches a login.
	LoginOwners []int
	// Accounts holds the accounts of the engines whose login the place keeps, in the engines' login
	// folder (bot ADR 0070). Nil, an engine has the one login it always had and no account is chosen.
	Accounts *accounts.Store
}

// Precondition is a write's OBJ-7 headers.
type Precondition struct {
	// IfMatch is the revision the resource must have, without quotes; empty for none.
	IfMatch string
	// IfNoneMatch makes a write create-only (If-None-Match: *).
	IfNoneMatch bool
}

// The refusals of the place's operations, each wrapped with the reason it names.
var (
	ErrNotFound           = errors.New("not found")
	ErrInvalidRequest     = errors.New("invalid request")
	ErrInvalidObject      = errors.New("invalid object")
	ErrReadOnly           = errors.New("read only")
	ErrOwnerConflict      = errors.New("owner conflict")
	ErrAlreadyClaimed     = errors.New("already claimed")
	ErrTooManyCalls       = errors.New("as many calls of the Bot wait as it may hold open")
	ErrUnknownBinding     = errors.New("unknown binding")
	ErrNamespaceMismatch  = errors.New("namespace mismatch")
	ErrCursorExpired      = errors.New("cursor expired")
	ErrPreconditionFailed = errors.New("precondition failed")
	ErrTooManyRequests    = errors.New("too many requests")
	ErrLoginInProgress    = errors.New("login in progress")
	ErrLoginNotWaiting    = errors.New("login not waiting")
	ErrMessageHeld        = errors.New("message held")
	ErrMessageNotDone     = errors.New("message not done")
	ErrMessageDone        = errors.New("message done")
	// ErrNotKept is a write the state directory did not take; the place is as it was before it.
	ErrNotKept = errors.New("not kept")
	// ErrNoHost is a credential asked for while no host child runs to name as its subject.
	ErrNoHost = errors.New("no host child runs")
)
