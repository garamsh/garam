package screen

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Where is what each tool but screen_targets takes first: the target, which no call may omit.
type Where struct {
	Target string `json:"target,omitempty" jsonschema:"the target to work, as screen_targets names it; required, and an omitted target is never this desktop"`
}

type tabArg struct {
	Where
	Tab string `json:"tab,omitempty" jsonschema:"the tab, as browser_tabs names it; the tab used last where omitted"`
}

type openArgs struct {
	Where
	URL string `json:"url" jsonschema:"an http or https address; no other scheme opens"`
}

type navigateArgs struct {
	tabArg
	URL string `json:"url" jsonschema:"an http or https address; no other scheme opens"`
}

type clickArgs struct {
	tabArg
	Ref string   `json:"ref,omitempty" jsonschema:"an element's ref from the last screen_read of the tab"`
	X   *float64 `json:"x,omitempty" jsonschema:"a point's x in CSS pixels, with y, where no ref is given"`
	Y   *float64 `json:"y,omitempty" jsonschema:"a point's y in CSS pixels"`
}

type typeArgs struct {
	tabArg
	Ref  string `json:"ref" jsonschema:"the ref of the field from the last screen_read of the tab"`
	Text string `json:"text" jsonschema:"the text to put in it"`
}

type scrollArgs struct {
	tabArg
	DX float64 `json:"dx,omitempty" jsonschema:"pixels to the right"`
	DY float64 `json:"dy,omitempty" jsonschema:"pixels down"`
}

// TargetState is one target of screen_targets' answer.
type TargetState struct {
	Target string   `json:"target"`
	Kind   string   `json:"kind"`
	State  string   `json:"state"`
	Hosts  []string `json:"hosts"`
	// Held is whether the person has taken the target over.
	Held bool `json:"held"`
}

// Targets is screen_targets' answer.
type Targets struct {
	Targets []TargetState `json:"targets"`
}

// Opened is what screen_open and browser_navigate answer.
type Opened struct {
	Tab string `json:"tab"`
	URL string `json:"url"`
}

// Tabs is browser_tabs' answer.
type Tabs struct {
	Tabs []Tab `json:"tabs"`
}

// Read is screen_read's answer: a flat list in document order, and the host it is of.
type Read struct {
	Host      string    `json:"host"`
	Elements  []Element `json:"elements"`
	Truncated bool      `json:"truncated"`
}

// Clicked is screen_click's answer: the ref of the element a click by point reached, where the last read has it.
type Clicked struct {
	Ref string `json:"ref,omitempty"`
}

// Done is what a tool with nothing to tell answers.
type Done struct {
	OK bool `json:"ok"`
}

func (m *Manager) register(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "screen_targets",
		Description: "List the screens this bot works, each with its state and the hosts it reaches.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, Targets, error) {
		out := Targets{Targets: []TargetState{}}
		for _, info := range m.src.Targets(ctx) {
			state := "ready"
			if !m.permit(ctx, ConnectorOf(info.Kind)) {
				state = CodeStopped
			}
			m.mu.Lock()
			if _, ok := m.running[info.Kind]; ok && state == "ready" {
				state = "running"
			}
			m.mu.Unlock()
			out.Targets = append(out.Targets, TargetState{Target: info.Kind, Kind: info.Kind, State: state, Hosts: append([]string{}, info.Hosts...), Held: m.isHeld(info.Kind)})
		}

		return nil, out, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "screen_open",
		Description: "Open an http or https address in a new tab of a target. Any other scheme, and any host the target does not list, is refused.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a openArgs) (*mcp.CallToolResult, Opened, error) {
		// An address the target does not open is refused before the target is started for it. A call that
		// names no target is answered target-required first.
		if a.Target != "" {
			if err := CheckURL(a.URL); err != nil {
				return nil, Opened{}, err
			}
		}
		r, ctx, release, err := m.pickLocked(ctx, a.Target)
		if err != nil {
			return nil, Opened{}, err
		}
		defer release()
		tab, err := r.target.Open(ctx, a.URL)
		if err != nil {
			return nil, Opened{}, err
		}
		m.mu.Lock()
		r.current = tab.ID
		m.mu.Unlock()

		return nil, Opened{Tab: tab.ID, URL: tab.URL}, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "browser_tabs",
		Description: "List the tabs a browser target has open.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a Where) (*mcp.CallToolResult, Tabs, error) {
		r, ctx, release, err := m.pickLocked(ctx, a.Target)
		if err != nil {
			return nil, Tabs{}, err
		}
		defer release()
		tabs, err := r.target.Tabs(ctx)
		// A tab whose page the task may not be shown is listed with neither its address nor its title.
		for i, t := range tabs {
			if m.shows(r, hostname(t.URL)) != nil {
				tabs[i] = Tab{ID: t.ID}
			}
		}

		return nil, Tabs{Tabs: tabs}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "browser_navigate",
		Description: "Take a tab to an http or https address. A redirect to any other scheme or host is refused as an open is.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a navigateArgs) (*mcp.CallToolResult, Opened, error) {
		r, ctx, tab, release, err := m.aim(ctx, a.tabArg)
		if err != nil {
			return nil, Opened{}, err
		}
		defer release()
		if err := CheckURL(a.URL); err != nil {
			return nil, Opened{}, err
		}
		m.forget(r, tab)
		if err := r.target.Navigate(ctx, tab, a.URL); err != nil {
			return nil, Opened{}, err
		}

		return nil, Opened{Tab: tab, URL: a.URL}, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "screen_read",
		Description: "Read a tab as a flat list of its elements in document order: ref, WAI-ARIA role, name, value, bounds and depth. " +
			"At most 500 elements, and truncated says there were more. A password field's value is never answered. " +
			"A ref is valid until the next screen_read of the tab.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a tabArg) (*mcp.CallToolResult, Read, error) {
		r, ctx, tab, release, err := m.aim(ctx, a)
		if err != nil {
			return nil, Read{}, err
		}
		defer release()
		// Asked before and after, so that a page that moves on while it is read is asked about too.
		if err := m.showsTab(ctx, r, tab); err != nil {
			return nil, Read{}, err
		}
		got, err := r.target.Read(ctx, tab)
		if err != nil {
			return nil, Read{}, err
		}
		if err := m.shows(r, got.Host); err != nil {
			return nil, Read{}, err
		}
		if err := m.showsTab(ctx, r, tab); err != nil {
			return nil, Read{}, err
		}

		return nil, Read{Host: got.Host, Elements: m.readTab(r, tab, got), Truncated: got.Truncated}, nil
	})
	s.AddTool(&mcp.Tool{
		Name:        "screen_screenshot",
		Description: "A PNG of a tab.",
		InputSchema: mustSchema[tabArg](),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, m.screenshot)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "screen_click",
		Description: "Click an element by its ref, or a point by x and y; a click by point answers the ref there.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a clickArgs) (*mcp.CallToolResult, Clicked, error) {
		r, ctx, tab, release, err := m.aim(ctx, a.tabArg)
		if err != nil {
			return nil, Clicked{}, err
		}
		defer release()
		if a.Ref != "" {
			h, err := m.handle(r, tab, a.Ref)
			if err != nil {
				return nil, Clicked{}, err
			}

			return nil, Clicked{Ref: a.Ref}, r.target.Click(ctx, tab, h)
		}
		if a.X == nil || a.Y == nil {
			return nil, Clicked{}, refuse(CodeInvalidArgument, "name a ref from screen_read, or a point by x and y")
		}
		h, err := r.target.ClickAt(ctx, tab, *a.X, *a.Y)

		return nil, Clicked{Ref: m.refOf(r, tab, h)}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "screen_type",
		Description: "Put text in the field of a ref.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a typeArgs) (*mcp.CallToolResult, Done, error) {
		r, ctx, tab, release, err := m.aim(ctx, a.tabArg)
		if err != nil {
			return nil, Done{}, err
		}
		defer release()
		h, err := m.handle(r, tab, a.Ref)
		if err != nil {
			return nil, Done{}, err
		}

		return nil, Done{OK: true}, r.target.Type(ctx, tab, h, a.Text)
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "screen_scroll",
		Description: "Scroll a tab by dx and dy pixels.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, a scrollArgs) (*mcp.CallToolResult, Done, error) {
		r, ctx, tab, release, err := m.aim(ctx, a.tabArg)
		if err != nil {
			return nil, Done{}, err
		}
		defer release()

		return nil, Done{OK: true}, r.target.Scroll(ctx, tab, a.DX, a.DY)
	})
}

// aim is the running target, in its one call, and the tab a call is of. release ends the call, and the
// context it answers is the one the call works by.
func (m *Manager) aim(ctx context.Context, a tabArg) (*running, context.Context, string, func(), error) {
	r, ctx, release, err := m.pickLocked(ctx, a.Target)
	if err != nil {
		return nil, nil, "", nil, err
	}
	tab, err := m.tab(ctx, r, a.Tab)
	if err != nil {
		release()

		return nil, nil, "", nil, err
	}

	return r, ctx, tab, release, nil
}
