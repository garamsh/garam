// Package llmfake stands in for the LLM listener of a place's egress gateway, which a workspace's
// harness sends its model requests to (MODEL-1): it takes a request whose credential is a placeholder
// it bound to a workspace, records the request with that workspace, and answers it as a model would.
// The real gateway puts the route's own key in place of the placeholder and sends the request on; the
// stand-in sends nothing on. A request with any other credential is refused and counted.
package llmfake

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
)

// MessagesPath is the path, below a base URL, of the Messages request the listener answers.
const MessagesPath = "/v1/messages"

// Request is one model request the listener took.
type Request struct {
	// Workspace is the workspace whose placeholder the request carried.
	Workspace string
	// Path is the request's path.
	Path string
}

// Listener is the stand-in. Its zero value binds no placeholder and refuses every request.
type Listener struct {
	mu       sync.Mutex
	bound    map[string]string
	requests []Request
	refused  int
}

// Bind draws a placeholder for workspace, which a request carries as its key, and answers it. A
// workspace bound again gets another, and its earlier one stays bound.
func (l *Listener) Bind(workspace string) string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw) // crypto/rand.Read does not fail (Go 1.24).
	placeholder := "garam-placeholder-" + hex.EncodeToString(raw)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.bound == nil {
		l.bound = map[string]string{}
	}
	l.bound[placeholder] = workspace
	return placeholder
}

// Requests answers the requests taken, in order.
func (l *Listener) Requests() []Request {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Request(nil), l.requests...)
}

// Refused answers how many requests carried no placeholder the listener bound.
func (l *Listener) Refused() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.refused
}

// ServeHTTP takes a POST to a path ending in MessagesPath whose key is a bound placeholder, given as
// its bearer token or as x-api-key, as a harness gives either, and answers one message.
func (l *Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("X-Api-Key")
	if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		key = bearer
	}
	l.mu.Lock()
	workspace, ok := l.bound[strings.TrimSpace(key)]
	if !ok {
		l.refused++
	}
	l.mu.Unlock()
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_error", "the key is no placeholder this listener binds")
		return
	}
	if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, MessagesPath) {
		writeError(w, http.StatusNotFound, "not_found_error", "this listener answers a Messages request alone")
		return
	}
	l.mu.Lock()
	l.requests = append(l.requests, Request{Workspace: workspace, Path: r.URL.Path})
	l.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"id":"msg_llmfake","type":"message","role":"assistant","model":"llmfake",` +
		`"content":[{"type":"text","text":"ready"}],"stop_reason":"end_turn","stop_sequence":null,` +
		`"usage":{"input_tokens":1,"output_tokens":1}}`))
}

func writeError(w http.ResponseWriter, status int, kind, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"type":"error","error":{"type":"` + kind + `","message":"` + message + `"}}`))
}
