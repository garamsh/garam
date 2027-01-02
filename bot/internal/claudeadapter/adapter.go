package claudeadapter

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/harnessproxy"
	"github.com/garamsh/garam/bot/internal/loginrenewal"
	"github.com/garamsh/garam/bot/internal/runleft"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// Harness is the name Info answers: what a Bot's spec.agent.harness names.
const Harness = "claude-code"

// proxyRule is what the harness is told where the run's proxy asks for a word: only a run on the PC's
// own network does, so a command can go around it.
const proxyRule = "A program that cannot give the proxy's password, such as Chromium or Java, is run with " +
	"the proxy variables, upper and lower case (HTTP_PROXY, HTTPS_PROXY, ALL_PROXY, http_proxy, " +
	"https_proxy, all_proxy), unset for that command alone. Stand-ins for secrets and app connections " +
	"are not replaced in what such a command sends."

// placeholderToken is what the harness is given as its API credential. The proxy replaces it with
// the model token, so it is not a secret, and a harness that sent it anywhere else would find it
// worth nothing.
const placeholderToken = "garam-bot-proxy"

// Config is what the adapter is made of.
type Config struct {
	// Command is the Claude Code executable, "claude" when empty.
	Command string
	// Token returns the content of the file holding the adapter's bearer token. It is called for
	// each request (AUTH-1). Nil reads v1alpha1.TokenPath.
	Token func() ([]byte, error)
	// Version is the harness's version, which Info answers.
	Version string
	// DefaultDir is where the harness works when the session names no directory, "/workspace"
	// when empty.
	DefaultDir string
	// StateDir is where the adapter keeps a session's files, the harness's configuration
	// directory among them, the system's temporary directory when empty. Nothing in it is a
	// credential.
	StateDir string
	// Env is added to the harness's environment, after the adapter's own. It is for tests; an
	// adapter that runs for real sets nothing here.
	Env []string
	// EndAll ends the adapter with every other process of its sandbox, nil where others would run on
	// (agentserver.Config).
	EndAll func()
	// Log receives what the adapter reports of itself, never a token or a header. Nil discards.
	Log *slog.Logger
}

// harness is the claude-code harness an agentserver.Server runs.
type harness struct {
	cfg     Config
	suggest *suggestions
}

type session struct {
	cfg  Config
	spec v1alpha1.SessionSpec
	dir  string
	// services is the environment that names each presented service to its client (SVC-1).
	services []string
	// identity is the environment that names the Bot to git, where the
	// place names it.
	identity []string

	model  *harnessproxy.Proxy
	tools  map[string]*harnessproxy.Proxy
	claude string
	// resumable is whether the harness's own session of claude has a turn to continue. Runs are one
	// at a time, so only the running one reads or writes it.
	resumable bool
	suggest   *suggestions
	// mark is the last run's, by which what it left is ended.
	mark string
}

// New returns the adapter: agent/v1alpha1 served for one workspace, running Claude Code.
func New(cfg Config) *agentserver.Server {
	if cfg.Command == "" {
		cfg.Command = "claude"
	}
	if cfg.DefaultDir == "" {
		cfg.DefaultDir = "/workspace"
	}
	if cfg.StateDir == "" {
		cfg.StateDir = os.TempDir()
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}

	return agentserver.New(&harness{cfg: cfg, suggest: &suggestions{}}, agentserver.Config{Token: cfg.Token, EndAll: cfg.EndAll, Log: cfg.Log})
}

func (h *harness) Info() v1alpha1.Info {
	return v1alpha1.Info{Harness: Harness, Version: h.cfg.Version, SpecRelease: v1alpha1.SpecRelease, Services: v1alpha1.ServiceNames, SeesLeft: runleft.Sees()}
}

func (h *harness) Check(spec v1alpha1.SessionSpec) error {
	if err := spec.Home.CheckConfig(Harness); err != nil {
		return err
	}
	if spec.Model.UserLogin {
		if !hasUserHome() {
			return errors.New("model.userLogin: the adapter has no user's home directory to find a login in")
		}
	}

	return nil
}

// Start makes the session's directory and proxies.
func (h *harness) Start(spec v1alpha1.SessionSpec) (agentserver.Session, error) {
	dir, err := os.MkdirTemp(h.cfg.StateDir, "claude-adapter-")
	if err != nil {
		return nil, err
	}
	s := &session{cfg: h.cfg, spec: spec, dir: dir, tools: map[string]*harnessproxy.Proxy{}, claude: uuid(), suggest: h.suggest}
	if err := s.start(); err != nil {
		s.Close()
		return nil, err
	}

	return s, nil
}

func (s *session) start() (err error) {
	for _, d := range []string{"home", "config"} {
		if err := os.Mkdir(filepath.Join(s.dir, d), 0o700); err != nil {
			return err
		}
	}
	if !s.spec.Model.UserLogin {
		if s.spec.Model.Cloud != nil {
			s.model, err = harnessproxy.StartCloud(s.spec.Model.BaseURL, s.spec.Model.KeyFile, s.cfg.Log)
		} else {
			s.model, err = harnessproxy.Start(s.spec.Model.BaseURL, s.spec.Model.KeyFile, "", false, s.cfg.Log)
		}
		if err != nil {
			return err
		}
	}
	for _, t := range s.spec.Tools {
		var p *harnessproxy.Proxy
		if t.Socket != "" {
			p, err = harnessproxy.StartSocket(t.Socket, t.TokenFile, s.cfg.Log)
		} else {
			p, err = harnessproxy.Start(t.URL, t.TokenFile, t.TrustFile, true, s.cfg.Log)
		}
		if err != nil {
			return err
		}
		s.tools[t.Name] = p
	}
	if err := s.writeOwn(); err != nil {
		return err
	}

	return s.writeSettings(nil)
}

// writeOwn writes what the harness reads in the session's folder and a run could have changed there:
// the list of tool servers, the services' placeholders and the git identity. Each run starts from them
// written anew, so none chooses what the next one's harness starts.
func (s *session) writeOwn() (err error) {
	if s.services, err = harnessproxy.ServiceEnv(s.dir, s.spec.Services); err != nil {
		return err
	}
	if s.identity, err = agenthome.GitIdentity(s.dir, os.Getenv(agenthome.GitNameVariable)); err != nil {
		return err
	}
	servers := map[string]any{}
	for _, t := range s.spec.Tools {
		server := map[string]any{"type": "http", "url": s.tools[t.Name].URL() + "/"}
		if t.Socket != "" {
			// In milliseconds. Without it Claude Code ends a call that has no answer after a minute.
			server["timeout"] = harnessproxy.SocketCallLimit.Milliseconds()
		}
		servers[t.Name] = server
	}
	raw, err := json.Marshal(map[string]any{"mcpServers": servers})
	if err != nil {
		return err
	}
	// The file holds the proxies' words and no credential. A run may have left something else in its place.
	if err := os.RemoveAll(s.mcpPath()); err != nil {
		return err
	}

	return os.WriteFile(s.mcpPath(), raw, 0o600)
}

func (s *session) mcpPath() string { return filepath.Join(s.dir, "mcp.json") }

// Close closes the session's proxies and removes its files.
func (s *session) Close() {
	if s.model != nil {
		s.model.Close()
	}
	for _, p := range s.tools {
		p.Close()
	}
	_ = os.RemoveAll(s.dir)
}

// Run runs one `claude -p` on the task and returns how it ended.
func (s *session) Run(ctx context.Context, task v1alpha1.TaskRequest, emit func(v1alpha1.Event)) (v1alpha1.Outcome, string) {
	defer harnessproxy.BeginRun(s.tools)()
	if s.spec.Home != nil {
		if task.Conversation != "" {
			return s.runConversation(ctx, task, emit)
		}
		// Each task is a conversation of its own, in the worktree it works in (HOME-2).
		end := s.runClaude(ctx, task, uuid(), false, emit)
		agentserver.Caused(ctx, end.Cause)

		return end.Outcome, end.Reason
	}
	if !s.resumable {
		// A conversation that never finished a turn has nothing to continue, and the harness
		// refuses an identifier it has begun.
		s.claude = uuid()
	}
	end := s.runClaude(ctx, task, s.claude, s.resumable, emit)
	s.resumable = s.resumable || end.Seen
	agentserver.Caused(ctx, end.Cause)

	return end.Outcome, end.Reason
}

// runClaude runs one `claude -p` on the task, in the harness's conversation claudeID, which it
// continues where resume is set, and returns how it ended. The harness's own notices of a task
// that names a conversation are held in what it returns.
func (s *session) runClaude(ctx context.Context, task v1alpha1.TaskRequest, claudeID string, resume bool, emit func(v1alpha1.Event)) outcome {
	end := s.claudeRun(ctx, task, claudeID, resume, emit)
	// A reason is shown in the chat, and may hold what the harness or a program of its printed.
	end.Reason = harnessproxy.Redact(end.Reason)

	return end
}

// claudeRun is runClaude before its reason is redacted.
func (s *session) claudeRun(ctx context.Context, task v1alpha1.TaskRequest, claudeID string, resume bool, emit func(v1alpha1.Event)) outcome {
	// An earlier run of the task may have answered before it failed, as one of a conversation the harness
	// cannot continue does. This one has no answer yet, so a stop of it is a stop.
	agentserver.Settle(ctx, false)
	// The home is made ready with git, before the harness is started.
	runleft.Starting()
	if err := s.writeOwn(); err != nil {
		return failed("the session's folder cannot be made ready: " + err.Error())
	}
	var home agenthome.Task
	var homeArgs []string
	if s.spec.Home != nil {
		// The folder is emptied first: it is loaded whole as a plugin, so nothing the Bot left in it,
		// such as a plugin's hooks or MCP servers, outlives the task it was written in.
		if err := os.RemoveAll(s.homeConfigDir()); err != nil {
			return failed("the home cannot be made ready: " + err.Error())
		}
		folder := agenthome.ConfigFolder{Dir: s.homeConfigDir(), Harness: Harness, InPrompt: []string{"CLAUDE.md"}, NoMemory: s.spec.Confined}
		definition := s.spec.Home
		if s.spec.Confined {
			definition = confinedHome(definition)
		}
		var err error
		if task.Conversation != "" {
			home, err = agenthome.PrepareConversation(s.cfg.DefaultDir, folder, definition, task.ID, s.conversation(task.Conversation))
		} else {
			home, err = agenthome.Prepare(s.cfg.DefaultDir, folder, definition, task.ID)
		}
		if err != nil {
			return failed("the home cannot be made ready: " + err.Error())
		}
		if err := os.MkdirAll(s.homeDir(), 0o700); err != nil {
			return failed("the home cannot be made ready: " + err.Error())
		}
		if homeArgs, err = s.homeArgs(); err != nil {
			return failed("the home cannot be made ready: " + err.Error())
		}
	}

	args := []string{"-p", "--output-format", "stream-json", "--verbose"}
	args = append(args, limitArgs(s.builtinTools(), s.settingsPath(), s.mcpPath())...)
	args = append(args, homeArgs...)
	if resume {
		args = append(args, "--resume", claudeID)
	} else {
		args = append(args, "--session-id", claudeID)
	}
	if model := cmp.Or(task.Model, s.spec.Model.Name); model != "" {
		args = append(args, "--model", model)
	}
	instructions := s.spec.Instructions
	dir := s.spec.WorkingDir
	if dir == "" {
		dir = s.cfg.DefaultDir
	}
	if s.spec.Home != nil {
		instructions, dir = home.Prompt, home.Dir
		// --restricted confines the file tools to the working directories, and the home's memory
		// folder and MEMORY.md, which the prompt tells the harness to write, sit beside the task's
		// worktree under the home's root, so the root is one of them. A confined session has no file
		// tool to reach it with.
		if !s.spec.Confined {
			args = append(args, "--add-dir", s.cfg.DefaultDir)
		}
	}
	if lean() {
		instructions = strings.TrimSpace(instructions + "\n\n" + leanRules)
	}
	if harnessproxy.ProxyAsks() {
		instructions = strings.TrimSpace(instructions + "\n\n" + proxyRule)
	}
	if instructions != "" {
		args = append(args, "--append-system-prompt", instructions)
	}
	asks := task.Suggest && s.suggest.supported(ctx, s.cfg.Command, s.harnessEnv(nil))
	if asks {
		args = append(args, suggestFlag, "true")
	}
	runs, release := loginrenewal.After(ctx)
	defer release()
	cmd := exec.CommandContext(runs, s.cfg.Command, args...)
	// The place that names a shell prefix has groups: the engine joins the
	// conversation's, and this process stays out of it (garam ADR-0472).
	if prefix := os.Getenv(shellPrefixVariable); prefix != "" {
		guest.InConversation(cmd, prefix)
	}
	cmd.Dir = dir
	cmd.Env = s.harnessEnv(task.Environment)
	cmd.Stdin = strings.NewReader(prompt(task))
	var stderr tail
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return failed("the harness cannot start: " + err.Error())
	}
	run := group(cmd, out)
	s.mark = run.mark
	if err := cmd.Start(); err != nil {
		return failed("the harness cannot start: " + err.Error())
	}
	var late *time.Timer
	var answered func(bool)
	if asks {
		// The harness exits once it has made its suggestion, so the task's end waits for that no longer
		// than suggestWait, and a stop that comes meanwhile leaves the answer a completed one. A task of
		// the harness's own that still runs brings another turn, which nothing bounds.
		answered = func(quiet bool) {
			if late != nil {
				late.Stop()
				late = nil
			}
			agentserver.Settle(ctx, quiet)
			if quiet {
				late = time.AfterFunc(suggestWait, func() { _ = run.stop() })
			}
		}
	}
	end := readStream(out, s.cfg.Log.With("task", task.ID), task.Conversation != "", emit, answered)
	werr := cmd.Wait()
	if late != nil {
		late.Stop()
	}
	close(run.ended)
	// What the harness or a command of it left running would write in the worktree beside the
	// conversation's next turn, and outlive the run that may be held to account for it.
	run.kill()
	if end.Seen {
		if asks && end.Suggestion != "" && ctx.Err() == nil {
			emit(v1alpha1.Event{Type: v1alpha1.EventSuggestion, Text: end.Suggestion})
		}

		return end
	}
	end.Silent, end.Killed = true, bySignal(werr)
	end.Outcome = v1alpha1.OutcomeFailed
	reason := "the harness ended without a result"
	if werr != nil {
		reason += ": " + werr.Error()
	}
	if t := stderr.String(); t != "" {
		reason += ": " + t
	}
	end.Reason = reason

	return end
}

// EndLeft implements agentserver.Ender: Claude Code runs one process for a task, so nothing stays.
func (s *session) EndLeft() error {
	if s.mark == "" {
		return nil
	}
	defer runleft.Reap(0)

	return runleft.End(s.mark, 0)
}

// configDir is the harness's configuration folder through the gateway, which CLAUDE_CONFIG_DIR
// names and where the harness keeps its own state: the home's .claude on the volume where the session
// carries `home` (ADR 0059 decision 1), and the session's otherwise. On the user's login it is the
// user's login folder, which the place binds and the Bot never writes (bot ADR 0099 decision 3).
func (s *session) configDir() string {
	if s.spec.Home != nil {
		return filepath.Join(s.cfg.DefaultDir, ".claude")
	}

	return filepath.Join(s.dir, "config")
}

// homeConfigDir is the folder the home's config files are written in, on either path: the Bot's own
// beside its settings file, which the harness does not read as configuration. The run reads no
// settings source (garam#3004), so the files reach the harness by its arguments alone (homeArgs).
func (s *session) homeConfigDir() string {
	return filepath.Join(s.cfg.DefaultDir, settingsFolder, "home")
}

// homeDir is the harness's HOME through the gateway: the home's .home on the volume where the
// session carries `home` (ADR 0059 decision 1), and the session's otherwise.
func (s *session) homeDir() string {
	if s.spec.Home != nil {
		return filepath.Join(s.cfg.DefaultDir, ".home")
	}

	return filepath.Join(s.dir, "home")
}

// ResultDirs is where Claude Code saves a result too large to hand its model: under projects/ in its
// configuration folder, in the tool-results folder of the conversation's session (bot ADR 0117
// decision 10). The session's ID is the harness's to make, so the folder named is projects/ whole.
// A folder that is not absolute is not known.
func (s *session) ResultDirs() []string {
	dir := filepath.Join(harnessFolder(s.harnessEnv(nil)), "projects")
	if !filepath.IsAbs(dir) {
		return nil
	}

	return []string{dir}
}

// shellPrefixVariable is the place's, which spells it for itself.
const shellPrefixVariable = "GARAM_BOT_SHELL_PREFIX"

// harnessEnv is the harness's whole environment: the adapter's own is not passed on, so no
// credential or model endpoint in it reaches the harness (MODEL-1). Through the gateway, the harness
// has a home of the session's, the proxy's address and the placeholder. With the user's login, it has
// the user's home and configuration directory, and their names, which a system keychain is read by.
//
// No limit of garam#3004 is an environment variable, here or anywhere else: the limits are the
// arguments of the one run and the Bot's own settings file.
//
// The task's environment comes first, so a variable of the adapter's own of the same name wins: the
// last of a name is the one a process is given (ENV-1). It is the task's alone, and the next task is
// given its own.
func (s *session) harnessEnv(taskEnv map[string]string) []string {
	env := make([]string, 0, len(taskEnv)+16)
	for _, name := range slices.Sorted(maps.Keys(taskEnv)) {
		env = append(env, name+"="+taskEnv[name])
	}
	env = append(env,
		"PATH="+os.Getenv("PATH"),
		"DISABLE_AUTOUPDATER=1",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	)
	if lean() {
		env = append(env, leanEnv...)
	}
	// Where the place limits each command apart, the harness puts the
	// place's program before every one it starts (garam ADR-0469).
	if prefix := os.Getenv(shellPrefixVariable); prefix != "" {
		env = append(env, "CLAUDE_CODE_SHELL_PREFIX="+prefix)
	}
	if s.spec.Confined {
		env = append(env, confinedEnv...)
	}
	if s.spec.Model.UserLogin {
		// The harness finds its login in the folder the place bound for it, apart from its configuration
		// folder where loginDirVariable names one (bot ADR 0109). The adapter reads no file of it and gives the harness
		// no token (MODEL-1).
		for _, name := range []string{"HOME", "CLAUDE_CONFIG_DIR", loginDirVariable, "USER", "LOGNAME"} {
			if value := os.Getenv(name); value != "" {
				env = append(env, name+"="+value)
			}
		}
		// Where the place names no configuration folder, it is the one of the adapter's HOME, which the
		// person's takes the place of below.
		if os.Getenv(personHomeVariable) != "" && os.Getenv("CLAUDE_CONFIG_DIR") == "" {
			env = append(env, "CLAUDE_CONFIG_DIR="+filepath.Join(os.Getenv("HOME"), ".claude"))
		}
	} else {
		env = append(env,
			"HOME="+s.homeDir(),
			"CLAUDE_CONFIG_DIR="+s.configDir(),
		)
		env = append(env, modelEnv(s.spec.Model.Cloud, s.model.URL())...)
	}

	// ch talks to codehub itself, with the connection's placeholder the egress gateway replaces
	// (SVC-1). It is given no exchange setting of its own.
	env = append(append(env, s.services...), s.identity...)

	env = append(env, personEnv()...)

	return append(append(env, harnessproxy.EgressEnv()...), s.cfg.Env...)
}

// personHomeVariable is the place's, which spells it for itself: the HOME of the person, in a run of a Bot
// whose isolation is off.
const personHomeVariable = "GARAM_BOT_PERSON_HOME"

// sessionNames lead to the services of that person's session, where the place sets them.
var sessionNames = []string{"DBUS_SESSION_BUS_ADDRESS", "SSH_AUTH_SOCK", "XDG_RUNTIME_DIR", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY"}

// personEnv is what a harness has of the person, where the place names their HOME, and nothing elsewhere.
// It follows the adapter's own HOME, so it is the one the harness is given. The harness keeps to the
// configuration folder CLAUDE_CONFIG_DIR names, which is set whether or not the place or the adapter did,
// so that it reads and writes nothing of the person's own. What the harness commits is the Bot's still,
// whatever the person's git configuration says of that.
func personEnv() []string {
	person := os.Getenv(personHomeVariable)
	if person == "" {
		return nil
	}
	env := []string{"HOME=" + person}
	for _, name := range sessionNames {
		if value := os.Getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}

	return append(env, agenthome.PersonGit(os.Getenv(agenthome.GitNameVariable))...)
}

// modelEnv is what has Claude Code ask its model at url, the session's
// loopback proxy, with a placeholder in the key's place: in the form of
// cloud's own API, and of Anthropic's where that is nil. The proxy sets
// the Authorization header itself.
func modelEnv(cloud *v1alpha1.Cloud, url string) []string {
	switch {
	case cloud == nil:
		return []string{"ANTHROPIC_BASE_URL=" + url, "ANTHROPIC_AUTH_TOKEN=" + placeholderToken}
	case cloud.API == v1alpha1.CloudBedrock:
		return []string{
			"CLAUDE_CODE_USE_BEDROCK=1", "AWS_REGION=" + cloud.Region,
			"ANTHROPIC_BEDROCK_BASE_URL=" + url, "AWS_BEARER_TOKEN_BEDROCK=" + placeholderToken,
		}
	default:
		return []string{
			"CLAUDE_CODE_USE_VERTEX=1", "CLOUD_ML_REGION=" + cloud.Region, "ANTHROPIC_VERTEX_PROJECT_ID=" + cloud.Project,
			"ANTHROPIC_VERTEX_BASE_URL=" + url, "CLAUDE_CODE_SKIP_VERTEX_AUTH=1", "ANTHROPIC_AUTH_TOKEN=" + placeholderToken,
		}
	}
}

// hasUserHome reports whether the adapter runs with a home directory a user's login can be in.
func hasUserHome() bool {
	home := os.Getenv("HOME")
	if !filepath.IsAbs(home) {
		return false
	}
	info, err := os.Stat(home)

	return err == nil && info.IsDir()
}

func prompt(task v1alpha1.TaskRequest) string {
	parts := make([]string, 0, len(task.Input))
	for _, in := range task.Input {
		if in.From != "" {
			parts = append(parts, "From "+in.From+":\n"+in.Text)
		} else {
			parts = append(parts, in.Text)
		}
	}

	return strings.Join(parts, "\n\n")
}

func failed(reason string) outcome {
	return outcome{Outcome: v1alpha1.OutcomeFailed, Reason: reason}
}

// tail keeps the last bytes written to it.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

const tailSize = 1024

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 2*tailSize {
		t.buf = t.buf[len(t.buf)-2*tailSize:]
	}

	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Redacted before it is cut, so that no cut leaves a part of the word.
	said := harnessproxy.Redact(string(t.buf))

	return strings.TrimSpace(said[max(0, len(said)-tailSize):])
}

// uuid returns a random version 4 UUID, which the harness takes as a session identifier.
func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
