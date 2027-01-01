//go:build linux && conformance

package hostworkspace

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/engineprograms"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

// TestEngines_ForgetLeavesNoWordOfASession has each real opencode hold three
// runs in a workspace, one of them stopped in its command, removes two, and reads every file of the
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
				forgetWithEngine(t, program, program, inEngineFolder, major != "1")
			})
		}
		t.Run(fmt.Sprintf("opencode %s in the home alone", major), func(t *testing.T) {
			require.FileExists(t, program, "both versions are installed")
			forgetWithEngine(t, program, "", false, major != "1")
		})
	}
}

// opencode 1's database, removed with opencode 2 as after an update, and a
// session forked from the removed one, which holds a copy of its words: neither
// may be answered as removed while a word is left.
func TestEngines_ForgetAnswersNoRemovalWhileAWordIsLeft(t *testing.T) {
	first, second := os.Getenv("OPENCODE_1"), os.Getenv("OPENCODE_2")
	if first == "" || second == "" {
		t.Skip("OPENCODE_1 and OPENCODE_2 name opencode's programs; `make test-acp-engines` installs them")
	}
	for name, c := range map[string]struct {
		program, removeWith string
		fork, nowhere       bool
	}{
		"1 removed by 2": {program: first, removeWith: second},
		"a fork of 1":    {program: first, removeWith: first, fork: true},
		"a fork of 2":    {program: second, removeWith: second, fork: true},
		// Another database may have it, or a removal before the record of it.
		"a session no database holds": {program: first, removeWith: first, nowhere: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
			defer cancel()
			server := httptest.NewServer(&toolModel{})
			t.Cleanup(server.Close)
			p, l := engineStore(t, c.program, server.URL, c.removeWith)
			session := acpTurn(ctx, t, p, l, false, c.program, "gone", "", "PROMPT"+goneWord, nil)
			if c.fork {
				forked := acpTurn(ctx, t, p, l, false, c.program, "gone", "fork:"+session, "go on", nil)
				require.NotEqual(t, session, forked)
			}
			require.NoError(t, agenthome.KeepRunSession(l.data, "gone", session))
			if c.nowhere {
				require.NoError(t, agenthome.KeepRunSession(l.data, "gone", "ses_nowhere"))
			}
			_, err := p.QueueSessions(ctx, "w", "a", []string{"gone"}, nil)
			require.NoError(t, err)

			err = p.ForgetQueued(ctx, "w")

			left := holding(t, goneWord, l.data, l.engine)
			t.Logf("answered %v with %d files holding the word", err, len(left))
			if err == nil {
				assert.Empty(t, left, "answered as removed")
			}
			if c.fork {
				assert.NotEmpty(t, left, "the fork holds a copy")
				assert.Error(t, err)
			}
			if c.nowhere {
				assert.ErrorIs(t, err, errUnfound)
			}
		})
	}
}

const (
	goneWord  = "zqxgoneword"
	childWord = "zqxchildword"
	keptWord  = "zqxkeptword"
	cutWord   = "zqxcutword"
)

// forgetWithEngine removes with remover what program kept, and where remover is
// empty with a copy of program that is on the PC in the home alone.
func forgetWithEngine(t *testing.T, program, remover string, inEngineFolder, background bool) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	// opencode 2 runs a subagent behind the session that started it, so one can
	// still run its command when that turn ends.
	stub := &toolModel{background: background}
	server := httptest.NewServer(stub)
	t.Cleanup(server.Close)

	p, l := engineStore(t, program, server.URL, remover)
	const name = "w"
	acp := func(run, session, prompt string) string {
		return acpTurn(ctx, t, p, l, inEngineFolder, program, run, session, prompt, nil)
	}
	gone := acp("gone", "", "PROMPT"+goneWord)
	kept := acp("kept", "", "PROMPT"+keptWord)
	require.True(t, stub.saw(childWord), "the engine started a session of the one removed")
	// A run stopped while its command still runs.
	cut := acpTurn(ctx, t, p, l, inEngineFolder, program, "cut", "", "PROMPT"+cutWord, func() bool {
		return len(holding(t, printed(cutWord), l.data, l.engine)) > 0
	})
	require.NoError(t, agenthome.KeepRunSession(l.data, "cut", cut))
	require.NoError(t, agenthome.KeepRunSession(l.data, "gone", gone))
	// The removal is measured over every kind of place the words are kept in.
	before := strings.Join(holding(t, goneWord, l.data, l.engine), "\n")
	require.Contains(t, before, "/snapshot/")
	require.Regexp(t, "/(tool-output|shell)/", before)
	require.Contains(t, before, "opencode.db")
	for _, word := range []string{goneWord, keptWord} {
		require.NotEmpty(t, holding(t, printed(word), l.data, l.engine), "the command of %s ran", word)
	}
	if background {
		require.NotEmpty(t, holding(t, printed(childWord), l.data, l.engine), "the subagent's command ran")
	}

	for _, word := range []string{goneWord, childWord, keptWord, cutWord} {
		require.NotEmpty(t, holding(t, word, l.data, l.engine), "%s is kept before the removal", word)
	}

	recorded, err := p.QueueSessions(ctx, name, "a", []string{"gone", "cut"}, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"gone", "cut"}, recorded)
	// The task's own folder is ForgetRuns's to remove.
	require.NoError(t, p.ForgetRuns(ctx, name, []string{"gone", "cut"}, nil))
	require.NoError(t, p.ForgetQueued(ctx, name))

	assert.Empty(t, holding(t, goneWord, l.data, l.engine), "words of the removed session are left")
	assert.Empty(t, holding(t, childWord, l.data, l.engine), "words of the session it started are left")
	assert.Empty(t, holding(t, cutWord, l.data, l.engine), "words of the run stopped in its command are left")
	assert.NotEmpty(t, holding(t, printed(keptWord), l.data, l.engine), "the other session's output is gone")
	assert.NotEmpty(t, holding(t, keptWord, l.data, l.engine), "the other session is gone too")
	waiting, err := p.QueuedSessions()
	require.NoError(t, err)
	assert.Empty(t, waiting)

	acp("kept", kept, "go on")
}

// engineStore is a workspace w where program runs against the stand-in at url,
// and whose removals are done by remover, or, where it is empty, by the copy of
// program that is the person's own.
func engineStore(t *testing.T, program, url, remover string) (*Provider, layout) {
	t.Helper()
	helper, err := os.Executable()
	require.NoError(t, err)
	root := shortDir(t)
	shown, removing := remover, []string{remover}
	if remover == "" {
		shown, removing = program, nil
	}
	p := newTestProvider(t, Config{
		StateDir: filepath.Join(root, "state"), Place: "p", RuntimeDir: filepath.Join(root, "run"),
		RunnersDir: filepath.Join(root, "runners"), Helper: helper,
		HelperArgs: []string{"sandbox-guest"}, RunnerArgs: []string{"workspace-runner"},
		Entrypoint: []string{"/bin/true"}, ReadOnly: []string{filepath.Dir(shown)},
		Engines: map[string]Engine{openCodeHarness: {Entrypoint: []string{"/bin/true"}, Command: removing}},
	})
	if remover == "" {
		own := filepath.Join(root, "home", engineprograms.OpencodeInstalled)
		raw, err := os.ReadFile(program)
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(filepath.Dir(own), 0o700))
		require.NoError(t, os.WriteFile(own, raw, 0o700))
		p.cfg.OpencodeCommand, p.commandPath = own, t.TempDir()
	}
	l := p.layout("w", false)
	for _, run := range []string{"gone", "kept", "cut"} {
		require.NoError(t, os.MkdirAll(filepath.Join(l.data, "tasks", run), 0o700))
	}
	config := fmt.Sprintf(`{"provider":{"stub":{"npm":"@ai-sdk/openai-compatible",
		"options":{"baseURL":%q,"apiKey":"k"},"models":{"m":{"name":"m"}}}},
		"model":"stub/m","small_model":"stub/m"}`, url+"/v1")
	write(t, filepath.Join(l.data, ".home/.config/opencode/opencode.json"), config)
	require.NoError(t, os.MkdirAll(filepath.Join(l.data, ".home/.local/share/opencode"), 0o700))
	require.NoError(t, os.MkdirAll(l.engine, 0o700))

	return p, l
}

// acpTurn runs one turn of opencode's in a sandbox that reaches the stand-in,
// over the protocol garam drives it by, in the run's folder. It goes on with
// session where one is given, and answers the session.
func acpTurn(ctx context.Context, t *testing.T, p *Provider, l layout, inEngineFolder bool, program, run, session, prompt string, until func() bool) string {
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
		assert.NoError(t, err)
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
	} else if from, ok := strings.CutPrefix(session, "fork:"); ok {
		session, _ = call("session/fork", map[string]any{"sessionId": from, "cwd": cwd, "mcpServers": []any{}})["sessionId"].(string)
		require.NotEmpty(t, session)
	} else {
		call("session/load", map[string]any{"sessionId": session, "cwd": cwd, "mcpServers": []any{}})
	}
	asked := map[string]any{
		"sessionId": session, "prompt": []any{map[string]any{"type": "text", "text": prompt}},
	}
	if until != nil {
		// The turn is stopped once until says so, its command still running.
		send(map[string]any{"id": next + 1, "method": "session/prompt", "params": asked})
		go func() {
			for lines.Scan() {
				var message struct {
					ID     any    `json:"id"`
					Method string `json:"method"`
					Params struct {
						Options []struct {
							Kind     string `json:"kind"`
							OptionID string `json:"optionId"`
						} `json:"options"`
					} `json:"params"`
				}
				if json.Unmarshal(lines.Bytes(), &message) == nil && message.Method == "session/request_permission" {
					for _, option := range message.Params.Options {
						if strings.HasPrefix(option.Kind, "allow") {
							send(map[string]any{"id": message.ID, "result": map[string]any{
								"outcome": map[string]any{"outcome": "selected", "optionId": option.OptionID},
							}})
							break
						}
					}
				}
			}
		}()
		require.Eventually(t, until, time.Minute, 200*time.Millisecond, "the command ran")
		end()

		return session
	}
	answer := call("session/prompt", asked)
	assert.Equal(t, "end_turn", answer["stopReason"])
	// opencode 1 writes a command's output behind its answer, and an engine
	// ended at once can leave no file.
	for _, word := range []string{goneWord, childWord, keptWord} {
		if strings.Contains(prompt, word) || word == childWord && strings.Contains(prompt, goneWord) {
			require.Eventually(t, func() bool {
				return len(holding(t, printed(word), l.data, l.engine)) > 0
			}, time.Minute, 200*time.Millisecond, "the output of %s is written", word)
		}
	}

	return session
}

// printed is the first line of the command's output, which the command does not
// hold. opencode 1 may save only the beginning of a long output.
func printed(word string) string { return "TOOL" + word + "-1\n" }

// unpacked is every object of a git pack, read in a repository of its own:
// the engine's names folders that are only in its sandbox.
func unpacked(t *testing.T, pack []byte) []byte {
	t.Helper()
	repository := t.TempDir()
	git := func(args ...string) []byte {
		out, err := exec.Command("git", append([]string{"--git-dir", repository}, args...)...).Output()
		require.NoError(t, err, "git %v", args)

		return out
	}
	git("init", "-q", "--bare")
	at := filepath.Join(repository, "objects", "pack", "pack-read.pack")
	require.NoError(t, os.WriteFile(at, pack, 0o600))
	git("index-pack", at)

	return git("cat-file", "--batch-all-objects", "--batch")
}

// holding are the files under the folders that hold word, git's objects
// unpacked. The tasks' folders are the place's to remove and not opencode's.
func holding(t *testing.T, word string, folders ...string) []string {
	t.Helper()
	var found []string
	for _, folder := range folders {
		require.NoError(t, filepath.WalkDir(folder, func(at string, entry fs.DirEntry, err error) error {
			// What a running engine removes meanwhile holds no word.
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if entry.IsDir() && at == filepath.Join(folder, "tasks") {
				return fs.SkipDir
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			raw, err := os.ReadFile(at)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if strings.HasSuffix(at, ".pack") {
				raw = unpacked(t, raw)
			} else if strings.Contains(filepath.ToSlash(at), "/objects/") {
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
	background bool
	mu         sync.Mutex
	bodies     []string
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
		for _, one := range []string{goneWord, childWord, keptWord, cutWord} {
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
		command := fmt.Sprintf("for i in $(seq 1 6000); do echo TOOL%s-$i; done", word)
		if word == cutWord || word == childWord && m.background {
			command += "; sleep 300"
		}
		call(shell, map[string]string{
			"command":     command,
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

	// The turn that started the subagent ends while its command runs.
	if m.background && word == goneWord && results == 3 {
		time.Sleep(5 * time.Second)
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
