package toolproxyfake_test

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1/toolproxyfake"
)

func TestReferenceController(t *testing.T) {
	conformance.RunController(t, conformance.ControllerSubject{Start: startController})
}

// startController serves a reference controller-mode place, each entry's surface on a Unix socket of its own.
func startController(t *testing.T, answer func(conformance.ControllerCall) conformance.ControllerAnswer) *conformance.ControllerPlace {
	g := &toolproxyfake.Controller{Answer: func(c toolproxyfake.ControllerCall) toolproxyfake.ControllerAnswer {
		a := answer(conformance.ControllerCall{Bot: controllerBotOf(c.Bot), Entry: c.Entry, Name: c.Name, Arguments: c.Arguments})
		return toolproxyfake.ControllerAnswer{Text: a.Text, IsError: a.IsError}
	}}
	// A socket's path is short, as a Unix socket's must be.
	dir, err := os.MkdirTemp("", "controller")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sockets := map[string]string{}
	return &conformance.ControllerPlace{
		Issue: func(bot conformance.ControllerBot, entry string) (string, int64, error) {
			return g.Issue(fakeBotOf(bot), entry)
		},
		Socket: func(entry string) string {
			if path, ok := sockets[entry]; ok {
				return path
			}
			path := filepath.Join(dir, entry+".sock")
			listener, err := net.Listen("unix", path)
			require.NoError(t, err)
			server := &http.Server{Handler: g.Socket(entry), ReadHeaderTimeout: time.Second}
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(func() { _ = server.Close() })
			sockets[entry] = path
			return path
		},
		SetBot:    func(b conformance.ControllerBot) { g.SetBot(fakeBotOf(b)) },
		RemoveBot: g.RemoveBot,
	}
}

func fakeBotOf(b conformance.ControllerBot) toolproxyfake.ControllerBot {
	out := toolproxyfake.ControllerBot{Namespace: b.Namespace, Name: b.Name, UID: b.UID, Entries: map[string][]toolproxyfake.ControllerTool{}}
	for entry, list := range b.Entries {
		var tools []toolproxyfake.ControllerTool
		for _, tool := range list {
			tools = append(tools, toolproxyfake.ControllerTool{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema})
		}
		out.Entries[entry] = tools
	}
	return out
}

func controllerBotOf(b toolproxyfake.ControllerBot) conformance.ControllerBot {
	return conformance.ControllerBot{Namespace: b.Namespace, Name: b.Name, UID: b.UID}
}
