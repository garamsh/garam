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

func TestReferenceGaram(t *testing.T) {
	conformance.RunGaram(t, conformance.GaramSubject{Start: startGaram})
}

// startGaram serves a reference garam place, each entry's surface on a Unix socket of its own.
func startGaram(t *testing.T, answer func(conformance.GaramCall) conformance.GaramAnswer) *conformance.GaramPlace {
	g := &toolproxyfake.Garam{Answer: func(c toolproxyfake.GaramCall) toolproxyfake.GaramAnswer {
		a := answer(conformance.GaramCall{Bot: garamBotOf(c.Bot), Entry: c.Entry, Name: c.Name, Arguments: c.Arguments})
		return toolproxyfake.GaramAnswer{Text: a.Text, IsError: a.IsError}
	}}
	// A socket's path is short, as a Unix socket's must be.
	dir, err := os.MkdirTemp("", "garam")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sockets := map[string]string{}
	return &conformance.GaramPlace{
		Issue: func(bot conformance.GaramBot, entry string) (string, int64, error) {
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
		SetBot:    func(b conformance.GaramBot) { g.SetBot(fakeBotOf(b)) },
		RemoveBot: g.RemoveBot,
	}
}

func fakeBotOf(b conformance.GaramBot) toolproxyfake.GaramBot {
	out := toolproxyfake.GaramBot{Namespace: b.Namespace, Name: b.Name, UID: b.UID, Entries: map[string][]toolproxyfake.GaramTool{}}
	for entry, list := range b.Entries {
		var tools []toolproxyfake.GaramTool
		for _, tool := range list {
			tools = append(tools, toolproxyfake.GaramTool{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema})
		}
		out.Entries[entry] = tools
	}
	return out
}

func garamBotOf(b toolproxyfake.GaramBot) conformance.GaramBot {
	return conformance.GaramBot{Namespace: b.Namespace, Name: b.Name, UID: b.UID}
}
