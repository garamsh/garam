package toolproxy_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// suiteSink is a Sink over the bots interface 8's controller-mode suite holds, whose client is the suite's.
type suiteSink struct {
	answer func(conformance.ControllerCall) conformance.ControllerAnswer

	mu   sync.Mutex
	bots map[string]conformance.ControllerBot
}

func (s *suiteSink) entry(bot toolproxy.Bot, tool string) (conformance.ControllerBot, []conformance.ControllerTool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, ok := s.bots[bot.UID]
	if !ok || held.Namespace != bot.Namespace || held.Name != bot.Name {
		return conformance.ControllerBot{}, nil, toolproxy.ErrUnknown
	}
	list, ok := held.Entries[tool]
	if !ok {
		return conformance.ControllerBot{}, nil, toolproxy.ErrUnknown
	}
	return held, list, nil
}

func (s *suiteSink) ControllerTools(_ context.Context, bot toolproxy.Bot, tool string) ([]daemon.Tool, error) {
	_, list, err := s.entry(bot, tool)
	if err != nil {
		return nil, err
	}
	out := []daemon.Tool{}
	for _, t := range list {
		out = append(out, daemon.Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
	}
	return out, nil
}

func (s *suiteSink) CallControllerTool(_ context.Context, bot toolproxy.Bot, tool, name string, arguments json.RawMessage) (daemon.ToolAnswer, error) {
	held, list, err := s.entry(bot, tool)
	if err != nil {
		return daemon.ToolAnswer{}, err
	}
	found := false
	for _, t := range list {
		found = found || t.Name == name
	}
	if !found {
		return daemon.ToolAnswer{}, toolproxy.ErrUnknownTool
	}
	a := s.answer(conformance.ControllerCall{Bot: held, Entry: tool, Name: name, Arguments: arguments})
	text, err := json.Marshal(map[string]string{"type": "text", "text": a.Text})
	return daemon.ToolAnswer{Content: []json.RawMessage{text}, IsError: a.IsError}, err
}

// TestController_PassesInterface8sControllerSuite runs interface 8's controller-mode suite against Controller, each entry's
// surface served by Socket on a Unix socket of its own.
func TestController_PassesInterface8sControllerSuite(t *testing.T) {
	conformance.RunController(t, conformance.ControllerSubject{Start: func(t *testing.T, answer func(conformance.ControllerCall) conformance.ControllerAnswer) *conformance.ControllerPlace {
		sink := &suiteSink{answer: answer, bots: map[string]conformance.ControllerBot{}}
		mode, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: sink, SigningKey: newKey(t)})
		require.NoError(t, err)
		// A Unix socket's path is short, so the sockets are under a short folder of their own.
		dir, err := os.MkdirTemp("", "controller")
		require.NoError(t, err)
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		sockets := map[string]string{}
		return &conformance.ControllerPlace{
			Issue: func(bot conformance.ControllerBot, entry string) (string, int64, error) {
				token, life, err := mode.Issue(t.Context(), toolproxy.Bot{Namespace: bot.Namespace, Name: bot.Name, UID: bot.UID}, entry)
				return token, int64(life / time.Second), err
			},
			Socket: func(entry string) string {
				if path, ok := sockets[entry]; ok {
					return path
				}
				path := filepath.Join(dir, entry+".sock")
				listener, err := net.Listen("unix", path)
				require.NoError(t, err)
				server := &http.Server{Handler: mode.Socket(entry), ReadHeaderTimeout: time.Second}
				go func() { _ = server.Serve(listener) }()
				t.Cleanup(func() { _ = server.Close() })
				sockets[entry] = path
				return path
			},
			SetBot: func(b conformance.ControllerBot) {
				sink.mu.Lock()
				defer sink.mu.Unlock()
				sink.bots[b.UID] = b
			},
			RemoveBot: func(uid string) {
				sink.mu.Lock()
				defer sink.mu.Unlock()
				delete(sink.bots, uid)
			},
		}
	}})
}
