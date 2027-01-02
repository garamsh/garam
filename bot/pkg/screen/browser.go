package screen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// loadWithin is how long a navigation has to finish loading before the tool answers with what is there.
const loadWithin = 30 * time.Second

// Browser is a browser target over the DevTools pipe of a browser sandbox. Every request the
// browser makes, a redirect's and a subresource's too, passes through Fetch, which refuses a scheme or
// a host the target does not open: the proxy of the sandbox is the boundary, and this is the answer the
// engine reads.
type Browser struct {
	hosts []string
	c     *cdp

	mu      sync.Mutex
	pages   map[string]string        // tab id -> session
	ready   map[string]chan struct{} // tab id -> closed once the tab is set up
	going   map[string]*navigation   // session -> the navigation that waits
	refused map[string]string        // session -> the last document the browser was refused
	frames  map[string]string        // session of a frame of its own process -> the session it is in
	within  time.Duration            // how long a navigation is waited for
}

// navigation is what a tab told since it was sent to an address. Another document's news may be among it:
// the error page of a navigation that was refused before, or the page a script of the new one went on to.
type navigation struct {
	tab     string
	began   []string        // the loaders of the tab's documents, in the order they began
	loaded  map[string]bool // by loader
	within  bool            // the page went to a place in itself
	changed chan struct{}   // signalled at each of these
}

// done is whether the document of loader has loaded, or one that followed it in its place. An empty loader
// is of a navigation to a place in the page there is.
func (n *navigation) done(loader string) bool {
	if loader == "" {
		return n.within
	}
	i := slices.Index(n.began, loader)

	return i >= 0 && slices.ContainsFunc(n.began[i:], func(l string) bool { return n.loaded[l] })
}

// NewBrowser takes the pipe of a browser that has started. hosts are the names the target reaches.
func NewBrowser(ctx context.Context, pipe io.ReadWriteCloser, hosts []string) (*Browser, error) {
	b := &Browser{
		hosts: lowered(hosts), pages: map[string]string{}, ready: map[string]chan struct{}{},
		going: map[string]*navigation{}, refused: map[string]string{}, frames: map[string]string{},
		within: loadWithin,
	}
	b.c = newCDP(pipe, b.onEvent)
	go b.c.read() // a browser that ran on speaks at once
	if err := b.c.call(ctx, "", "Target.setAutoAttach", autoAttach, nil); err != nil {
		_ = b.c.close()
		return nil, err
	}

	return b, nil
}

// AdoptBrowser is NewBrowser for a browser that another drove before, whose pipe tells again which pages it is
// attached to and which requests it holds. It returns once each of its tabs can be worked.
func AdoptBrowser(ctx context.Context, pipe io.ReadWriteCloser, hosts []string) (*Browser, error) {
	b, err := NewBrowser(ctx, pipe, hosts)
	if err != nil {
		return nil, err
	}
	tabs, err := b.Tabs(ctx)
	for _, tab := range tabs {
		if err == nil {
			err = b.waitReady(ctx, tab.ID)
		}
	}
	if err != nil {
		_ = b.Close()
		return nil, fmt.Errorf("the browser's tabs: %w", err)
	}

	return b, nil
}

// lowered is hosts in lower case.
func lowered(hosts []string) []string {
	out := slices.Clone(hosts)
	for i, h := range out {
		out[i] = strings.ToLower(h)
	}

	return out
}

var autoAttach = map[string]any{"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true}

func (b *Browser) onEvent(session, method string, params json.RawMessage) {
	switch method {
	case "Page.lifecycleEvent", "Page.navigatedWithinDocument":
		b.onPage(session, method, params)
	case "Target.attachedToTarget":
		b.onFrame(session, params)
		go b.onHeld(session, method, params)
	case "Fetch.requestPaused":
		go b.onHeld(session, method, params)
	case "Target.detachedFromTarget":
		var e struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(params, &e) == nil {
			b.mu.Lock()
			delete(b.frames, e.SessionID)
			b.mu.Unlock()
		}
	}
}

// onFrame notes, in the order the browser tells it, a frame that another process draws.
func (b *Browser) onFrame(session string, params json.RawMessage) {
	var e struct {
		SessionID  string `json:"sessionId"`
		TargetInfo struct {
			Type string `json:"type"`
		} `json:"targetInfo"`
	}
	if json.Unmarshal(params, &e) == nil && e.TargetInfo.Type == "iframe" {
		b.mu.Lock()
		b.frames[e.SessionID] = session
		b.mu.Unlock()
	}
}

// onPage notes what a tab tells for the navigation that waits in it.
func (b *Browser) onPage(session, method string, params json.RawMessage) {
	var e struct {
		FrameID  string `json:"frameId"`
		LoaderID string `json:"loaderId"`
		Name     string `json:"name"`
	}
	if json.Unmarshal(params, &e) != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	n := b.going[session]
	if n == nil || e.FrameID != n.tab { // the main frame's id is the tab's
		return
	}
	switch {
	case method == "Page.navigatedWithinDocument":
		n.within = true
	case e.Name == "init":
		n.began = append(n.began, e.LoaderID)
	case e.Name == "load":
		n.loaded[e.LoaderID] = true
	default:
		return
	}
	select {
	case n.changed <- struct{}{}:
	default:
	}
}

// onHeld lets what the browser holds go on, or not: a target at its start, or a request.
func (b *Browser) onHeld(session, method string, params json.RawMessage) {
	ctx, cancel := context.WithTimeout(context.Background(), loadWithin)
	defer cancel()
	switch method {
	case "Target.attachedToTarget":
		var e struct {
			SessionID  string `json:"sessionId"`
			TargetInfo struct {
				TargetID string `json:"targetId"`
				Type     string `json:"type"`
			} `json:"targetInfo"`
		}
		if json.Unmarshal(params, &e) != nil {
			return
		}
		// Each target is held at its start until its requests pass the filter: a page, a frame of
		// its own or a worker. One the filter cannot be installed in is closed and never let run: the
		// filter is what refuses a scheme or a host, so no filter is no target.
		if err := b.c.call(ctx, e.SessionID, "Fetch.enable", map[string]any{"patterns": []map[string]string{{"urlPattern": "*"}}}, nil); err != nil {
			_ = b.c.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": e.TargetInfo.TargetID}, nil)
			return
		}
		// What holds the pipe learns so of a held request that its page cancelled (Network.loadingFailed).
		_ = b.c.call(ctx, e.SessionID, "Network.enable", map[string]int{"maxTotalBufferSize": 0, "maxResourceBufferSize": 0}, nil)
		_ = b.c.call(ctx, e.SessionID, "Target.setAutoAttach", autoAttach, nil)
		if e.TargetInfo.Type == "page" {
			_ = b.c.call(ctx, e.SessionID, "Page.enable", map[string]any{}, nil)
			_ = b.c.call(ctx, e.SessionID, "Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}, nil)
			_ = b.c.call(ctx, e.SessionID, "DOM.enable", map[string]any{}, nil)
			b.mu.Lock()
			b.pages[e.TargetInfo.TargetID] = e.SessionID
			ready := b.ready[e.TargetInfo.TargetID]
			b.mu.Unlock()
			if ready != nil {
				close(ready)
			}
		}
		_ = b.c.call(ctx, e.SessionID, "Runtime.runIfWaitingForDebugger", map[string]any{}, nil)
	case "Fetch.requestPaused":
		var e struct {
			RequestID string `json:"requestId"`
			Type      string `json:"resourceType"`
			Request   struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		if json.Unmarshal(params, &e) != nil {
			return
		}
		if b.passes(e.Request.URL, e.Type == "Document") {
			_ = b.c.call(ctx, session, "Fetch.continueRequest", map[string]any{"requestId": e.RequestID}, nil)
			return
		}
		if e.Type == "Document" {
			b.mu.Lock()
			b.refused[session] = e.Request.URL
			b.mu.Unlock()
		}
		_ = b.c.call(ctx, session, "Fetch.failRequest", map[string]any{"requestId": e.RequestID, "errorReason": "BlockedByClient"}, nil)
	}
}

// passes is whether a request the browser makes goes on. A document, which is a navigation or a
// redirect of one, passes the scheme and host rule; so does any request of http or https. An inline
// resource (data and blob) is not a place the page goes to, and is let through unless it is a document.
func (b *Browser) passes(raw string, document bool) bool {
	if !document {
		if u, err := url.Parse(raw); err == nil {
			switch strings.ToLower(u.Scheme) {
			case "data", "blob":
				return true
			}
		}
	}

	return checkSite(raw, b.hosts) == nil
}

func (b *Browser) session(tab string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if s, ok := b.pages[tab]; ok {
		return s, nil
	}

	return "", refuse(CodeTargetRequired, "the browser has no tab %q; browser_tabs lists them", tab)
}

func (b *Browser) Tabs(ctx context.Context) ([]Tab, error) {
	var got struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
			Title    string `json:"title"`
			URL      string `json:"url"`
		} `json:"targetInfos"`
	}
	if err := b.c.call(ctx, "", "Target.getTargets", map[string]any{}, &got); err != nil {
		return nil, err
	}
	tabs := []Tab{}
	for _, t := range got.TargetInfos {
		if t.Type == "page" {
			tabs = append(tabs, Tab{ID: t.TargetID, URL: t.URL, Title: t.Title})
		}
	}

	return tabs, nil
}

func (b *Browser) Open(ctx context.Context, address string) (Tab, error) {
	if err := checkSite(address, b.hosts); err != nil {
		return Tab{}, err
	}
	var made struct {
		TargetID string `json:"targetId"`
	}
	// A page starts at about:blank, the one address let through, and is taken to address once it is set up.
	// The attach event may come before createTarget answers, so the wait is made for the id after.
	if err := b.c.call(ctx, "", "Target.createTarget", map[string]any{"url": blank}, &made); err != nil {
		return Tab{}, err
	}
	if err := b.waitReady(ctx, made.TargetID); err != nil {
		return Tab{}, err
	}
	if err := b.Navigate(ctx, made.TargetID, address); err != nil {
		_ = b.c.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": made.TargetID}, nil)
		return Tab{}, err
	}
	tabs, err := b.Tabs(ctx)
	if err != nil {
		return Tab{}, err
	}
	for _, t := range tabs {
		if t.ID == made.TargetID {
			return t, nil
		}
	}

	return Tab{ID: made.TargetID, URL: address}, nil
}

func (b *Browser) waitReady(ctx context.Context, id string) error {
	for {
		b.mu.Lock()
		_, set := b.pages[id]
		b.mu.Unlock()
		if set {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (b *Browser) Navigate(ctx context.Context, tab, address string) error {
	if err := checkSite(address, b.hosts); err != nil {
		return err
	}
	session, err := b.session(tab)
	if err != nil {
		return err
	}
	n := &navigation{tab: tab, loaded: map[string]bool{}, changed: make(chan struct{}, 1)}
	b.mu.Lock()
	b.going[session] = n
	delete(b.refused, session)
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.going[session] == n {
			delete(b.going, session)
		}
	}()
	var nav struct {
		LoaderID  string `json:"loaderId"`
		ErrorText string `json:"errorText"`
	}
	// A site that takes the connection and answers nothing holds this answer back without end.
	asked, cancel := context.WithTimeout(ctx, b.within)
	err = b.c.call(asked, session, "Page.navigate", map[string]any{"url": address}, &nav)
	cancel()
	if err == nil && nav.ErrorText == "" {
		err = b.waitLoaded(ctx, n, nav.LoaderID)
	}
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
			b.stop(ctx, session)
		}
		return err
	}
	b.mu.Lock()
	refused, wasRefused := b.refused[session]
	b.mu.Unlock()
	switch {
	case wasRefused:
		return refuse(CodeSiteRefused, "the navigation or a redirect of it went to %s, which the target does not open", hostOf(refused))
	case nav.ErrorText == "net::ERR_BLOCKED_BY_CLIENT" || nav.ErrorText == "net::ERR_UNSAFE_REDIRECT":
		// The browser's own refusal of a redirect it will not follow, such as one to a file.
		return refuse(CodeSiteRefused, "the navigation or a redirect of it went to an address the target does not open")
	case nav.ErrorText != "":
		return fmt.Errorf("the page did not open: %s", nav.ErrorText)
	}

	return nil
}

// waitLoaded returns once n is done, or after loadWithin with what is there.
func (b *Browser) waitLoaded(ctx context.Context, n *navigation, loader string) error {
	late := time.After(loadWithin)
	for {
		b.mu.Lock()
		done := n.done(loader)
		b.mu.Unlock()
		if done {
			return nil
		}
		select {
		case <-n.changed:
		case <-ctx.Done():
			return ctx.Err()
		case <-late:
			return nil
		}
	}
}

// hostOf names where an address is, as far as is safe to tell.
func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}

	return "an address of a scheme it does not open"
}

type axValue struct {
	Value json.RawMessage `json:"value"`
}

func (v axValue) text() string {
	var s string
	if json.Unmarshal(v.Value, &s) == nil {
		return s
	}

	return ""
}

// skippedRoles are nodes of the accessibility tree that say nothing to a reader of a page.
var skippedRoles = map[string]bool{"none": true, "generic": true, "presentation": true, "InlineTextBox": true, "LineBreak": true, "": true}

func (b *Browser) Read(ctx context.Context, tab string) (Reading, error) {
	session, err := b.session(tab)
	if err != nil {
		return Reading{}, err
	}
	var tree struct {
		Nodes []struct {
			NodeID    string   `json:"nodeId"`
			Ignored   bool     `json:"ignored"`
			Role      axValue  `json:"role"`
			Name      axValue  `json:"name"`
			Value     axValue  `json:"value"`
			ChildIDs  []string `json:"childIds"`
			BackendID int64    `json:"backendDOMNodeId"`
		} `json:"nodes"`
	}
	if err := b.c.call(ctx, session, "Accessibility.getFullAXTree", map[string]any{}, &tree); err != nil {
		return Reading{}, err
	}
	byID := map[string]int{}
	for i, n := range tree.Nodes {
		byID[n.NodeID] = i
	}
	out := Reading{Nodes: []Node{}}
	var walk func(id string, depth int, parent string) bool
	walk = func(id string, depth int, parent string) bool {
		i, ok := byID[id]
		if !ok {
			return true
		}
		n := tree.Nodes[i]
		next, name := depth, n.Name.text()
		// A text node that repeats its parent's name adds nothing to the list.
		repeated := n.Role.text() == "StaticText" && name == parent
		if !n.Ignored && !skippedRoles[n.Role.text()] && n.BackendID != 0 && !repeated {
			if len(out.Nodes) == MaxElements {
				out.Truncated = true
				return false
			}
			node, secret := b.element(ctx, session, n.BackendID, n.Role.text(), name, n.Value.text(), depth)
			out.Nodes = append(out.Nodes, node)
			if secret {
				// What a password field shows, its masked text, tells its length, so no node below it is answered.
				return true
			}
			next, parent = depth+1, name
		}
		for _, c := range n.ChildIDs {
			if !walk(c, next, parent) {
				return false
			}
		}

		return true
	}
	if len(tree.Nodes) > 0 {
		walk(tree.Nodes[0].NodeID, 0, "")
	}
	hosts, err := b.drawn(ctx, session)
	if err != nil {
		return Reading{}, err
	}
	out.Host = hosts[0]

	return out, nil
}

// stop ends the navigation of a call that was given up. Left to go on, it keeps the tab from telling what it
// shows until the site answers.
func (b *Browser) stop(ctx context.Context, session string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), drawnWithin)
	defer cancel()
	// A tab that will not stop is still asked what it shows, and answers nothing of it where it cannot tell.
	_ = b.c.call(ctx, session, "Page.stopLoading", map[string]any{}, nil)
}

// drawnWithin is how long a tab has to say what it shows.
const drawnWithin = 5 * time.Second

// frameTree is a document and those of its frames that the same process draws.
type frameTree struct {
	Frame struct {
		URL string `json:"url"`
	} `json:"frame"`
	Children []frameTree `json:"childFrames"`
}

func (t frameTree) hosts() []string {
	// A blob's address is the site's that made it.
	out := []string{hostname(strings.TrimPrefix(t.Frame.URL, "blob:"))}
	for _, c := range t.Children {
		out = append(out, c.hosts()...)
	}

	return out
}

// Drawn asks the tab's own documents, and not the browser's list of tabs, which names the address a tab is on
// its way to while it shows the page before.
func (b *Browser) Drawn(ctx context.Context, tab string) ([]string, error) {
	session, err := b.session(tab)
	if err != nil {
		return nil, err
	}

	return b.drawn(ctx, session)
}

// drawn are the hosts of the documents of session and of the frames of other processes in it, the session's
// own first.
func (b *Browser) drawn(ctx context.Context, session string) ([]string, error) {
	var got struct {
		Tree frameTree `json:"frameTree"`
	}
	ctx, cancel := context.WithTimeout(ctx, drawnWithin)
	defer cancel()
	if err := b.c.call(ctx, session, "Page.getFrameTree", map[string]any{}, &got); err != nil {
		return nil, err
	}
	hosts := got.Tree.hosts()
	for _, child := range b.framesOf(session) {
		more, err := b.drawn(ctx, child)
		if err != nil {
			return nil, err
		}
		hosts = append(hosts, more...)
	}

	return hosts, nil
}

// framesOf are the sessions of the frames drawn by another process than that of session.
func (b *Browser) framesOf(session string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for child, parent := range b.frames {
		if parent == session {
			out = append(out, child)
		}
	}

	return out
}

// element is the node of a backend id, its value withheld where it is a password field's.
func (b *Browser) element(ctx context.Context, session string, handle int64, role, name, value string, depth int) (n Node, password bool) {
	n = Node{Handle: handle, Element: Element{Role: role, Name: name, Value: value, Depth: depth}}
	if role == "textbox" || role == "searchbox" || role == "combobox" {
		var d struct {
			Node struct {
				Attributes []string `json:"attributes"`
			} `json:"node"`
		}
		err := b.c.call(ctx, session, "DOM.describeNode", map[string]any{"backendNodeId": handle}, &d)
		a := d.Node.Attributes
		password = err != nil // a field that cannot be told apart is not read
		for i := 0; i+1 < len(a); i += 2 {
			if a[i] == "type" && strings.EqualFold(a[i+1], "password") {
				password = true
			}
		}
		if password {
			n.Value = ""
		}
	}
	if x, y, w, h, err := b.box(ctx, session, handle); err == nil {
		n.Bounds = Bounds{X: x, Y: y, Width: w, Height: h}
	}

	return n, password
}

// box is the content box of a node.
func (b *Browser) box(ctx context.Context, session string, handle int64) (x, y, w, h float64, err error) {
	var m struct {
		Model struct {
			Content []float64 `json:"content"`
		} `json:"model"`
	}
	if err = b.c.call(ctx, session, "DOM.getBoxModel", map[string]any{"backendNodeId": handle}, &m); err != nil {
		return
	}
	q := m.Model.Content
	if len(q) != 8 {
		return 0, 0, 0, 0, errors.New("the node has no box")
	}
	x, y = math.Min(q[0], q[6]), math.Min(q[1], q[3])
	w, h = math.Abs(q[2]-q[0]), math.Abs(q[7]-q[1])

	return
}

func (b *Browser) Screenshot(ctx context.Context, tab string) ([]byte, error) {
	session, err := b.session(tab)
	if err != nil {
		return nil, err
	}
	var shot struct {
		Data string `json:"data"`
	}
	if err := b.c.call(ctx, session, "Page.captureScreenshot", map[string]any{"format": "png"}, &shot); err != nil {
		return nil, err
	}
	// The answer is bounded before it is decoded, so a page does not choose how much is held.
	if base64.StdEncoding.DecodedLen(len(shot.Data)) > MaxScreenshot {
		return nil, fmt.Errorf("the screenshot is larger than %d bytes; scroll or read the tab instead", MaxScreenshot)
	}

	return base64.StdEncoding.DecodeString(shot.Data)
}

func (b *Browser) press(ctx context.Context, session string, x, y float64) error {
	for _, e := range []map[string]any{
		{"type": "mouseMoved", "x": x, "y": y},
		{"type": "mousePressed", "x": x, "y": y, "button": "left", "clickCount": 1},
		{"type": "mouseReleased", "x": x, "y": y, "button": "left", "clickCount": 1},
	} {
		if err := b.c.call(ctx, session, "Input.dispatchMouseEvent", e, nil); err != nil {
			return err
		}
	}

	return nil
}

func (b *Browser) Click(ctx context.Context, tab string, handle int64) error {
	session, err := b.session(tab)
	if err != nil {
		return err
	}
	_ = b.c.call(ctx, session, "DOM.scrollIntoViewIfNeeded", map[string]any{"backendNodeId": handle}, nil)
	x, y, w, h, err := b.box(ctx, session, handle)
	if err != nil {
		return err
	}

	return b.press(ctx, session, x+w/2, y+h/2)
}

func (b *Browser) ClickAt(ctx context.Context, tab string, x, y float64) (int64, error) {
	session, err := b.session(tab)
	if err != nil {
		return 0, err
	}
	var at struct {
		BackendNodeID int64 `json:"backendNodeId"`
	}
	// A point with no node is a click all the same, on the page.
	_ = b.c.call(ctx, session, "DOM.getNodeForLocation", map[string]any{"x": int(x), "y": int(y)}, &at)

	return at.BackendNodeID, b.press(ctx, session, x, y)
}

func (b *Browser) Type(ctx context.Context, tab string, handle int64, text string) error {
	session, err := b.session(tab)
	if err != nil {
		return err
	}
	if err := b.c.call(ctx, session, "DOM.focus", map[string]any{"backendNodeId": handle}, nil); err != nil {
		return err
	}

	return b.c.call(ctx, session, "Input.insertText", map[string]any{"text": text}, nil)
}

func (b *Browser) Insert(ctx context.Context, tab, text string) error {
	session, err := b.session(tab)
	if err != nil {
		return err
	}

	return b.c.call(ctx, session, "Input.insertText", map[string]any{"text": text}, nil)
}

func (b *Browser) Scroll(ctx context.Context, tab string, dx, dy float64) error {
	session, err := b.session(tab)
	if err != nil {
		return err
	}

	return b.c.call(ctx, session, "Input.dispatchMouseEvent",
		map[string]any{"type": "mouseWheel", "x": 100, "y": 100, "deltaX": dx, "deltaY": dy}, nil)
}

func (b *Browser) Close() error { return b.c.close() }
