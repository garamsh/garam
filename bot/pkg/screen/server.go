package screen

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Version is the version of the `screen` tool set.
const Version = "1"

// ConnectorOf is the name a target is to the tool-call decision: `screen-browser`, and in the same
// shape the others of a later edition. An organization forbids one with bot.tool-call on context.tool.
func ConnectorOf(kind string) string { return "screen-" + kind }

// Info is a target a Bot declares on.
type Info struct {
	// Kind names the target in a call: "browser".
	Kind string
	// Hosts are the names it reaches, narrowed as the organization decided.
	Hosts []string
}

// Source is where a Manager finds what a Bot declares and runs it.
type Source interface {
	// Targets lists the Bot's targets that are on, as the declaration stands now.
	Targets(ctx context.Context) []Info
	// Start runs the target of info and answers it. The Manager holds it until it is closed.
	Start(ctx context.Context, info Info) (Target, error)
}

// Confirming is a Source that holds a Bot's calls until the owner has confirmed the task they are of
// (garam ADR 0366): the first call of a task that nobody confirmed is refused not-confirmed, and a task the
// person gave at the PC is its own confirmation.
type Confirming interface {
	// Confirmed reports whether the Bot's task in hand may use the screen.
	Confirmed(ctx context.Context) bool
}

// MaxText is the most bytes of an element's name or value that screen_read answers, and
// MaxScreenshot the most bytes of a screenshot's PNG: a page chooses both, so the tool bounds them.
const (
	MaxText       = 1024
	MaxScreenshot = 4 << 20
)

// HoldLease is how long a take over lasts without a frame or an input of the person renewing it: a
// Screen tab that ended with no hand back does not keep the Bot out of its target.
const HoldLease = time.Minute

// Permit is the tool-call decision of a connector name. It is asked on each call, and again each round.
type Permit func(ctx context.Context, connector string) bool

// Manager holds the targets running for one Bot and serves its tools.
type Manager struct {
	src    Source
	permit Permit
	// log receives one line for each call, with the tool and the target and no argument.
	log *slog.Logger

	mu      sync.Mutex
	running map[string]*running
	// held is the targets the person has taken over, with when each lease ends: until a hand back, or
	// until the lease is not renewed.
	held map[string]time.Time
	// opened holds the targets the person who holds them has put an input to.
	opened map[string]bool
	// lease is how long a take over lasts without the person's frame or input renewing it.
	lease time.Duration
}

type running struct {
	// sem holds the one call a target takes at a time: a browser's tab has one state, which two calls
	// at once would tear.
	sem     chan struct{}
	target  Target
	current string // the tab a call without a tab means
	driver  Turn   // the turn whose calls came last
	foreign bool   // another Bot's turn came before, whose tab a call does not go on in unnamed
	refs    map[string]map[string]int64
	// calls are the Bot's calls in hand, which a take over cancels.
	calls map[*inflight]struct{}
	// frame is the last frame the person was given, and when: a frame is made once in FrameEvery.
	frame   []byte
	frameAt time.Time
	// keeping is held while the target's note is written, and kept is the one it has.
	keeping sync.Mutex
	kept    []byte
}

func newRunning(t Target) *running {
	return &running{sem: make(chan struct{}, 1), target: t, refs: map[string]map[string]int64{}, calls: map[*inflight]struct{}{}}
}

// inflight is a Bot's call in hand of a target: what a take over cancels it by.
type inflight struct {
	cancel context.CancelFunc
	record *record
	turn   Turn
	done   chan struct{} // closed once the call is no more in hand
}

// record is what a tool call keeps of how it ended, which the middleware answers by: a call that a
// take over cancelled answers taken-over and not the cancellation the target saw.
type record struct{ takenOver atomic.Bool }

type recordKey struct{}

func recordOf(ctx context.Context) *record {
	if r, ok := ctx.Value(recordKey{}).(*record); ok {
		return r
	}

	return &record{}
}

// NewManager returns a Manager over src, each call and round checked with permit.
func NewManager(src Source, permit Permit) *Manager {
	return &Manager{src: src, permit: permit, log: slog.New(slog.DiscardHandler), running: map[string]*running{}, held: map[string]time.Time{}, opened: map[string]bool{}, lease: HoldLease}
}

// Lease sets how long a take over lasts without being renewed (HoldLease where it is not set).
func (m *Manager) Lease(d time.Duration) *Manager {
	m.lease = d

	return m
}

// Log has the Manager write a line for each call it serves to log: the tool, the target, how long it
// took and the refusal's code. A call's arguments, the text typed among them, are never written.
func (m *Manager) Log(log *slog.Logger) *Manager {
	m.log = log

	return m
}

// Sweep closes each running target that the Bot no longer declares on, or that permit now refuses.
// It is what ends a session within a round of an organization's forbid.
func (m *Manager) Sweep(ctx context.Context) {
	m.cancelOver()
	on := map[string]bool{}
	for _, info := range m.src.Targets(ctx) {
		on[info.Kind] = m.permit(ctx, ConnectorOf(info.Kind))
	}
	// A hold whose lease ran out is no more in the note either.
	defer m.Note(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	for kind := range m.held {
		// A take over of a target the declaration no longer keeps on ends with it, and one whose lease
		// ran out is the Bot's again.
		if !on[kind] {
			delete(m.held, kind)
		}
		m.heldLocked(kind)
	}
	for kind, r := range m.running {
		if !on[kind] || m.outdatedLocked(ctx, kind, r) {
			_ = r.target.Close()
			delete(m.running, kind)
		}
	}
}

// Run sweeps every round until ctx ends, and then closes what runs.
func (m *Manager) Run(ctx context.Context, round time.Duration) {
	t := time.NewTicker(round)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			m.Close()
			return
		case <-t.C:
			m.Sweep(ctx)
		}
	}
}

// Close closes every target that runs.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for kind, r := range m.running {
		_ = r.target.Close()
		delete(m.running, kind)
	}
}

// Handler serves the tools at the root of a socket, as MCP's Streamable HTTP.
func (m *Manager) Handler() http.Handler { return m.handler(nil) }

func (m *Manager) handler(caller *Caller) http.Handler {
	server := m.Server()
	if caller != nil {
		server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				return next(context.WithValue(ctx, callerKey{}, *caller), method, req)
			}
		})
	}

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
}

// pick is the target of a call, started where it is not running, and its record.
func (m *Manager) pick(ctx context.Context, kind string) (*running, Turn, error) {
	if kind == "" {
		return nil, Turn{}, refuse(CodeTargetRequired, "name the target; screen_targets lists them, and none means this desktop")
	}
	var info *Info
	for _, i := range m.src.Targets(ctx) {
		if i.Kind == kind {
			info = &i
		}
	}
	if info == nil {
		return nil, Turn{}, refuse(CodeTargetRequired, "the bot has no target %q on; screen_targets lists them", kind)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.heldLocked(kind) {
		return nil, Turn{}, refuse(CodeTakenOver, "the person has taken over the target %q and has not handed it back", kind)
	}
	if !m.permit(ctx, ConnectorOf(kind)) {
		// One refused to this caller alone leaves the target to the others.
		if r, ok := m.running[kind]; ok && !m.permit(context.Background(), ConnectorOf(kind)) {
			_ = r.target.Close()
			delete(m.running, kind)
		}
		return nil, Turn{}, refuse(CodeStopped, "the target %q is stopped", kind)
	}
	if c, ok := m.src.(Confirming); ok && !c.Confirmed(ctx) {
		return nil, Turn{}, refuse(CodeNotConfirmed, "this task may not use the screen: it is not confirmed as one the owner wrote in this bot's chat in the "+
			"garam app on this computer. Ask the owner to write it there as a new message; if it is still refused, "+
			"to update the app.")
	}
	turn, giveUp, err := m.take(ctx)
	if err != nil {
		return nil, Turn{}, err
	}
	r, ok := m.running[kind]
	if !ok {
		t, err := m.src.Start(ctx, *info)
		if err != nil {
			giveUp()

			return nil, Turn{}, err
		}
		r = newRunning(t)
		m.running[kind] = r
	}
	if turn != (Turn{}) {
		if err := r.drive(turn); err != nil {
			giveUp()

			return nil, Turn{}, err
		}
	}

	return r, turn, nil
}

// pickLocked is pick, and then the target's one call: it waits its turn behind a call in hand, and
// answers what ends the call. The context it answers is the call's own, which a take over cancels.
func (m *Manager) pickLocked(ctx context.Context, kind string) (*running, context.Context, func(), error) {
	for {
		if err := m.reclaim(ctx); err != nil {
			return nil, nil, nil, err
		}
		r, _, err := m.pick(ctx, kind)
		if err != nil {
			return nil, nil, nil, err
		}
		select {
		case r.sem <- struct{}{}:
		case <-ctx.Done():
			return nil, nil, nil, ctx.Err()
		}
		// What was decided while the call waited holds for it: a target closed meanwhile is not the one
		// to work, and a target the owner or an organization stopped is refused.
		again, turn, err := m.pick(ctx, kind)
		if err != nil {
			<-r.sem

			return nil, nil, nil, err
		}
		if again != r {
			<-r.sem

			continue
		}
		if call, cctx, ok := m.begin(ctx, r, kind, turn); ok {
			return r, cctx, func() {
				m.end(r, call)
				m.keep(context.WithoutCancel(ctx), kind, r)
				<-r.sem
			}, nil
		}
		<-r.sem
	}
}

// begin records the call as in hand of r, where the person has not taken the target over meanwhile, and no
// other turn has come to drive it.
func (m *Manager) begin(ctx context.Context, r *running, kind string, turn Turn) (*inflight, context.Context, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.heldLocked(kind) || r.driver != turn {
		return nil, nil, false
	}
	cctx, cancel := context.WithCancel(ctx)
	call := &inflight{cancel: cancel, record: recordOf(ctx), turn: turn, done: make(chan struct{})}
	r.calls[call] = struct{}{}

	return call, cctx, true
}

func (m *Manager) end(r *running, call *inflight) {
	m.mu.Lock()
	delete(r.calls, call)
	m.mu.Unlock()
	call.cancel()
	close(call.done)
}

// heldLocked reports whether the person holds the target, and ends a take over whose lease ran out. The
// refs of a page the person may have changed are void once the Bot has it again. m.mu is held.
func (m *Manager) heldLocked(kind string) bool {
	until, ok := m.held[kind]
	if !ok {
		return false
	}
	if time.Now().Before(until) {
		return true
	}
	m.releaseLocked(kind)

	return false
}

func (m *Manager) releaseLocked(kind string) {
	delete(m.held, kind)
	delete(m.opened, kind)
	if r, ok := m.running[kind]; ok {
		r.refs = map[string]map[string]int64{}
	}
	m.handLocked(kind)
}

// shows fails where the Bot's task may not be answered what a page of host shows.
func (m *Manager) shows(r *running, host string) error {
	t, ok := r.target.(Showing)
	if !ok {
		return nil
	}
	if err := t.Shows(host); err != nil {
		// The host is not named: a page's maker chose it, and the list of tabs withholds the address.
		return refuse(CodeSiteRefused, "what a site of GitHub's shows is not open to this task: %v", err)
	}

	return nil
}

// showsTab is shows for every document tab shows now.
func (m *Manager) showsTab(ctx context.Context, r *running, tab string) error {
	t, ok := r.target.(Showing)
	if !ok {
		return nil
	}
	hosts, err := t.Drawn(ctx, tab)
	if err != nil {
		return err
	}
	for _, host := range hosts {
		if err := m.shows(r, host); err != nil {
			return err
		}
	}

	return nil
}

// hostname is the host of a page's address, empty where it has none.
func hostname(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}

	return u.Hostname()
}

// tab is the tab of a call: the one named, or the one used last, or the first the browser has.
func (m *Manager) tab(ctx context.Context, r *running, named string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if named != "" {
		r.current = named
		return named, nil
	}
	if r.current != "" {
		return r.current, nil
	}
	if r.foreign {
		return "", refuse(CodeTargetRequired, "name the tab; another chat used this screen last, and browser_tabs lists its tabs")
	}
	tabs, err := r.target.Tabs(ctx)
	if err != nil {
		return "", err
	}
	if len(tabs) == 0 {
		return "", refuse(CodeTargetRequired, "the target has no tab open; screen_open opens one")
	}
	r.current = tabs[0].ID

	return r.current, nil
}

func (m *Manager) handle(r *running, tab, ref string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h, ok := r.refs[tab][ref]; ok {
		return h, nil
	}

	return 0, refuse(CodeStaleRef, "the ref %q is not of the last screen_read of this tab; read again", ref)
}

// readTab replaces the tab's refs with those of a reading: each earlier ref is stale from now.
func (m *Manager) readTab(r *running, tab string, got Reading) []Element {
	m.mu.Lock()
	defer m.mu.Unlock()
	refs := map[string]int64{}
	out := make([]Element, len(got.Nodes))
	for i, n := range got.Nodes {
		n.Ref = "e" + strconv.Itoa(i+1)
		n.Name, n.Value = clip(n.Name), clip(n.Value)
		refs[n.Ref] = n.Handle
		out[i] = n.Element
	}
	r.refs[tab] = refs

	return out
}

// clip is s cut to MaxText bytes at a character's end.
func clip(s string) string {
	if len(s) <= MaxText {
		return s
	}
	cut := MaxText
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}

	return s[:cut]
}

func (m *Manager) forget(r *running, tab string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(r.refs, tab)
}

func (m *Manager) refOf(r *running, tab string, handle int64) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ref, h := range r.refs[tab] {
		if h == handle && handle != 0 {
			return ref
		}
	}

	return ""
}

// Server is the MCP server of the tools.
func (m *Manager) Server() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "screen", Version: Version}, nil)
	server.AddReceivingMiddleware(m.logCalls)
	m.register(server)

	return server
}

// logCalls writes a line for each tool call: its name, its target and its outcome. The arguments are
// read for the target alone, and no text of theirs reaches the line.
func (m *Manager) logCalls(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method != "tools/call" {
			return next(ctx, method, req)
		}
		started := time.Now()
		rec := &record{}
		res, err := next(context.WithValue(ctx, recordKey{}, rec), method, req)
		if rec.takenOver.Load() {
			// The person took the target over while the call was in hand: the call was cancelled, and the
			// Bot is told why and not that its page failed.
			res, err = failed(refuse(CodeTakenOver, "the person has taken over the target and has not handed it back")), nil
		}
		tool, target := "", ""
		if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok {
			tool = p.Name
			var a Where
			_ = json.Unmarshal(p.Arguments, &a)
			target = a.Target
		}
		failed := err != nil
		if r, ok := res.(*mcp.CallToolResult); ok && r != nil && r.IsError {
			failed = true
		}
		caller, _ := CallerOf(ctx)
		m.log.Info("screen call", "bot", caller.Bot, "tool", tool, "target", target, "failed", failed, "took", time.Since(started).Round(time.Millisecond))

		return res, err
	}
}
