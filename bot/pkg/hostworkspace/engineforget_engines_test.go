//go:build linux && conformance

package hostworkspace

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/agenthome"
)

// TestEngines_ForgetLeavesNoWordOfASession has each real opencode hold two
// conversations in a workspace, removes one, and reads every file of the
// workspace for its words, git's objects unpacked: a version that begins to
// keep them somewhere else fails here (bot ADR 0113). It is `make
// test-acp-engines`'s, which installs the engines and names them.
func TestEngines_ForgetLeavesNoWordOfASession(t *testing.T) {
	engines := map[string]string{"1": os.Getenv("OPENCODE_1"), "2": os.Getenv("OPENCODE_2")}
	if engines["1"] == "" && engines["2"] == "" {
		t.Skip("OPENCODE_1 and OPENCODE_2 name opencode's programs; `make test-acp-engines` installs them")
	}
	for major, program := range engines {
		for _, inEngineFolder := range []bool{false, true} {
			t.Run(fmt.Sprintf("opencode %s, engine folder %v", major, inEngineFolder), func(t *testing.T) {
				require.FileExists(t, program, "both versions are installed")
				forgetWithEngine(t, program, inEngineFolder)
			})
		}
	}
}

const (
	goneWord  = "zqxgoneword"
	childWord = "zqxchildword"
	keptWord  = "zqxkeptword"
)

func forgetWithEngine(t *testing.T, program string, inEngineFolder bool) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	stub := &toolModel{}
	server := httptest.NewServer(stub)
	t.Cleanup(server.Close)

	helper, err := os.Executable()
	require.NoError(t, err)
	root := shortDir(t)
	p := newTestProvider(t, Config{
		StateDir: filepath.Join(root, "state"), Place: "p", RuntimeDir: filepath.Join(root, "run"),
		RunnersDir: filepath.Join(root, "runners"), Helper: helper,
		HelperArgs: []string{"sandbox-guest"}, RunnerArgs: []string{"workspace-runner"},
		Entrypoint: []string{"/bin/true"}, ReadOnly: []string{filepath.Dir(program)},
		Engines: map[string]Engine{openCodeHarness: {Entrypoint: []string{"/bin/true"}, Command: []string{program}}},
	})
	const name = "w"
	l := p.layout(name, false)
	for _, run := range []string{"gone", "kept"} {
		require.NoError(t, os.MkdirAll(filepath.Join(l.data, "tasks", run), 0o700))
	}
	config := fmt.Sprintf(`{"provider":{"stub":{"npm":"@ai-sdk/openai-compatible",
		"options":{"baseURL":%q,"apiKey":"k"},"models":{"m":{"name":"m"}}}},
		"model":"stub/m","small_model":"stub/m"}`, server.URL+"/v1")
	write(t, filepath.Join(l.data, ".home/.config/opencode/opencode.json"), config)
	require.NoError(t, os.MkdirAll(filepath.Join(l.data, ".home/.local/share/opencode"), 0o700))
	require.NoError(t, os.MkdirAll(l.engine, 0o700))

	acp := func(run, session, prompt string) string {
		return acpTurn(ctx, t, p, l, inEngineFolder, program, run, session, prompt)
	}
	gone := acp("gone", "", "PROMPT"+goneWord)
	kept := acp("kept", "", "PROMPT"+keptWord)
	require.True(t, stub.saw(childWord), "the engine started a session of the one removed")
	require.NoError(t, agenthome.KeepRunSession(l.data, "gone", gone))
	// The removal is measured over every kind of place the words are kept in.
	before := strings.Join(holding(t, goneWord, l.data, l.engine), "\n")
	require.Contains(t, before, "/snapshot/")
	require.Regexp(t, "/(tool-output|shell)/", before)
	require.Contains(t, before, "opencode.db")

	for _, word := range []string{goneWord, childWord, keptWord} {
		require.NotEmpty(t, holding(t, word, l.data, l.engine), "%s is kept before the removal", word)
	}

	recorded, err := p.QueueSessions(ctx, name, "a", []string{"gone"}, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"gone"}, recorded)
	// The task's own folder is ForgetRuns's to remove.
	require.NoError(t, p.ForgetRuns(ctx, name, []string{"gone"}, nil))
	require.NoError(t, p.ForgetQueued(ctx, name))

	assert.Empty(t, holding(t, goneWord, l.data, l.engine), "words of the removed session are left")
	assert.Empty(t, holding(t, childWord, l.data, l.engine), "words of the session it started are left")
	assert.NotEmpty(t, holding(t, keptWord, l.data, l.engine), "the other session is gone too")
	waiting, err := p.QueuedSessions()
	require.NoError(t, err)
	assert.Empty(t, waiting)

	acp("kept", kept, "go on")
}

// acpTurn runs one turn of opencode's in a sandbox that reaches the stand-in,
// over the protocol garam drives it by, in the run's folder. It goes on with
// session where one is given, and answers the session.
func acpTurn(ctx context.Context, t *testing.T, p *Provider, l layout, inEngineFolder bool, program, run, session, prompt string) string {
	t.Helper()
	const home = "/workspace/.home"
	s := sandboxSpec{
		hostname: "turn", home: home, hostNetwork: true,
		folders: []string{"--tmpfs", "/tmp", "--tmpfs", "/run"},
		binds:   []string{"--ro-bind", filepath.Dir(program), filepath.Dir(program), "--bind", l.data, "/workspace"},
		workdir: path.Join("/workspace/tasks", run), stage: []string{"run", "--workdir", path.Join("/workspace/tasks", run)},
		writable: []string{"/tmp", "/workspace"},
		env:      []map[string]string{{"OPENCODE_DISABLE_MODELS_FETCH": "1", "OPENCODE_DISABLE_AUTOUPDATE": "1"}},
		argv:     []string{"/bin/sh", "-c", `git rev-parse -q --git-dir >/dev/null 2>&1 || { git init -q && git -c user.name=a -c user.email=a@b commit -q --allow-empty -m s; }; exec "$0" acp`, program},
	}
	if inEngineFolder {
		s.binds = append(s.binds, "--bind", l.engine, home+"/.local/share/opencode")
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var stderr bytes.Buffer
	turnCtx, end := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = p.bubblewrap.once(turnCtx, s, streams{in: inR, out: outW, err: &stderr})
		_ = outW.Close()
	}()
	defer func() {
		_ = inW.Close()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
		}
		end()
		_ = outR.Close()
		<-done
	}()

	lines := bufio.NewScanner(outR)
	lines.Buffer(nil, 16<<20)
	send := func(message map[string]any) {
		message["jsonrpc"] = "2.0"
		raw, err := json.Marshal(message)
		require.NoError(t, err)
		_, err = inW.Write(append(raw, '\n'))
		require.NoError(t, err)
	}
	next := 0
	call := func(method string, params any) map[string]any {
		next++
		send(map[string]any{"id": next, "method": method, "params": params})
		for lines.Scan() {
			var message struct {
				ID     any            `json:"id"`
				Method string         `json:"method"`
				Result map[string]any `json:"result"`
				Error  any            `json:"error"`
				Params struct {
					Options []struct {
						Kind     string `json:"kind"`
						OptionID string `json:"optionId"`
					} `json:"options"`
				} `json:"params"`
			}
			if json.Unmarshal(lines.Bytes(), &message) != nil {
				continue
			}
			if message.Method == "session/request_permission" {
				for _, option := range message.Params.Options {
					if strings.HasPrefix(option.Kind, "allow") {
						send(map[string]any{"id": message.ID, "result": map[string]any{
							"outcome": map[string]any{"outcome": "selected", "optionId": option.OptionID},
						}})
						break
					}
				}
				continue
			}
			if message.Method == "" && message.ID == float64(next) {
				require.Nil(t, message.Error, "%s: %s", method, stderr.String())
				return message.Result
			}
		}
		t.Fatalf("%s: opencode ended: %v %s", method, lines.Err(), stderr.String())

		return nil
	}

	cwd := path.Join("/workspace/tasks", run)
	call("initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}})
	if session == "" {
		session, _ = call("session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})["sessionId"].(string)
		require.NotEmpty(t, session)
	} else {
		call("session/load", map[string]any{"sessionId": session, "cwd": cwd, "mcpServers": []any{}})
	}
	answer := call("session/prompt", map[string]any{
		"sessionId": session, "prompt": []any{map[string]any{"type": "text", "text": prompt}},
	})
	assert.Equal(t, "end_turn", answer["stopReason"])

	return session
}

// holding are the files under the folders that hold word, git's objects
// unpacked. The tasks' folders are the place's to remove and not opencode's.
func holding(t *testing.T, word string, folders ...string) []string {
	t.Helper()
	var found []string
	for _, folder := range folders {
		require.NoError(t, filepath.WalkDir(folder, func(at string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() && at == filepath.Join(folder, "tasks") {
				return fs.SkipDir
			}
			require.False(t, strings.HasSuffix(at, ".pack"), "%s is a pack, which this does not read", at)
			if !entry.Type().IsRegular() {
				return nil
			}
			raw, err := os.ReadFile(at)
			if err != nil {
				return err
			}
			if strings.Contains(filepath.ToSlash(at), "/objects/") {
				if z, err := zlib.NewReader(bytes.NewReader(raw)); err == nil {
					if raw, err = io.ReadAll(z); err != nil {
						return err
					}
				}
			}
			if bytes.Contains(raw, []byte(word)) {
				found = append(found, at)
			}

			return nil
		}))
	}

	return found
}

// toolModel stands in for a model of the OpenAI Chat Completions API that, for
// a prompt carrying a word, runs a command with a long output, writes a file,
// and for the one to remove starts a session of its own.
type toolModel struct {
	mu     sync.Mutex
	bodies []string
}

func (m *toolModel) saw(word string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, body := range m.bodies {
		if strings.Contains(body, word) {
			return true
		}
	}

	return false
}

func (m *toolModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	m.bodies = append(m.bodies, string(body))
	m.mu.Unlock()
	var asked struct {
		Messages []json.RawMessage `json:"messages"`
		Tools    []struct {
			Function struct {
				Name       string `json:"name"`
				Parameters struct {
					Properties map[string]any `json:"properties"`
					Required   []string       `json:"required"`
				} `json:"parameters"`
			} `json:"function"`
		} `json:"tools"`
	}
	_ = json.Unmarshal(body, &asked)
	word, results := "", 0
	for _, raw := range asked.Messages {
		var message struct {
			Role string `json:"role"`
		}
		_ = json.Unmarshal(raw, &message)
		if message.Role == "tool" {
			results++
		}
		for _, one := range []string{goneWord, childWord, keptWord} {
			if message.Role == "user" && word == "" && bytes.Contains(raw, []byte("PROMPT"+one)) {
				word = one
			}
		}
	}
	tools := map[string]map[string]any{}
	required := map[string][]string{}
	for _, tool := range asked.Tools {
		tools[tool.Function.Name] = tool.Function.Parameters.Properties
		required[tool.Function.Name] = tool.Function.Parameters.Required
	}
	first := func(names ...string) string {
		for _, name := range names {
			if _, ok := tools[name]; ok {
				return name
			}
		}

		return ""
	}

	delta, why := map[string]any{"role": "assistant", "content": "REPLY" + word}, "stop"
	call := func(name string, arguments map[string]string) {
		raw, _ := json.Marshal(arguments)
		delta, why = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{
			"index": 0, "id": fmt.Sprintf("c%d%s", results, word), "type": "function",
			"function": map[string]any{"name": name, "arguments": string(raw)},
		}}}, "tool_calls"
	}
	shell, write, task := first("bash", "shell"), first("write"), first("task", "subagent")
	switch {
	case word != "" && results == 0 && shell != "":
		call(shell, map[string]string{
			"command":     fmt.Sprintf("for i in $(seq 1 6000); do echo TOOL%s-$i; done", word),
			"description": "DESC" + word,
		})
	case word != "" && results == 1 && write != "":
		key := "path"
		if _, ok := tools[write]["filePath"]; ok {
			key = "filePath"
		}
		call(write, map[string]string{key: "note-" + word + ".txt", "content": "FILE" + word + "\n"})
	case word == goneWord && results == 2 && task != "":
		arguments := map[string]string{}
		for _, parameter := range required[task] {
			switch parameter {
			case "prompt":
				arguments[parameter] = "PROMPT" + childWord
			case "description":
				arguments[parameter] = "DESC" + childWord
			default:
				arguments[parameter] = "general"
			}
		}
		call(task, arguments)
	}

	w.Header().Set("Content-Type", "text/event-stream")
	for _, choice := range []map[string]any{
		{"index": 0, "delta": delta},
		{"index": 0, "delta": map[string]any{}, "finish_reason": why},
	} {
		raw, _ := json.Marshal(map[string]any{
			"id": "x", "object": "chat.completion.chunk", "created": 0, "model": "m", "choices": []any{choice},
			"usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}
