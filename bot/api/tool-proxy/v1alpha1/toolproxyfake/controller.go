package toolproxyfake

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
)

// ControllerTool is one MCP tool a controller-mode place's client offers.
type ControllerTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// ControllerBot is one bot a controller-mode place holds, with its controller-mode entries and each one's list, nil
// where the client gave none.
type ControllerBot struct {
	Namespace, Name, UID string
	Entries              map[string][]ControllerTool
}

// ControllerCall is one call the place hands its client.
type ControllerCall struct {
	Bot         ControllerBot
	Entry, Name string
	Arguments   json.RawMessage
}

// ControllerAnswer is the client's answer: one text, and whether it is a tool error.
type ControllerAnswer struct {
	Text    string
	IsError bool
}

// ErrUnknown is a bot or entry the place does not hold.
var ErrUnknown = errors.New("the place holds no such bot or controller-mode entry")

// Controller is interface 8's reference place of the controller mode (README.md §The controller mode): it issues
// its own opaque tool tokens, holds its bots in memory, answers MCP on each entry's socket itself and
// hands each call to its client.
type Controller struct {
	// Answer is the client: it takes each call and answers it.
	Answer func(ControllerCall) ControllerAnswer
	// Now is the clock. Nil is time.Now.
	Now func() time.Time

	mu     sync.Mutex
	bots   map[string]ControllerBot
	tokens map[string]controllerToken
}

// controllerToken is what a token names: its bot, its entry and its end.
type controllerToken struct {
	uid, entry string
	expires    time.Time
}

func (g *Controller) now() time.Time {
	if g.Now == nil {
		return time.Now()
	}
	return g.Now()
}

// SetBot holds b, replacing the bot of its UID.
func (g *Controller) SetBot(b ControllerBot) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.bots == nil {
		g.bots = map[string]ControllerBot{}
	}
	g.bots[b.UID] = b
}

// RemoveBot drops the bot uid.
func (g *Controller) RemoveBot(uid string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.bots, uid)
}

// held answers the bot of uid and its entry's list, where the place holds both.
func (g *Controller) held(uid, entry string) (ControllerBot, []ControllerTool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	b, ok := g.bots[uid]
	if !ok {
		return ControllerBot{}, nil, false
	}
	list, ok := b.Entries[entry]
	return b, list, ok
}

// Issue issues a token of bot's entry, living an hour (CTRL-1, TOKEN-1).
func (g *Controller) Issue(bot ControllerBot, entry string) (string, int64, error) {
	held, _, ok := g.held(bot.UID, entry)
	if !ok || held.Namespace != bot.Namespace || held.Name != bot.Name {
		return "", 0, ErrUnknown
	}
	token := rand.Text() + rand.Text()
	g.mu.Lock()
	if g.tokens == nil {
		g.tokens = map[string]controllerToken{}
	}
	g.tokens[token] = controllerToken{uid: bot.UID, entry: entry, expires: g.now().Add(v1alpha1.MaxTokenLife)}
	g.mu.Unlock()
	return token, int64(v1alpha1.MaxTokenLife / time.Second), nil
}

// Socket serves entry's tool surface at its root alone (CTRL-2, CTRL-3).
func (g *Controller) Socket(entry string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/" {
			refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "the entry's socket serves its root alone")
			return
		}
		g.mu.Lock()
		named, ok := g.tokens[v1alpha1.BearerToken(r.Header.Get(v1alpha1.HeaderAuthorization))]
		g.mu.Unlock()
		if !ok || !g.now().Before(named.expires) {
			w.Header().Set(v1alpha1.HeaderAuthenticate, `Bearer error="invalid_token"`)
			refuse(w, http.StatusUnauthorized, v1alpha1.CodeInvalidToken, "the tool token is missing, invalid or expired")
			return
		}
		bot, list, held := g.held(named.uid, entry)
		if named.entry != entry || !held {
			refuse(w, http.StatusForbidden, v1alpha1.CodeForbidden, "the token is for another entry, or its bot no longer declares it")
			return
		}
		g.mcp(w, r, bot, entry, list)
	})
}

// rpcRequest is one JSON-RPC message of MCP's.
type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// mcp answers one JSON-RPC message as an MCP server of list's tools answers it, with a JSON body:
// initialize, tools/list and tools/call, a notification with 202, and anything else as a method
// MCP's server does not know.
func (g *Controller) mcp(w http.ResponseWriter, r *http.Request, bot ControllerBot, entry string, list []ControllerTool) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		refuse(w, http.StatusMethodNotAllowed, v1alpha1.CodeInvalid, "the reference serves POST alone")
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, v1alpha1.MaxRequestBody)).Decode(&req); err != nil {
		rpcAnswer(w, nil, nil, &rpcError{Code: -32700, Message: "parse error"})
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		rpcAnswer(w, req.ID, map[string]any{
			"protocolVersion": params.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "garam-tools-reference", "version": "1"},
		}, nil)
	case "tools/list":
		tools := list
		if tools == nil {
			tools = []ControllerTool{}
		}
		rpcAnswer(w, req.ID, map[string]any{"tools": tools}, nil)
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || !offers(list, params.Name) {
			rpcAnswer(w, req.ID, nil, &rpcError{Code: -32602, Message: "unknown tool"})
			return
		}
		if len(params.Arguments) == 0 {
			params.Arguments = json.RawMessage(`{}`)
		}
		answer := g.Answer(ControllerCall{Bot: bot, Entry: entry, Name: params.Name, Arguments: params.Arguments})
		rpcAnswer(w, req.ID, map[string]any{
			"content": []map[string]string{{"type": "text", "text": answer.Text}},
			"isError": answer.IsError,
		}, nil)
	default:
		rpcAnswer(w, req.ID, nil, &rpcError{Code: -32601, Message: "method not found"})
	}
}

func offers(list []ControllerTool, name string) bool {
	return slices.ContainsFunc(list, func(t ControllerTool) bool { return t.Name == name })
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func rpcAnswer(w http.ResponseWriter, id json.RawMessage, result any, failure *rpcError) {
	body := map[string]any{"jsonrpc": "2.0", "id": id}
	if failure != nil {
		body["error"] = failure
	} else {
		body["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// refuse answers ErrorBody (T-3).
func refuse(w http.ResponseWriter, status int, code v1alpha1.Code, why string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v1alpha1.ErrorBody{Error: code, Description: why})
}
