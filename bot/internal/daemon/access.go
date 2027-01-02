package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"golang.org/x/time/rate"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// WorkspaceAudience is the audience a place credential names for interface 7's server.
const WorkspaceAudience = "garam-workspace"

// Interface 7's limits: of each Bot's calls that reach a provider (LIMIT-1), and of each Bot of an
// instance's requests, those naming none counted together (LIMIT-2).
const (
	AccessBotBurst      = 20
	AccessBotEvery      = 3 * time.Second
	AccessInstanceBurst = 30
	AccessInstanceEvery = time.Second
	// DefaultMaxDials is the most dials the server holds open at once (DIAL-3).
	DefaultMaxDials = 256
)

const (
	// dialTimeout bounds a provider's connect to the workspace.
	dialTimeout = 30 * time.Second
	// dialCheck is how often an open dial's authority is read again (DIAL-4).
	dialCheck = 2 * time.Second
	// providerCheck is how often the provider is asked whether it answers (PLACE-1).
	providerCheck = 10 * time.Second
	// providerTimeout bounds each call Run makes of the provider.
	providerTimeout = 5 * time.Second
)

// AccessPlaces is what interface 7's server asks of the places it serves.
type AccessPlaces interface {
	// Trust is the issuer of the place's credentials and the keys they verify with (CRED-2).
	Trust() (issuer string, keys jose.JSONWebKeySet)
	// Resolve answers the running workload instance a credential's subject names, and refuses one
	// that does not run with ErrNoHost.
	Resolve(subject string) (AccessSession, error)
}

// AccessSession is one running workload instance.
type AccessSession struct {
	// Pin names the process whose keys are pinned (PIN-1).
	Pin string
	// Single is the one Bot of a single bot's instance, and empty for a host, whose requests name
	// their Bot (BOT-2).
	Single string
	// Assigned is the identity of the Bot name the instance runs, and false where it runs none of
	// that name.
	Assigned func(name string) (uid string, ok bool)
	Place    Service
}

// HostWorkspaces is the places of one daemon: its own, whose one host is the host child.
func HostWorkspaces(svc Service) AccessPlaces { return hostWorkspaces{hostChild{svc}} }

type hostWorkspaces struct{ hostChild }

func (h hostWorkspaces) Resolve(subject string) (AccessSession, error) {
	if _, err := h.hostChild.Resolve(subject); err != nil {
		return AccessSession{}, err
	}
	assigned := func(name string) (string, bool) {
		bot, ok, err := h.svc.AccessBot(name)
		return bot.UID, ok && err == nil
	}
	return AccessSession{Pin: subject, Assigned: assigned, Place: h.svc}, nil
}

// WorkspaceProvider is a workspace provider the daemon links, as a WorkspaceClass names it, the
// image it runs each harness's workspaces from (WS-1), and the no-network provider beside it where
// the place's network is on.
type WorkspaceProvider struct {
	Name     string
	Provider workspace.Provider
	// Images is the image of each harness's workspaces. A harness it names no image for has no
	// workspace from the provider; an empty image is the host's own tools, for a provider that
	// reports interface 3's HostTools.
	Images map[string]string
	// Isolated is the provider, made beside Provider, whose workspaces have no network. It is set
	// where Provider's place has its network on, and a Bot that declares no permissions.egress has
	// its workspace from it, so that the place's network reaches a Bot only where the Bot declares
	// egress. Nil, every Bot's workspace is Provider's.
	Isolated workspace.Provider
	// Unisolates is set where the provider runs the workspace of one Bot with no sandbox when its spec
	// says so (hostworkspace.LabelUnisolated).
	Unisolates bool
	// EgressGateway is the folder of the PC's egress gateway the provider's workspaces reach (package
	// egresssocket, bot ADR 0096), empty where they reach none. A Bot the gateway puts a model key in
	// for, of its harness's model API, reaches its model at the gateway's LLM listener with the key's
	// placeholder, rather than by the owner's login (WS-1, TOK-1).
	EgressGateway string
	// Loginless is set where the provider's workspaces have no login and the person can sign in to none:
	// a Bot that was given no model key, and whose model needs one (needsLogin), waits, and goes on where
	// the place has one or the other.
	Loginless bool
	// Unlimited says why this PC does not let the provider limit its workspaces, and which of the API's
	// reasons that is, both empty where they are
	// limited or it limits none (PLACE-3). Nil is a provider that always answers empty.
	Unlimited func() (why, reason string)
	// Logins is set where the provider's workspaces run on login folders (bot ADR 0109): each is then
	// made with the name of the account it runs on, or with none, and does not run before Logins says it
	// may.
	Logins *LoginMoves
	// Guard is set with Logins, and says which login a Bot may run on now.
	Guard *LoginGuard
}

// forget is called once the provider deleted the workspace name.
func (p *WorkspaceProvider) forget(name workspace.Name) {
	if p.Logins != nil {
		p.Logins.Forget(name)
	}
}

// AccessOptions configure interface 7's server.
type AccessOptions struct {
	Places AccessPlaces
	// Workspaces are the providers the daemon links, each named apart. A Bot's workspace is from the
	// one its attachment's WorkspaceClass names.
	Workspaces []WorkspaceProvider
	// ToolSockets is the host directory the daemon makes each workspace's tool sockets under, one
	// directory per workspace that its provider binds into it (ADR 0063). Empty, or with a provider
	// that binds none (interface 3's SOCK-1), a Bot's controller-mode tools are unavailable to it.
	ToolSockets string
	// Screens holds the Bots' screen targets, which start their browsers and are checked against the
	// Bots' declarations every round. The daemon serves no screen tools where Screens is nil.
	Screens *ScreenHub
	// ScreenPeers are the uids besides the daemon's own that may use a Bot's screen socket, which is
	// the daemon's alone where none is named.
	ScreenPeers []int
	// Origin is the URL the server is reached at, which a proof's htu names (PROOF-1).
	Origin string
	// MaxDials answers the most dials held open at once; DefaultMaxDials where nil.
	MaxDials func() int
	// Logger receives each call; slog.Default() where nil.
	Logger *slog.Logger
	// Now is the clock; time.Now where nil.
	Now func() time.Time
}

// AccessServer serves interface 7.
type AccessServer interface {
	http.Handler
	// Run closes each dial whose authority ended or that passed no byte (DIAL-3, DIAL-4), and tells
	// each place whether the provider answers, until ctx ends, when it closes every dial and tool
	// socket. It also drops the pins and limits of instances and Bots that are gone (PIN-1), and the
	// tool sockets of Bots gone or of entries no longer declared.
	Run(ctx context.Context)
	// FinishToolCalls is HostRunner's.
	FinishToolCalls(ctx context.Context)
	// ConfirmScreenTask is the owner's confirmation of the screen's use for the Bot's task in hand,
	// or for its next where it has none, and reports whether the daemon serves the Bot's screen
	// tools (garam ADR 0366).
	ConfirmScreenTask(bot string) (bool, error)
}

func (s *accessServer) FinishToolCalls(ctx context.Context) {
	if s.tools != nil {
		s.tools.finish(ctx)
	}
}

type accessServer struct {
	places AccessPlaces
	// providers are the linked providers by name, each one already routing its Isolated beside it.
	providers map[string]*WorkspaceProvider
	log       *slog.Logger
	now       func() time.Time
	auth      *placeAuth
	dials     *dials
	handler   http.Handler
	// place is the daemon's own, where Run reports the provider.
	place func(v1alpha1.Provider)
	// keeps is Service.KeepsWorkspace of the daemon's own place, nil where Run stops no other's workspace.
	keeps func(name, uid string) bool
	// own is the daemon's own place, nil where Run looks after no other's workspaces.
	own             Service
	providerTimeout time.Duration
	// tools serves the Bots' controller-mode tools at sockets, and is nil where the daemon serves none.
	tools *toolSockets

	mu        sync.Mutex
	botLimits map[string]*rate.Limiter
	// moves are the workspaces to be made anew once the task in hand has ended (keepWorking).
	moves map[workspace.Name]*move
	// seen is each instance and Bot a pin or a limit is held for, until it is gone.
	seen map[seenCaller]bool
	// settled is, by a Bot's identity and attachment, the workspace name whose folder takeOtherRoute
	// last saw to.
	settled sync.Map
}

// seenCaller is one instance's request for one Bot; name and uid are empty for a request that named
// no Bot of the instance.
type seenCaller struct {
	subject, pin, name, uid string
}

func (c seenCaller) pinKey() string   { return c.pin + "/" + c.name + "/" + c.uid }
func (c seenCaller) limitKey() string { return c.subject + "/" + c.name }

func (s *accessServer) see(c seenCaller) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen[c] = true
}

// stands reports whether the instance still runs and, for a Bot, is still assigned that Bot.
func (s *accessServer) stands(subject, pin, name, uid string) (AccessSession, bool) {
	session, err := s.places.Resolve(subject)
	if err != nil || session.Pin != pin {
		return session, false
	}
	if name == "" {
		return session, true
	}
	assigned, ok := session.Assigned(name)
	return session, ok && assigned == uid
}

// forgetEnded drops the pins and limits of each instance that no longer exists, and of each Bot its
// instance is no longer assigned, one made again under its name among them (PIN-1).
func (s *accessServer) forgetEnded() {
	s.mu.Lock()
	seen := slices.Collect(maps.Keys(s.seen))
	s.mu.Unlock()
	for _, c := range seen {
		if _, ok := s.stands(c.subject, c.pin, c.name, c.uid); ok {
			continue
		}
		s.auth.forget(c.pinKey(), c.limitKey())
		s.mu.Lock()
		delete(s.seen, c)
		held := false
		for other := range s.seen {
			held = held || other.uid == c.uid
		}
		if !held {
			delete(s.botLimits, c.uid)
		}
		s.mu.Unlock()
	}
}

// NewAccessServer serves interface 7. A credential issued before this call is refused (CRED-2).
func NewAccessServer(opts AccessOptions) (AccessServer, error) {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.MaxDials == nil {
		opts.MaxDials = func() int { return DefaultMaxDials }
	}
	auth, err := newPlaceAuth(opts.Origin, WorkspaceAudience, opts.Places.Trust, rate.Every(AccessInstanceEvery), AccessInstanceBurst, opts.Now)
	if err != nil {
		return nil, err
	}
	s := &accessServer{
		places: opts.Places, providers: map[string]*WorkspaceProvider{}, log: opts.Logger, now: opts.Now, auth: auth,
		dials: newDials(opts.MaxDials, opts.Now), botLimits: map[string]*rate.Limiter{},
		seen: map[seenCaller]bool{}, providerTimeout: providerTimeout, moves: map[workspace.Name]*move{},
	}
	for _, p := range opts.Workspaces {
		if p.Name == "" || s.providers[p.Name] != nil {
			return nil, fmt.Errorf("each workspace provider needs a name of its own, and %q is not one", p.Name)
		}
		if p.Isolated != nil {
			p.Provider = routed{public: p.Provider, isolated: p.Isolated}
		}
		s.providers[p.Name] = &p
	}
	if opts.ToolSockets != "" {
		s.tools = newToolSockets(opts.ToolSockets, s.log)
		s.tools.screens, s.tools.screenPeers = opts.Screens, opts.ScreenPeers
		if opts.Screens != nil {
			opts.Screens.log = s.log
		}
	}
	mux := http.NewServeMux()
	ws := access.WorkspacesPath + "{attachment}"
	mux.Handle("PUT "+ws, s.serve("acquire", s.acquire))
	mux.Handle("GET "+ws, s.serve("read", s.read))
	mux.Handle("PUT "+ws+access.FilesSuffix, s.serve("files", s.files))
	mux.Handle("GET "+ws+access.DialSuffix, s.serve("dial", s.dial))
	mux.Handle("POST "+ws+access.TokensSuffix, s.serve("session tokens", s.tokens))
	oneWay := ws + access.WaysSuffix + "/{way}"
	mux.Handle("PUT "+oneWay, s.serve("open a way", s.openWay))
	mux.Handle("DELETE "+oneWay, s.serve("end a way", s.endWay))
	mux.Handle("DELETE "+ws+access.WaysSuffix, s.serve("end every way", s.endWays))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		answerRefusal(w, refuse(http.StatusNotFound, access.CodeNotFound, "no such call"))
	})
	if own, ok := opts.Places.(hostWorkspaces); ok {
		s.place, s.keeps, s.own = own.svc.SetProvider, own.svc.KeepsWorkspace, own.svc
		// A stopped Bot's engine works on in its workspace until that ends, and the Bot started again would
		// wait behind it: it ends with the stop, not at the next look for strays.
		own.svc.OnStop(func() { s.stopStrays(context.Background(), false) })
	}
	s.handler = s.recovering(mux)
	return s, nil
}

func (s *accessServer) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// caller is who a request was authenticated as (CRED-2, BOT-1, BOT-2, PIN-1).
type caller struct {
	subject, pin, name, attachment string
	bot                            AccessBot
	place                          Service
}

// call is one of interface 7's calls on an authenticated caller.
type call func(w http.ResponseWriter, r *http.Request, c caller) error

// serve authenticates a request and runs the call, logging the Bot, the call and its outcome alone
// (SEC-1).
func (s *accessServer) serve(name string, run call) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := s.authenticate(r)
		if err == nil {
			err = run(w, r, c)
		}
		status := 0
		if err != nil {
			status = answerRefusal(w, err)
		}
		s.log.Debug("workspace request", "call", name, "bot", c.name, "refused", status)
		// What is no refusal, or carries a cause, is the server's own failure. The error is the
		// provider's or the place's, never a body or a token (SEC-1).
		if cause := failureOf(err); cause != nil {
			s.log.Error("workspace request failed", "call", name, "bot", c.name, "status", status, "error", cause)
		}
	})
}

// authenticate resolves the request's caller: the credential, the limit right after it, the Bot, the
// proof and the pin, then the attachment.
func (s *accessServer) authenticate(r *http.Request) (caller, error) {
	var c caller
	credential, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !bearer {
		credential = ""
	}
	invalid := refuse(http.StatusUnauthorized, access.CodeInvalidCredential, "the place's credential does not hold")
	subject, err := s.auth.verify(credential)
	if err != nil {
		return c, invalid
	}
	session, err := s.places.Resolve(subject)
	if err != nil {
		return c, invalid
	}
	c.subject, c.pin = subject, session.Pin
	named := r.Header.Values(access.HeaderBot)
	name, uid, known := session.Single, "", false
	switch {
	case session.Single != "":
		if len(named) == 0 || (len(named) == 1 && named[0] == session.Single) {
			uid, known = session.Assigned(name)
		}
	case len(named) == 1:
		if uid, known = session.Assigned(named[0]); known {
			name = named[0]
		}
	}
	seen := seenCaller{subject: subject, pin: session.Pin, name: name}
	if known {
		seen.uid = uid
	}
	s.see(seen)
	if !s.auth.limiter(seen.limitKey()).AllowN(s.now(), 1) {
		return c, limited("the instance's request limit", AccessInstanceEvery)
	}
	unknown := refuse(http.StatusForbidden, access.CodeUnknownBot, "the instance runs no such bot")
	if !known {
		return c, unknown
	}
	bot, ok, err := session.Place.AccessBot(name)
	switch {
	case err != nil:
		return c, err
	case !ok || bot.UID != uid:
		return c, unknown
	}
	c.name, c.bot, c.place = name, bot, session.Place
	thumbprint, err := s.auth.proofKey(r, credential)
	if err != nil {
		return c, refuse(http.StatusUnauthorized, access.CodeInvalidDPoPProof, err.Error())
	}
	if !s.auth.pin(seen.pinKey(), thumbprint) {
		return c, refuse(http.StatusUnauthorized, access.CodeInvalidKey, "another key is pinned to the instance")
	}
	c.attachment = r.PathValue("attachment")
	if _, ok := bot.attachment(c.attachment); !ok {
		return c, refuse(http.StatusNotFound, access.CodeNotFound, "the bot declares no such attachment")
	}
	return c, nil
}

// takeBot takes one call from the Bot's limit (LIMIT-1).
func (s *accessServer) takeBot(c caller) error {
	if !s.botLimit(c).AllowN(s.now(), 1) {
		return limited("the bot's limit", AccessBotEvery)
	}
	return nil
}

// spentBot refuses a Bot past its limit and takes nothing, for a call that reaches no issuer.
func (s *accessServer) spentBot(c caller) error {
	if s.botLimit(c).TokensAt(s.now()) < 1 {
		return limited("the bot's limit", AccessBotEvery)
	}
	return nil
}

func (s *accessServer) botLimit(c caller) *rate.Limiter {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.botLimits[c.bot.UID]
	if !ok {
		l = rate.NewLimiter(rate.Every(AccessBotEvery), AccessBotBurst)
		s.botLimits[c.bot.UID] = l
	}
	return l
}

// accessRefusal is one answer of interface 7 that is no success (T-3).
type accessRefusal struct {
	status      int
	code        access.Code
	description string
	// retry is the Retry-After to answer, where more than zero.
	retry time.Duration
	// path is the file a write failed at.
	path string
	// cause is the server's own failure behind the refusal, for its log alone.
	cause error
}

// failureOf is the server's own failure in err, and nil where err is none or a refusal of the caller.
func failureOf(err error) error {
	if r, ok := errors.AsType[*accessRefusal](err); ok {
		return r.cause
	}
	return err
}

func (r *accessRefusal) Error() string { return r.description }

func refuse(status int, code access.Code, description string) *accessRefusal {
	return &accessRefusal{status: status, code: code, description: description}
}

func limited(what string, wait time.Duration) *accessRefusal {
	r := refuse(http.StatusTooManyRequests, access.CodeTemporarilyUnavailable, what)
	r.retry = wait
	return r
}

// answerRefusal answers err and the status it answered. An error that is no refusal is the server's
// own failure, whose words are not the caller's.
func answerRefusal(w http.ResponseWriter, err error) int {
	r, ok := errors.AsType[*accessRefusal](err)
	if !ok {
		r = refuse(http.StatusServiceUnavailable, access.CodeTemporarilyUnavailable, "the server cannot answer now")
	}
	if r.retry > 0 {
		retryAfter(w, r.retry)
	}
	if r.status == http.StatusUnauthorized {
		w.Header().Set(access.HeaderAuthenticate, fmt.Sprintf(`DPoP error=%q, algs="ES256"`, r.code))
	}
	w.Header().Set("Cache-Control", "no-store")
	answer(w, r.status, access.ErrorBody{Error: r.code, Description: r.description, Path: r.path})
	return r.status
}

// retryAfter sets Retry-After to wait in whole seconds, rounded up.
func retryAfter(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set(access.HeaderRetryAfter, strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
}

// recovering answers a handler's panic with 503 temporarily_unavailable where nothing is answered yet
// (T-3).
func (s *accessServer) recovering(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{ResponseWriter: w}
		defer func() {
			v := recover()
			switch v {
			case nil:
			case http.ErrAbortHandler:
				panic(v)
			default:
				s.log.Error("the workspace server failed", "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
				if rec.status != 0 {
					panic(http.ErrAbortHandler)
				}
				answerRefusal(rec, errors.New("panic"))
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

// takesNoBody refuses a body that is not empty or {} (T-2).
func takesNoBody(r *http.Request) error {
	read, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	if err == nil && len(bytes.TrimSpace(read)) > 0 {
		err = decodeWhole(bytes.NewReader(read), &struct{}{})
	}
	if err != nil {
		return refuse(http.StatusBadRequest, access.CodeInvalid, "the call takes no body")
	}
	return nil
}

// optionalBody decodes a body that may be empty into into (T-2).
func optionalBody(r io.Reader, into *access.TokensRequest) error {
	read, err := io.ReadAll(r)
	if err != nil || len(bytes.TrimSpace(read)) == 0 {
		return err
	}
	if !json.Valid(read) {
		return errors.New("not JSON")
	}
	return decodeWhole(bytes.NewReader(read), into)
}
