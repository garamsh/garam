// Package claudeadapter is the claude-code adapter of the agent interface, v1alpha1
// (api/agent/v1alpha1): an HTTP server that runs the Claude Code CLI in a workspace, one `claude -p`
// per task, and reports what it did as events.
//
// The harness is given a model gateway and tool servers by the session, and a token file for each,
// which the interface wants read again for every request. Claude Code reads a credential once or
// on a timer, so each of them is a loopback proxy of internal/harnessproxy's: the harness is
// pointed at the proxy, which reads the file for each request and sets the Authorization header.
// The harness is given no credential of its own.
//
// A session with model.userLogin has no model gateway: the harness runs with the user's own home and
// configuration directory, where their login is, and is given no model credential or endpoint.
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
)

// Harness is the name Info answers: what a Bot's spec.agent.harness names.
const Harness = "claude-code"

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
	// Log receives what the adapter reports of itself, never a token or a header. Nil discards.
	Log *slog.Logger
}

// harness is the claude-code harness an agentserver.Server runs.
type harness struct {
	cfg Config
}

type session struct {
	cfg  Config
	spec v1alpha1.SessionSpec
	dir  string

	model  *harnessproxy.Proxy
	tools  map[string]*harnessproxy.Proxy
	claude string
	// userLoginToken is the place owner's long-lived token, read once when the session starts and
	// given to the harness process through CLAUDE_CODE_OAUTH_TOKEN (ADR 0058, MODEL-1), empty where
	// the place names no token file.
	userLoginToken string
	// resumable is whether the harness's own session of claude has a turn to continue. Runs are one
	// at a time, so only the running one reads or writes it.
	resumable bool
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

	return agentserver.New(&harness{cfg: cfg}, agentserver.Config{Token: cfg.Token, Log: cfg.Log})
}

func (h *harness) Info() v1alpha1.Info {
	return v1alpha1.Info{Harness: Harness, Version: h.cfg.Version, SpecRelease: v1alpha1.SpecRelease, Services: v1alpha1.ServiceNames}
}

func (h *harness) Check(spec v1alpha1.SessionSpec) error {
	if err := spec.Home.CheckConfig(Harness); err != nil {
		return err
	}
	if spec.Model.UserLogin {
		if _, err := userLoginToken(); err != nil {
			return errors.New("model.userLogin: " + err.Error())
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
	s := &session{cfg: h.cfg, spec: spec, dir: dir, tools: map[string]*harnessproxy.Proxy{}, claude: uuid()}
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
		if s.model, err = harnessproxy.Start(s.spec.Model.BaseURL, s.spec.Model.TokenFile, s.spec.Model.TrustFile, false, s.cfg.Log); err != nil {
			return err
		}
	}
	servers := map[string]any{}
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
		servers[t.Name] = map[string]string{"type": "http", "url": p.URL() + "/"}
	}
	raw, err := json.Marshal(map[string]any{"mcpServers": servers})
	if err != nil {
		return err
	}
	// The file names loopback addresses only, so it holds no credential.
	if err := os.WriteFile(filepath.Join(s.dir, "mcp.json"), raw, 0o600); err != nil {
		return err
	}
	if s.spec.Model.UserLogin {
		if s.userLoginToken, err = userLoginToken(); err != nil {
			return err
		}
	}

	return nil
}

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
	end := s.runClaude(ctx, task, emit)
	s.resumable = s.resumable || end.Seen

	return end.Outcome, end.Reason
}

// runClaude runs one `claude -p` on the task and returns how it ended.
func (s *session) runClaude(ctx context.Context, task v1alpha1.TaskRequest, emit func(v1alpha1.Event)) outcome {
	resume, claudeID := s.resumable, s.claude
	// Under a home each task is a conversation of its own, in the worktree it works in, and a
	// conversation in another worktree cannot be continued (HOME-2).
	var home agenthome.Task
	if s.spec.Home != nil {
		var err error
		home, err = agenthome.Prepare(s.cfg.DefaultDir, agenthome.ConfigFolder{Dir: s.configDir(), Harness: Harness}, s.spec.Home, task.ID)
		if err != nil {
			return failed("the home cannot be made ready: " + err.Error())
		}
		resume = false
		if err := os.MkdirAll(s.homeDir(), 0o700); err != nil {
			return failed("the home cannot be made ready: " + err.Error())
		}
	}
	if !resume {
		// A conversation that never finished a turn has nothing to continue, and the harness
		// refuses an identifier it has begun.
		s.claude = uuid()
		claudeID = s.claude
	}

	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "bypassPermissions", "--strict-mcp-config", "--mcp-config", filepath.Join(s.dir, "mcp.json"), "--setting-sources", "user"}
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
	}
	if instructions != "" {
		args = append(args, "--append-system-prompt", instructions)
	}
	cmd := exec.CommandContext(ctx, s.cfg.Command, args...)
	cmd.Dir = dir
	cmd.Env = s.harnessEnv(task.Environment)
	cmd.Stdin = strings.NewReader(prompt(task))
	var stderr tail
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return failed("the harness cannot start: " + err.Error())
	}
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return failed("the harness cannot start: " + err.Error())
	}
	end := readStream(out, emit)
	werr := cmd.Wait()
	if end.Seen {
		return end
	}
	reason := "the harness ended without a result"
	if werr != nil {
		reason += ": " + werr.Error()
	}
	if t := stderr.String(); t != "" {
		reason += ": " + t
	}

	return failed(reason)
}

// configDir is the harness's configuration folder: the Bot's own where the user's login is used, the
// home's .claude on the volume where the session carries `home` (ADR 0059 decision 1), and the
// session's otherwise.
func (s *session) configDir() string {
	if s.spec.Model.UserLogin {
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
			return dir
		}
	}
	if s.spec.Home != nil {
		return filepath.Join(s.cfg.DefaultDir, ".claude")
	}

	return filepath.Join(s.dir, "config")
}

// homeDir is the harness's HOME through the gateway: the home's .home on the volume where the
// session carries `home` (ADR 0059 decision 1), and the session's otherwise.
func (s *session) homeDir() string {
	if s.spec.Home != nil {
		return filepath.Join(s.cfg.DefaultDir, ".home")
	}

	return filepath.Join(s.dir, "home")
}

// harnessEnv is the harness's whole environment: the adapter's own is not passed on, so no
// credential or model endpoint in it reaches the harness (MODEL-1). Through the gateway, the harness
// has a home of the session's, the proxy's address and the placeholder. With the user's login, it has
// the user's home and configuration directory, and their names, which a system keychain is read by.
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
	if s.spec.Model.UserLogin {
		// The harness's own configuration directory is the Bot's, writable, and separate from the
		// read-only store the token is read from (ADR 0058 decision 4). The token is in the harness
		// process's environment, which the processes it starts inherit, and never in the container's,
		// so no inspection of the container shows it (MODEL-1).
		for _, name := range []string{"HOME", "CLAUDE_CONFIG_DIR", "USER", "LOGNAME"} {
			if value := os.Getenv(name); value != "" {
				env = append(env, name+"="+value)
			}
		}
		if s.userLoginToken != "" {
			env = append(env, "CLAUDE_CODE_OAUTH_TOKEN="+s.userLoginToken)
		}
	} else {
		env = append(env,
			"HOME="+s.homeDir(),
			"CLAUDE_CONFIG_DIR="+s.configDir(),
			"ANTHROPIC_BASE_URL="+s.model.URL(),
			"ANTHROPIC_AUTH_TOKEN="+placeholderToken,
		)
	}

	// ch reads its token file on each call and talks to codehub itself (SVC-1). It is given no
	// exchange setting of its own.
	for _, service := range s.spec.Services {
		if service.Name == v1alpha1.ServiceCodehub {
			env = append(env, "CH_SERVER="+service.URL, "CH_TOKEN_FILE="+service.TokenFile)
		}
	}

	return append(append(env, harnessproxy.EgressEnv()...), s.cfg.Env...)
}

// loginTokenFileEnv names, in the adapter's environment, the file the place wrote the user's login's
// token to and mounted read-only (MODEL-1, since release 0.6.0; ADR 0058).
const loginTokenFileEnv = "CLAUDE_CODE_OAUTH_TOKEN_FILE"

// userLoginToken is the user's long-lived token, read from the file the place names, which the
// adapter holds for the session and gives to the harness process (MODEL-1, since release 0.6.0).
// Where the place names no file, it is empty, and the harness finds the login as the user set it up
// in a home directory, as before release 0.6.0.
func userLoginToken() (string, error) {
	path, named := os.LookupEnv(loginTokenFileEnv)
	if !named {
		if !hasUserHome() {
			return "", errors.New("the adapter has no user's home directory to find a login in")
		}
		return "", nil
	}
	if !filepath.IsAbs(path) {
		return "", errors.New(loginTokenFileEnv + " names no absolute path")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read the user-login token file: %w", err)
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", errors.New("the user-login token file is empty")
	}
	return token, nil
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
	if len(t.buf) > tailSize {
		t.buf = t.buf[len(t.buf)-tailSize:]
	}

	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return strings.TrimSpace(string(t.buf))
}

// uuid returns a random version 4 UUID, which the harness takes as a session identifier.
func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
