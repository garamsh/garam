package loginrun

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/garamsh/garam/bot/internal/daemon"
)

// The requests a Console sign-in sends Claude Code, by the ids it answers them with.
const (
	consoleAsk  = "sign-in"
	consoleCode = "code"
)

// consoleArgs start a session that is sent no message, and so asks no model.
var consoleArgs = []string{
	"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
	"--strict-mcp-config", "--tools", "", "--no-session-persistence",
}

// consoleTalk is the sign-in to a Claude Console account that makes no API key. `claude auth login --console`
// (2.1.358) makes one, a key without an end that every Bot on the account could read, and only its /login and
// this control request, which is what its Agent SDK sends, offer the other. The request is in no
// documentation, so a Claude Code that does not say that it signs in that way is refused, and no key is made.
//
// It is the engine's output: it hands run the address, and what the engine answers of the code.
type consoleTalk struct {
	run *engineSignIn
	to  io.WriteCloser

	mu      sync.Mutex
	pending []byte
}

// begin asks for the sign-in.
func (t *consoleTalk) begin() error {
	if err := t.send("begin", map[string]any{"subtype": "initialize"}); err != nil {
		return err
	}

	return t.send(consoleAsk, map[string]any{"subtype": "claude_authenticate", "loginWithClaudeAi": false, "consoleProfile": true})
}

func (t *consoleTalk) send(id string, request map[string]any) error {
	return json.NewEncoder(t.to).Encode(map[string]any{"type": "control_request", "request_id": id, "request": request})
}

// code hands the engine what the person pasted: the code and, after a #, the state of the address.
func (t *consoleTalk) code(pasted string) error {
	code, state, whole := strings.Cut(strings.TrimSpace(pasted), "#")
	if !whole || code == "" || state == "" {
		t.run.refuse(daemon.ErrCodeRefused)
		return nil
	}

	return t.send(consoleCode, map[string]any{"subtype": "claude_oauth_callback", "authorizationCode": code, "state": state})
}

func (t *consoleTalk) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending = append(t.pending, p...)
	for {
		line, rest, ok := bytes.Cut(t.pending, []byte("\n"))
		if !ok {
			break
		}
		t.pending = rest
		t.answered(line)
	}
	if len(t.pending) > maxAnswer {
		t.pending = nil
	}

	return len(p), nil
}

func (t *consoleTalk) answered(line []byte) {
	var said struct {
		Type     string
		Response struct {
			Subtype   string
			RequestID string `json:"request_id"`
			Error     string
			Response  struct {
				ManualURL      string `json:"manualUrl"`
				ConsoleProfile bool   `json:"consoleProfile"`
			}
		}
	}
	if json.Unmarshal(line, &said) != nil || said.Type != "control_response" {
		return
	}
	r, took := said.Response, said.Response.Subtype == "success"
	switch r.RequestID {
	case consoleAsk:
		if !took || !r.Response.ConsoleProfile {
			t.run.refuse(fmt.Errorf("%w: it signs in to no Console account without an API key", daemon.ErrLoginUnsupported))
			return
		}
		_, _ = io.WriteString(t.run, r.Response.ManualURL+"\n")
	case consoleCode:
		switch {
		case took:
			// The end of its input ends the session.
			_ = t.to.Close()
		case codeAgain.MatchString(r.Error):
			t.run.refuse(daemon.ErrCodeRefused)
		default:
			t.run.refuse(errNotCompleted)
		}
	}
}
