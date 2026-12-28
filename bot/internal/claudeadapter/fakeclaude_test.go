package claudeadapter_test

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/internal/claudeadapter/claudetest"
)

// fakeEnv makes the test binary act as the Claude Code executable: the adapter runs it as the
// harness and reads the stream-json it prints, which is the part of Claude Code the adapter
// depends on. What the real harness does is `make test-claude-code`'s to show.
const message = `{"messages":[{"role":"user","content":"hello"}]}`

const fakeEnv = "CLAUDEADAPTER_FAKE_CLAUDE"

// oldReleaseEnv makes the fake a release whose help names no suggestion flag.
const oldReleaseEnv = "CLAUDEADAPTER_FAKE_CLAUDE_OLD"

// backgroundRuns is how long askBackground's command runs.
const backgroundRuns = time.Second

// The prompts the fake harness acts on. Any other prompt it echoes.
const (
	askEnv       = "ask: environment"
	askGateway   = "ask: gateway"
	askTool      = "ask: tool"
	askToolPath  = "ask: tool path"
	askProbe     = "ask: probe " // followed by the address of a server that must never be reached
	askRedirect  = "ask: redirect"
	askToolCalls = "ask: tool calls"
	askFail      = "ask: fail"
	// askRefusedKey fails as the harness does where the provider refuses the credential.
	askRefusedKey = "ask: refused key"
	askCrash      = "ask: crash"
	askUnread     = "ask: unread line"
	askUnreadEnd  = "ask: unread end"
	askSaid       = "ask: what was said"
	askCredit     = "ask: credit"
	askTooLong    = "ask: too long" // fails where the conversation is resumed
	// askTooLongHold fails as askTooLong does, then holds in the conversation started anew.
	askTooLongHold = "ask: too long, then hold"
	askOutgrow     = "ask: outgrow" // calls a tool, then fails as askTooLong does
	askLeaves      = "ask: leaves " // puts a command in the background, its pid in the file named, and answers
	askChild       = "ask: child"   // starts a command in a session of its own that writes on, and holds
	// Those that fail where the conversation is resumed, as what follows says.
	askLimit         = "ask: limit"
	askMalformed     = "ask: malformed "
	askTooLongCredit = "ask: too long, then credit"
	askMute          = "ask: mute"
	askMuteOnce      = "ask: mute once"
	askKilled        = "ask: killed"
	askKilledOnce    = "ask: killed once"
	askNotice        = "ask: notice " // fails with what follows
	askToolMute      = "ask: tool, then mute"
	askUnreadMute    = "ask: unread line, then mute"
	// askHold starts a process that keeps nothing of the run but its output, and holds.
	askHold = "ask: hold the output"
	// askTwoLines has the fake suggest two lines, and askSuggestHeld has it stay after its suggestion.
	askTwoLines    = "ask: suggest two lines"
	askSuggestHeld = "ask: stay after suggesting"
	// askUnseen has the fake suggest what holds a character nobody sees, and askBackground has it
	// answer, leave a command running for backgroundRuns, and answer again when the command ends.
	askUnseen     = "ask: suggest what cannot be seen"
	askBackground = "ask: leave a command running"
)

// harnessSeen is what the fake harness reports of its run for askEnv.
type harnessSeen struct {
	Args []string `json:"args"`
	Dir  string   `json:"dir"`
	Env  []string `json:"env"`
	MCP  string   `json:"mcp"`
}

func fakeClaude(args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) > 1 && args[0] == "project" && args[1] == "purge" {
		folder := transcripts(args[len(args)-1])
		if _, err := os.Stat(folder); err != nil {
			fmt.Fprintln(errOut, "No Claude Code project data found for "+args[len(args)-1])
			return 1
		}
		_ = os.RemoveAll(folder)
		return 0
	}
	if len(args) == 1 && args[0] == "--help" {
		help := "Usage: claude\n"
		if os.Getenv(oldReleaseEnv) == "" {
			help += "  --prompt-suggestions [value]  Turn on prompt suggestions\n"
		}
		fmt.Fprint(out, help)
		return 0
	}
	raw, _ := io.ReadAll(in)
	prompt := string(raw)
	base := os.Getenv("ANTHROPIC_BASE_URL")
	say := func(text string) {
		emit(out, map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}})
	}
	notice := func(text string) int {
		emit(out, map[string]any{"type": "assistant", "message": map[string]any{"model": "<synthetic>", "content": []any{map[string]any{"type": "text", "text": text}}}})
		emit(out, map[string]any{"type": "result", "subtype": "success", "is_error": true, "result": text})
		return 1
	}
	// The transcript of the conversation, as Claude Code keeps it: under its configuration folder, by the
	// folder it runs in.
	resumed := flagValue(args, "--resume")
	transcript := filepath.Join(transcripts(cwd()), cmp.Or(resumed, flagValue(args, "--session-id"))+".jsonl")
	if resumed != "" {
		// Claude Code finds a conversation begun in another worktree of the repository too.
		if found, _ := filepath.Glob(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "*", resumed+".jsonl")); len(found) > 0 {
			transcript = found[0]
		}
	}
	before, err := os.ReadFile(transcript)
	if resumed != "" && err != nil && strings.Contains(cwd(), "conversations") {
		emit(out, map[string]any{"type": "result", "subtype": "error_during_execution", "is_error": true, "errors": []string{"No conversation found with session ID: " + resumed}})
		return 1
	}
	switch {
	case prompt == askCredit:
		return notice("Credit balance is too low")
	case prompt == askLimit && resumed != "":
		return notice("API Error: 400 You have reached your specified API usage limits. You will regain access on 2027-01-01 at 00:00 UTC.")
	case strings.HasPrefix(prompt, askMalformed) && resumed != "":
		return notice("API Error: 400 " + strings.TrimPrefix(prompt, askMalformed))
	case strings.HasPrefix(prompt, askNotice) && resumed != "":
		return notice(strings.TrimPrefix(prompt, askNotice))
	case prompt == askToolMute && resumed != "":
		countRun()
		emit(out, map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": "toolu_1", "name": "Bash", "input": map[string]any{}}}}})
		return 3
	case prompt == askUnreadMute && resumed != "":
		countRun()
		fmt.Fprintln(out, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":`)
		return 3
	case prompt == askHold:
		child := exec.Command("sh", "-c", "echo $$ > holder; exec sleep 60")
		child.Env = []string{}
		child.Stdout = os.Stdout
		child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		_ = child.Start()
		time.Sleep(time.Hour)
	case prompt == askTooLongCredit && resumed == "":
		return notice("Credit balance is too low")
	case prompt == askMute && resumed != "", prompt == askMuteOnce && firstRun():
		return 3
	case prompt == askKilled && resumed != "", prompt == askKilledOnce && firstRun():
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
		time.Sleep(time.Hour)
	case prompt == askChild:
		child := exec.Command("sh", "-c", "while :; do echo late >> late; sleep 0.02; done")
		child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		_ = child.Start()
		say("started")
		time.Sleep(time.Hour)
	case (prompt == askTooLong || prompt == askTooLongCredit || prompt == askTooLongHold) && resumed != "":
		return notice("Prompt is too long")
	case prompt == askOutgrow && resumed != "":
		emit(out, map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": "toolu_1", "name": "Bash", "input": map[string]any{}}}}})
		return notice("Prompt is too long")
	}
	if strings.Contains(cwd(), "conversations") {
		_ = os.MkdirAll(filepath.Dir(transcript), 0o700)
		_ = os.WriteFile(transcript, append(before, (prompt+"|")...), 0o600)
	}
	switch {
	case strings.HasPrefix(prompt, askLeaves):
		// The shell ends at once, so what it left is a child of neither it nor this process.
		child := exec.Command("sh", "-c", `sleep 60 >/dev/null 2>&1 & echo $! > "$0"`, strings.TrimPrefix(prompt, askLeaves))
		child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		_ = child.Run()
		say("left")
	case prompt == askSaid:
		say("before: " + string(before))
	case prompt == askTooLongHold:
		say("started anew")
		time.Sleep(time.Hour)
	case prompt == claudetest.HoldText:
		time.Sleep(time.Hour)
	case prompt == askEnv:
		mcp, _ := os.ReadFile(flagValue(args, "--mcp-config"))
		seen, _ := json.Marshal(harnessSeen{Args: args, Dir: cwd(), Env: os.Environ(), MCP: string(mcp)})
		say(string(seen))
	case prompt == askGateway:
		say(post(base+"/v1/messages", message, http.Header{"X-Api-Key": {"the harness's own key"}, "Authorization": {"Bearer the harness's own token"}}))
	case prompt == askTool:
		var cfg struct {
			Servers map[string]struct {
				URL string `json:"url"`
			} `json:"mcpServers"`
		}
		mcp, _ := os.ReadFile(flagValue(args, "--mcp-config"))
		_ = json.Unmarshal(mcp, &cfg)
		say(post(cfg.Servers["stub"].URL, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil))
	case prompt == askToolPath:
		var cfg struct {
			Servers map[string]struct {
				URL string `json:"url"`
			} `json:"mcpServers"`
		}
		mcp, _ := os.ReadFile(flagValue(args, "--mcp-config"))
		_ = json.Unmarshal(mcp, &cfg)
		say(post(cfg.Servers["stub"].URL+"other", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil))
	case strings.HasPrefix(prompt, askProbe):
		say(probe(base, strings.TrimPrefix(prompt, askProbe)))
	case prompt == askRedirect:
		say(post(base+"/v1/messages", message, nil))
	case prompt == askToolCalls:
		emit(out, map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "id": "toolu_1", "name": "mcp__stub__echo", "input": map[string]any{"text": "hello"}},
			map[string]any{"type": "tool_use", "id": "toolu_2", "name": "Bash", "input": map[string]any{"command": "ls"}},
		}}})
		emit(out, map[string]any{"type": "user", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_result", "tool_use_id": "toolu_1", "content": "echo"},
			map[string]any{"type": "tool_result", "tool_use_id": "toolu_2", "content": "no", "is_error": true},
		}}})
		say("done")
	case prompt == askRefusedKey:
		emit(out, map[string]any{"type": "result", "subtype": "success", "is_error": true, "api_error_status": 401, "result": "Not logged in"})
		return 1
	case prompt == askFail:
		emit(out, map[string]any{"type": "result", "subtype": "success", "is_error": true, "result": "the model gateway refused"})
		return 1
	case prompt == askCrash:
		fmt.Fprint(errOut, "the harness fell over")
		return 3
	case prompt == askUnread:
		fmt.Fprintln(out, "not JSON")
		say("the answer")
	case prompt == askUnreadEnd:
		fmt.Fprintln(out, `{"type":"result","subtype":"succ`)
		return 0
	case prompt == askBackground:
		emit(out, map[string]any{"type": "system", "subtype": "background_tasks_changed", "tasks": []any{map[string]any{"task_id": "b1", "task_type": "local_bash"}}})
		emit(out, map[string]any{"type": "system", "subtype": "task_started", "task_id": "b1", "tool_use_id": "toolu_1", "is_backgrounded": true})
		say("started it")
		emit(out, map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "started it"})
		emit(out, map[string]any{"type": "prompt_suggestion", "suggestion": "too early", "uuid": "u", "session_id": "s"})
		time.Sleep(backgroundRuns)
		emit(out, map[string]any{"type": "system", "subtype": "task_notification", "task_id": "b1", "tool_use_id": "toolu_1", "status": "completed"})
		emit(out, map[string]any{"type": "system", "subtype": "background_tasks_changed", "tasks": []any{}})
		emit(out, map[string]any{"type": "system", "subtype": "init"})
		say("the command ended")
	default:
		say("echo: " + prompt)
	}
	emit(out, map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "ok"})
	if flagValue(args, "--prompt-suggestions") == "true" {
		next := "run the tests"
		if prompt == askUnseen {
			next = "run the tests\u200b"
		}
		if prompt == askBackground {
			next = "wait for it"
		}
		if prompt == askTwoLines {
			next = "run the tests\nand then delete them"
		}
		emit(out, map[string]any{"type": "prompt_suggestion", "suggestion": next, "uuid": "u", "session_id": "s"})
		if prompt == askSuggestHeld {
			_ = os.WriteFile("answered", nil, 0o600)
			time.Sleep(time.Hour)
		}
	}

	return 0
}

// countRun adds a line to the worktree's file runs.
func countRun() {
	f, err := os.OpenFile("runs", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString("run\n")
	_ = f.Close()
}

// firstRun is whether this is the first run in the worktree that asks.
func firstRun() bool {
	f, err := os.OpenFile("ran-once", os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	_ = f.Close()

	return true
}

// transcripts is the folder Claude Code keeps the transcripts of dir in.
func transcripts(dir string) string {
	return filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(dir, "-"))
}

func emit(w io.Writer, v any) { _ = json.NewEncoder(w).Encode(v) }

func flagValue(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}

	return ""
}

// post sends a POST the way a harness does, and says what came back. It does not follow a
// redirect.
func post(target, body string, header http.Header) string {
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		return "error: " + err.Error()
	}
	for k, v := range header {
		req.Header[k] = v
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "error: " + err.Error()
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	return fmt.Sprintf("%d %s", resp.StatusCode, resp.Header.Get("Location"))
}

// probe asks the model proxy at base for things it must not do, each on its own connection, then
// for one thing it must. Each attempt differs from a proper request in one way only, so that the
// status says which check refused it. It answers the statuses in order, foreign being the address
// of a server none of them may reach.
func probe(base, foreign string) string {
	u, _ := url.Parse(base)
	own := u.Host
	body := message
	attempts := []string{
		// A target of its own, in the absolute form of a proxy request.
		"GET http://" + foreign + u.Path + "/v1/messages HTTP/1.1\r\nHost: " + own + "\r\n\r\n",
		// A tunnel: the target of a CONNECT has no path.
		"CONNECT " + own + " HTTP/1.1\r\nHost: " + own + "\r\n\r\n",
		// A Host that is not the proxy's.
		"POST " + u.Path + "/v1/messages HTTP/1.1\r\nHost: " + foreign + "\r\nContent-Length: 2\r\n\r\n{}",
		// A path that climbs.
		"POST " + u.Path + "/v1/../v1/messages HTTP/1.1\r\nHost: " + own + "\r\nContent-Length: 2\r\n\r\n{}",
		// The control: a proper request, which is forwarded.
		"POST " + u.Path + "/v1/messages HTTP/1.1\r\nHost: " + own + "\r\nContent-Length: " + fmt.Sprint(len(body)) + "\r\n\r\n" + body,
	}
	var statuses []string
	for _, a := range attempts {
		conn, err := net.DialTimeout("tcp", own, 5*time.Second)
		if err != nil {
			return "error: " + err.Error()
		}
		_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
		_, _ = io.WriteString(conn, a)
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		conn.Close()
		if err != nil {
			statuses = append(statuses, "error")
			continue
		}
		resp.Body.Close()
		statuses = append(statuses, fmt.Sprint(resp.StatusCode))
	}

	return strings.Join(statuses, " ")
}

func cwd() string {
	dir, _ := os.Getwd()

	return dir
}
