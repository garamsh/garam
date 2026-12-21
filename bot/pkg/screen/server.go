package screen

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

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

// Permit is the tool-call decision of a connector name. It is asked on each call, and again each round.
type Permit func(ctx context.Context, connector string) bool

// Manager holds the targets running for one Bot and serves its tools.
type Manager struct {
	src    Source
	permit Permit

	mu      sync.Mutex
	running map[string]*running
}

type running struct {
	target  Target
	current string // the tab a call without a tab means
	refs    map[string]map[string]int64
}

// NewManager returns a Manager over src, each call and round checked with permit.
func NewManager(src Source, permit Permit) *Manager {
	return &Manager{src: src, permit: permit, running: map[string]*running{}}
}

// Sweep closes each running target that the Bot no longer declares on, or that permit now refuses.
// It is what ends a session within a round of an organization's forbid.
func (m *Manager) Sweep(ctx context.Context) {
	on := map[string]bool{}
	for _, info := range m.src.Targets(ctx) {
		on[info.Kind] = m.permit(ctx, ConnectorOf(info.Kind))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for kind, r := range m.running {
		if !on[kind] {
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
func (m *Manager) Handler() http.Handler {
	server := m.Server()

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
}

// pick is the target of a call, started where it is not running, and its record.
func (m *Manager) pick(ctx context.Context, kind string) (*running, error) {
	if kind == "" {
		return nil, refuse(CodeTargetRequired, "name the target; screen_targets lists them, and none means this desktop")
	}
	var info *Info
	for _, i := range m.src.Targets(ctx) {
		if i.Kind == kind {
			info = &i
		}
	}
	if info == nil {
		return nil, refuse(CodeTargetRequired, "the bot has no target %q on; screen_targets lists them", kind)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.permit(ctx, ConnectorOf(kind)) {
		if r, ok := m.running[kind]; ok {
			_ = r.target.Close()
			delete(m.running, kind)
		}
		return nil, refuse(CodeStopped, "the target %q is stopped", kind)
	}
	if r, ok := m.running[kind]; ok {
		return r, nil
	}
	t, err := m.src.Start(ctx, *info)
	if err != nil {
		return nil, err
	}
	r := &running{target: t, refs: map[string]map[string]int64{}}
	m.running[kind] = r

	return r, nil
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
		refs[n.Ref] = n.Handle
		out[i] = n.Element
	}
	r.refs[tab] = refs

	return out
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
	m.register(server)

	return server
}
