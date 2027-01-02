//go:build conformance

package acpadapter_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/engineprograms"
	"github.com/garamsh/garam/bot/internal/acpadapter"
	"github.com/garamsh/garam/bot/internal/enginetest"
)

// TestEngines_AFetchedCodexRunsATool runs one turn on the files of Codex's engine as the daemon
// fetches them, named as a sandbox names them, against a made-up model that asks for one command, and
// holds that the command ran. ACP_ENGINES_FETCHED names the folder a daemon installed them in.
func TestEngines_AFetchedCodexRunsATool(t *testing.T) {
	folder := os.Getenv("ACP_ENGINES_FETCHED")
	if folder == "" {
		t.Skip("ACP_ENGINES_FETCHED names the folder of a fetched Codex")
	}
	enginetest.Home(t)
	t.Setenv(engineprograms.CodexVariable, filepath.Join(folder, "codex"))
	t.Setenv(engineprograms.CodexACPRunnerVariable, filepath.Join(folder, "node"))
	t.Setenv(engineprograms.CodexACPScriptVariable, filepath.Join(folder, "codex-acp.mjs"))
	// As in a Bot's sandbox, where Codex makes none of its own.
	t.Setenv("GARAM_BOT_FENCED", "1")
	provider := &commandProvider{}
	server := httptest.NewServer(provider)
	t.Cleanup(server.Close)
	files := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(files, "model-key"), []byte("model-key"), 0o600))
	adapter := httptest.NewServer(acpadapter.New(acpadapter.Config{
		Profile: acpadapter.Profiles["codex"], Version: "9.9.9", StateDir: t.TempDir(),
		Token: func() ([]byte, error) { return []byte("adapter-token"), nil },
	}))
	t.Cleanup(adapter.Close)
	r := &rig{t: t, url: adapter.URL, token: "adapter-token"}
	r.start("s", v1alpha1.SessionSpec{
		Bot: v1alpha1.Bot{Name: "bot"},
		// A model whose tools Codex runs in the program beside it, as most of its models' are.
		Model:      v1alpha1.Model{BaseURL: server.URL, KeyFile: filepath.Join(files, "model-key"), Name: "gpt-6-sol"},
		WorkingDir: t.TempDir(),
	})

	events := r.run("s", "command", "Run the command.")
	assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome, "events %+v", events)
	assert.Contains(t, provider.result(), "ran-42", "the model was not given the command's output")
}

// commandProvider is the Responses API of a model that asks once for a command and then says it is
// done.
type commandProvider struct {
	mu    sync.Mutex
	asked bool
	given string // the request that carried the command's result
}

func (p *commandProvider) result() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.given
}

func (p *commandProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if !strings.HasSuffix(r.URL.Path, "/responses") {
		http.NotFound(w, r)
		return
	}
	p.mu.Lock()
	first := !p.asked
	p.asked = true
	if strings.Contains(string(body), `"custom_tool_call_output"`) {
		p.given = string(body)
	}
	p.mu.Unlock()
	item := `{"type":"message","id":"msg_1","role":"assistant","status":"completed",` +
		`"content":[{"type":"output_text","text":"done","annotations":[]}]}`
	if first {
		// The product is in no request unless a shell worked it out.
		item = `{"type":"custom_tool_call","id":"ctc_1","status":"completed","call_id":"call_1","name":"exec",` +
			`"input":"const r = await tools.exec_command({cmd: \"echo ran-$((6*7))\"}); text(r.output);"}`
	}
	stream(w, [][2]string{
		{"response.created", `{"type":"response.created","response":{"id":"resp_1"}}`},
		{"response.output_item.done", `{"type":"response.output_item.done","output_index":0,"item":` + item + `}`},
		{"response.completed", `{"type":"response.completed","response":{"id":"resp_1","usage":{"input_tokens":1,` +
			`"input_tokens_details":{"cached_tokens":0},"output_tokens":1,"output_tokens_details":{"reasoning_tokens":0},"total_tokens":2}}}`},
	})
}
