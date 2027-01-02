// Package acpadapter is the ACP bridge of the agent interface, v1alpha1 (api/agent/v1alpha1): an
// adapter that drives one Agent Client Protocol agent as its harness, over stdio, as an editor does,
// and keeps interface 2's rules toward the bot's process (ADR 0048). A Profile names each harness's
// agent and how it is pointed at the model.
//
// The agent reaches the egress gateway's LLM listener and each tool server through a loopback proxy of
// internal/harnessproxy's, which reads the key or token file for each request, so the ACP session holds
// no credential. A session with model.userLogin has no listener: the agent runs with the user's
// own home, where their login is, and is given no model credential or endpoint (MODEL-1).
package acpadapter

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/harnessproxy"
	"github.com/garamsh/garam/bot/internal/loginrenewal"
	"github.com/garamsh/garam/bot/internal/runleft"
)

// Config is what the bridge is made of.
type Config struct {
	// Profile is the harness the bridge runs.
	Profile Profile
	// Token returns the content of the file holding the adapter's bearer token. It is called for
	// each request (AUTH-1). Nil reads v1alpha1.TokenPath.
	Token func() ([]byte, error)
	// Version is the harness's version, which Info answers.
	Version string
	// DefaultDir is where the agent works when the session names no directory, "/workspace" when
	// empty.
	DefaultDir string
	// StateDir is where the bridge keeps a session's files, the agent's home through the gateway
	// among them, the system's temporary directory when empty. Nothing in it is a credential.
	StateDir string
	// StartTimeout bounds starting the agent: its initialize, its session/new and the choice of its
	// model. Zero is two minutes.
	StartTimeout time.Duration
	// Env is added to the agent's environment, after the bridge's own. It is for tests; a bridge
	// that runs for real sets nothing here.
	Env []string
	// EndAll ends the bridge with every other process of its sandbox, nil where others would run on
	// (agentserver.Config).
	EndAll func()
	// Log receives what the bridge reports of itself, never a token or a header. Nil discards.
	Log *slog.Logger
}

// cancelGrace is how long a stopped prompt has to end after session/cancel before its agent is
// stopped, and how long an agent has to exit once its input is closed.
const cancelGrace = 10 * time.Second

// New returns the bridge: agent/v1alpha1 served for one workspace, running cfg.Profile's agent.
func New(cfg Config) *agentserver.Server {
	if cfg.DefaultDir == "" {
		cfg.DefaultDir = "/workspace"
	}
	if cfg.StateDir == "" {
		cfg.StateDir = os.TempDir()
	}
	if cfg.StartTimeout == 0 {
		cfg.StartTimeout = 2 * time.Minute
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}

	return agentserver.New(&harness{cfg: cfg}, agentserver.Config{Token: cfg.Token, EndAll: cfg.EndAll, Log: cfg.Log})
}

type harness struct {
	cfg Config
}

func (h *harness) Info() v1alpha1.Info {
	return v1alpha1.Info{Harness: h.cfg.Profile.Harness, Version: h.cfg.Version, SpecRelease: v1alpha1.SpecRelease, Services: v1alpha1.ServiceNames, SeesLeft: runleft.Sees()}
}

// Check refuses a session whose way to the model the agent has not: the user's login with no home
// to find it in, or the gateway where the profile cannot point the agent at one (MODEL-1). It also
// refuses a home that names configuration files the agent is not given: the Bot does not run without
// them, so they are not dropped (ADR 0074 decision 4). They are given where the profile names a
// configuration folder and the agent runs through the gateway, as the user's login has the user's own,
// and each lies under a root of the profile's harness.
func (h *harness) Check(spec v1alpha1.SessionSpec) error {
	if spec.Confined {
		return fmt.Errorf("confined: the harness %s is not known to work with its tool servers alone", h.cfg.Profile.Harness)
	}
	if err := spec.Home.CheckConfig(h.cfg.Profile.Harness); err != nil && h.cfg.Profile.ConfigDir != nil && !spec.Model.UserLogin {
		return err
	}
	switch {
	case spec.Home != nil && len(spec.Home.Config) > 0 && h.cfg.Profile.ConfigDir == nil:
		return fmt.Errorf("home.config: the harness %s is given no configuration files", h.cfg.Profile.Harness)
	case spec.Home != nil && len(spec.Home.Config) > 0 && spec.Model.UserLogin:
		return errors.New("home.config: the agent uses the user's login and configuration, which the Bot's files do not replace")
	case spec.Model.UserLogin && !hasUserHome():
		return errors.New("model.userLogin: the adapter has no user's home directory to find a login in")
	case spec.Model.Cloud != nil:
		return errors.New("model.cloud: this harness asks no cloud's own model API")
	case !spec.Model.UserLogin && h.cfg.Profile.Gateway == nil:
		return fmt.Errorf("model: the harness %s reaches its model only with the user's login, model.userLogin", h.cfg.Profile.Harness)
	}

	return nil
}

// Start makes the session's folder and proxies, and starts the agent with its ACP session.
func (h *harness) Start(spec v1alpha1.SessionSpec) (agentserver.Session, error) {
	dir, err := os.MkdirTemp(h.cfg.StateDir, "acp-adapter-")
	if err != nil {
		return nil, err
	}
	s := &session{cfg: h.cfg, spec: spec, dir: dir, tools: map[string]*harnessproxy.Proxy{}}
	if err := s.prepare(); err != nil {
		s.Close()
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), h.cfg.StartTimeout)
	defer cancel()
	a, err := s.startAgent(ctx, nil, s.spec.Model.Name)
	if err != nil {
		s.Close()
		return nil, err
	}
	s.agent = a

	return s, nil
}

// session is one session of interface 2, run by one agent at a time: an agent that exits is started
// again for the next task (ADR 0048 decision 3).
type session struct {
	cfg  Config
	spec v1alpha1.SessionSpec
	dir  string

	model   *harnessproxy.Proxy
	tools   map[string]*harnessproxy.Proxy
	servers []mcpServer
	// pre and post are the agent's environment before and after what the gateway's configuration
	// adds; home is the session's folder that configuration is written in.
	pre, post []string
	home      string

	mu    sync.Mutex
	agent *agent
	// ran is the agent of the last run, which Close does not forget.
	ran *agent
	// emit is the running task's, nil between tasks, when an update is not reported.
	emit func(v1alpha1.Event)
	// text is the run of message chunks not yet reported as one message event.
	text strings.Builder
	// steps are the running task's tool calls by their ids, and order the same as they began.
	steps map[string]*step
	order []*step
}

// agent is one running ACP agent and its one ACP session.
type agent struct {
	cmd    *exec.Cmd
	conn   *conn
	stdin  io.WriteCloser
	stderr *tail
	// mark is the entry of the environment of the agent and what it starts, by which runleft finds
	// them.
	mark string
	// exited is closed once the process has ended.
	exited chan struct{}
	// id is the ACP session's identifier.
	id string
	// systemPrompt is whether the agent took the instructions as session/new's system prompt.
	systemPrompt bool
	// takesSystemPrompt is whether the agent offers session/new's system prompt, and instructions the
	// text the current session was given: the session's, or under a home the task's (HOME-2).
	takesSystemPrompt bool
	// loads and deletes are whether the agent continues and removes a session it kept.
	loads, deletes bool
	instructions   string
	// env is the environment of the task the agent was started for, which it and what it starts hold
	// in their own (ENV-1).
	env map[string]string
	// model is the model the agent runs on, empty for its own default, and modelOption the
	// identifier of the agent's model option, empty where it offers none (WMODEL-1).
	model, modelOption string
	// defaultModel is the model option's value when the agent started, empty where it named none.
	defaultModel string
}

// prepare makes the session's folder, its proxies and the agent's environment.
func (s *session) prepare() (err error) {
	// home is the session's own folder, where the gateway's configuration is written: not the
	// volume, which the Bot writes between tasks.
	home := filepath.Join(s.dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		return err
	}
	agentHome := home
	if s.spec.Home != nil && !s.spec.Model.UserLogin {
		// Under a home the agent's HOME is the volume's, with the Bot's other records (ADR 0059
		// decision 1).
		agentHome = filepath.Join(s.cfg.DefaultDir, ".home")
		if err := os.MkdirAll(agentHome, 0o700); err != nil {
			return err
		}
	}
	s.home = home
	if records := s.cfg.Profile.Records; records != "" && agentHome != home {
		// The agent keeps its sessions beside the configuration that is the adapter's, in the session's
		// own folder, so that part alone is the volume's and outlives the session.
		if err := os.MkdirAll(filepath.Join(agentHome, records), 0o700); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, records)), 0o700); err != nil {
			return err
		}
		if err := os.Symlink(filepath.Join(agentHome, records), filepath.Join(home, records)); err != nil {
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
		s.servers = append(s.servers, mcpServer{Type: "http", Name: t.Name, URL: p.URL() + "/", Headers: []header{}})
	}
	if s.servers == nil {
		s.servers = []mcpServer{}
	}
	env := []string{"PATH=" + os.Getenv("PATH")}
	env = append(env, s.cfg.Profile.Env...)
	if s.spec.Model.UserLogin {
		// The agent finds the user's login where the user set it up, in their home, and is given no
		// model credential or endpoint (MODEL-1).
		names := append([]string{"HOME", "USER", "LOGNAME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"}, s.cfg.Profile.LoginEnv...)
		for _, name := range names {
			if value := os.Getenv(name); value != "" {
				env = append(env, name+"="+value)
			}
		}
	} else {
		if s.model, err = harnessproxy.Start(s.spec.Model.BaseURL, s.spec.Model.KeyFile, "", false, s.cfg.Log); err != nil {
			return err
		}
		env = append(env, "HOME="+agentHome)
	}
	if s.cfg.Profile.ResultDirs != nil && lastOf(env, "XDG_DATA_HOME") == "" && lastOf(env, "HOME") != "" {
		// Named here, so that a task's environment does not move where results are saved.
		env = append(env, "XDG_DATA_HOME="+filepath.Join(lastOf(env, "HOME"), ".local", "share"))
	}
	s.pre = env

	return s.writeOwn()
}

// writeOwn writes the services' placeholders and the git identity in the session's folder and makes the
// end of the agent's environment, which names them. An agent starts from them written anew, so no run
// chooses what the next one's agent reads there.
func (s *session) writeOwn() error {
	var env []string
	// ch talks to codehub itself, with the connection's placeholder the egress gateway replaces (SVC-1).
	services, err := harnessproxy.ServiceEnv(s.dir, s.spec.Services)
	if err != nil {
		return err
	}
	env = append(env, services...)
	identity, err := agenthome.GitIdentity(s.dir, os.Getenv(agenthome.GitNameVariable))
	if err != nil {
		return err
	}
	env = append(env, identity...)
	s.post = append(append(env, harnessproxy.EgressEnv()...), s.cfg.Env...)

	return nil
}

// agentEnv is the agent's environment: the task's, then the session's with what the gateway's
// configuration adds, so a variable of the adapter's own of the same name wins: the last of a name is
// the one a process is given (ENV-1).
func (s *session) agentEnv(taskEnv map[string]string, gateway []string) []string {
	env := make([]string, 0, len(taskEnv)+len(s.pre)+len(gateway)+len(s.post))
	for _, name := range slices.Sorted(maps.Keys(taskEnv)) {
		env = append(env, name+"="+taskEnv[name])
	}
	env = append(env, s.pre...)
	env = append(env, s.cfg.Profile.fetchedEnv()...)
	env = append(env, gateway...)

	return append(env, s.post...)
}

// startAgent starts the agent and its ACP session: initialize, session/new and the choice of its
// model. An agent that cannot take the session is stopped, with the reason (ADR 0048 decision 2).
//
// The agent's environment is agentEnv's.
func (s *session) startAgent(ctx context.Context, taskEnv map[string]string, model string) (*agent, error) {
	var gateway []string
	if !s.spec.Model.UserLogin {
		// The gateway's configuration is written again at every start of the agent, so a Bot that
		// changed it cannot keep the change.
		added, err := s.cfg.Profile.Gateway(s.home, s.model.URL(), s.spec.Model.Name)
		if err != nil {
			return nil, err
		}
		gateway = added
	}
	if s.cfg.Profile.Fenced != nil && os.Getenv(fencedVariable) == "1" {
		added, err := s.cfg.Profile.Fenced(s.home)
		switch {
		case errors.Is(err, errUnfenced):
			s.cfg.Log.Warn("start the agent with its own sandbox", "error", err)
		case err != nil:
			return nil, err
		}
		gateway = append(gateway, added...)
	}
	if err := s.writeOwn(); err != nil {
		return nil, err
	}
	full := s.agentEnv(taskEnv, gateway)
	if s.spec.Model.UserLogin && s.cfg.Profile.Prepare != nil {
		if err := s.cfg.Profile.Prepare(full); err != nil {
			return nil, err
		}
	}
	a, err := spawn(s.cfg.Profile.command(), s.workingDir(), full, s.handle)
	if err != nil {
		return nil, err
	}
	// Held from here on, so that what one that does not take its session leaves is ended too.
	s.ran = a
	a.env = maps.Clone(taskEnv)
	if err := s.open(ctx, a, model); err != nil {
		a.stop()
		return nil, a.reason(err)
	}

	return a, nil
}

// spawn starts the agent of command in dir with env alone, handing what it sends to handle.
func spawn(command []string, dir string, env []string, handle func(a *agent, method string, params json.RawMessage) (any, *rpcError)) (*agent, error) {
	if len(command) == 0 {
		return nil, errors.New("the profile names no agent")
	}
	// exec says a missing folder is a missing program, so the folder is looked at first.
	if _, err := os.Stat(dir); err != nil {
		return nil, fmt.Errorf("the working directory: %w", err)
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	// The agent's own children, such as the harness an ACP agent drives, stop with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	a := &agent{cmd: cmd, mark: runleft.Mark(), stderr: &tail{}, exited: make(chan struct{})}
	cmd.Env = append(cmd.Env, a.mark)
	cmd.Stderr = a.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("the agent cannot start: %w", err)
	}
	a.stdin = stdin
	a.conn = newConn(stdout, stdin, func(method string, params json.RawMessage) (any, *rpcError) {
		return handle(a, method, params)
	})
	go func() {
		// The reader has seen the end of the agent's output before Wait closes the pipe.
		<-a.conn.done
		_ = cmd.Wait()
		close(a.exited)
	}()

	return a, nil
}

// Version asks profile's agent for its version, agentInfo's in its answer to initialize, and says
// "unknown" where it cannot. The agent is given the adapter's PATH and HOME and the profile's own
// variables alone, and is stopped once it has answered.
func Version(ctx context.Context, profile Profile) string {
	env := append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}, profile.Env...)
	env = append(env, profile.fetchedEnv()...)
	a, err := spawn(profile.command(), os.TempDir(), env, func(_ *agent, method string, _ json.RawMessage) (any, *rpcError) {
		return nil, &rpcError{Code: codeMethodNotFound, Message: "the client serves no " + method}
	})
	if err != nil {
		return "unknown"
	}
	defer a.stop()
	var init initializeResult
	err = a.conn.call(ctx, "initialize", initializeParams{
		ProtocolVersion: protocolVersion, ClientInfo: implementation{Name: "garam-bot", Version: v1alpha1.SpecRelease},
	}, &init)
	if err != nil || init.AgentInfo == nil || init.AgentInfo.Version == "" {
		return "unknown"
	}

	return init.AgentInfo.Version
}

// open speaks the ACP session's start to a: initialize, session/new, and the choice of model, the
// name of a task's model or of the session's.
func (s *session) open(ctx context.Context, a *agent, model string) error {
	var init initializeResult
	err := a.conn.call(ctx, "initialize", initializeParams{
		ProtocolVersion:    protocolVersion,
		ClientCapabilities: clientCapabilities{},
		ClientInfo:         implementation{Name: "garam-bot", Version: v1alpha1.SpecRelease},
	}, &init)
	if err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	if init.ProtocolVersion != protocolVersion {
		return fmt.Errorf("the agent speaks ACP version %d, and the bridge %d", init.ProtocolVersion, protocolVersion)
	}
	if len(s.spec.Tools) > 0 && !init.AgentCapabilities.MCPCapabilities.HTTP {
		return errors.New("the agent takes no MCP server over HTTP, which the session's tools are")
	}
	a.takesSystemPrompt = len(init.AgentCapabilities.SessionCapabilities.SystemPrompt) > 0
	a.loads, a.deletes = init.AgentCapabilities.LoadSession, len(init.AgentCapabilities.SessionCapabilities.Delete) > 0
	if s.spec.Home != nil {
		// A session is made for each task, in the task's worktree (Run).
		return nil
	}

	return s.newSession(ctx, a, s.workingDir(), s.spec.Instructions, model)
}

// newSession makes a's ACP session in dir with instructions as its system prompt where the agent
// takes one, and chooses model on it, the name of a task's model or of the session's. The agent's
// model option is the new session's own, so the choice is made again.
func (s *session) newSession(ctx context.Context, a *agent, dir, instructions, model string) error {
	params := newSessionParams{Cwd: dir, MCPServers: s.servers}
	a.systemPrompt, a.instructions, a.model = false, instructions, ""
	a.modelOption, a.defaultModel = "", ""
	if instructions != "" && a.takesSystemPrompt {
		params.SystemPrompt = &systemPrompt{Mode: "append", Content: []contentBlock{{Type: "text", Text: instructions}}}
		a.systemPrompt = true
	}
	var created newSessionResult
	if err := a.conn.call(ctx, "session/new", params, &created); err != nil {
		var refusal *rpcError
		if errors.As(err, &refusal) && refusal.Code == codeAuthRequired {
			return fmt.Errorf("the agent has no login to use: %w", err)
		}
		return fmt.Errorf("session/new: %w", err)
	}
	a.id = created.SessionID

	return s.chooseFrom(ctx, a, created, model)
}

// chooseFrom reads the model option of a session made or loaded, and has it run on model.
func (s *session) chooseFrom(ctx context.Context, a *agent, opened newSessionResult, model string) error {
	for _, option := range opened.ConfigOptions {
		if option.Category == "model" {
			a.modelOption, a.defaultModel = option.ID, option.CurrentValue
		}
	}

	return s.choose(ctx, a, model)
}

// choose has a run on model, or on the agent's own default where model is empty: the value its model
// option held at the start, which the agent names in session/new.
func (s *session) choose(ctx context.Context, a *agent, model string) error {
	if model == "" {
		if a.model == "" {
			return nil
		}
		model = a.defaultModel
		if model == "" {
			return errors.New("the agent named no default model to return to")
		}
	}
	if a.modelOption == "" {
		return fmt.Errorf("the agent offers no model to choose, and the session names %s", model)
	}
	err := a.conn.call(ctx, "session/set_config_option", setConfigOptionParams{SessionID: a.id, ConfigID: a.modelOption, Value: model}, nil)
	if err != nil {
		return fmt.Errorf("choose the model %s: %w", model, err)
	}
	a.model = model
	if model == a.defaultModel {
		a.model = ""
	}

	return nil
}

// configFolder is where the Bot's declared config files are written: the session's own folder for
// the agent's configuration, and none where the profile names none or the agent uses the user's login
// (Check refuses config files there).
func (s *session) configFolder() agenthome.ConfigFolder {
	folder := agenthome.ConfigFolder{Harness: s.cfg.Profile.Harness}
	if s.cfg.Profile.ConfigDir != nil && !s.spec.Model.UserLogin {
		folder.Dir = s.cfg.Profile.ConfigDir(s.home)
	}

	return folder
}

func (s *session) workingDir() string {
	if s.spec.WorkingDir != "" {
		return s.spec.WorkingDir
	}

	return s.cfg.DefaultDir
}

// Run gives the agent the task as one session/prompt, starting the agent again where the last one
// exited, or was started for another environment than the task's: an agent's environment is fixed
// when it starts, so a task's is given by starting one (ENV-1), and a variable taken back leaves with
// the agent that held it.
func (s *session) Run(ctx context.Context, task v1alpha1.TaskRequest, emit func(v1alpha1.Event)) (v1alpha1.Outcome, string) {
	defer harnessproxy.BeginRun(s.tools)()
	outcome, reason := s.run(ctx, task, emit)

	// A reason is shown in the chat, and may hold what the agent printed.
	return outcome, harnessproxy.Redact(reason)
}

// run is Run before its reason is redacted.
func (s *session) run(ctx context.Context, task v1alpha1.TaskRequest, emit func(v1alpha1.Event)) (v1alpha1.Outcome, string) {
	s.mu.Lock()
	a := s.agent
	s.mu.Unlock()
	model := cmp.Or(task.Model, s.spec.Model.Name)
	// Under a home each task starts the agent again: it reads the gateway's configuration at its
	// start, which is written afresh then, so a Bot cannot keep a change to it, and the session is
	// made new for the task (HOME-2).
	if a != nil && !a.hasExited() && (s.spec.Home != nil || !maps.Equal(a.env, task.Environment) || (s.spec.Home == nil && model == "" && a.model != "" && a.defaultModel == "")) {
		a.stop()
		a = nil
	}
	if a != nil && !a.hasExited() && s.spec.Home == nil && model != a.model {
		// A model is chosen on the agent already running, and its default is chosen again to take one
		// back. An agent that names no default is started again above (WMODEL-1).
		change, cancel := context.WithTimeout(ctx, s.cfg.StartTimeout)
		err := s.choose(change, a, model)
		cancel()
		if err != nil {
			return v1alpha1.OutcomeFailed, err.Error()
		}
	}
	if a == nil || a.hasExited() {
		start, cancel := context.WithTimeout(ctx, s.cfg.StartTimeout)
		started, err := s.startAgent(start, task.Environment, model)
		cancel()
		if err != nil {
			caused(ctx, err)
			return v1alpha1.OutcomeFailed, err.Error()
		}
		s.mu.Lock()
		s.agent, a = started, started
		s.mu.Unlock()
	}

	s.ran = a

	if s.spec.Home != nil {
		// Each task is a new conversation in its own worktree, from the SOUL, the instructions and
		// the memory (HOME-2). The definition's config files are the claude harness's own, so the
		// agent's configuration folder is the session's own, which the gateway points it at, and the
		// definition's config files are written there, replacing each root whole.
		var made agenthome.Task
		var err error
		if task.Conversation != "" {
			made, err = agenthome.PrepareConversation(s.cfg.DefaultDir, s.configFolder(), s.spec.Home, task.ID, s.conversation(task.Conversation))
		} else {
			made, err = agenthome.Prepare(s.cfg.DefaultDir, s.configFolder(), s.spec.Home, task.ID)
		}
		if err != nil {
			return v1alpha1.OutcomeFailed, "the home cannot be made ready: " + err.Error()
		}
		open, cancel := context.WithTimeout(ctx, s.cfg.StartTimeout)
		if task.Conversation != "" {
			task.Input, emit, err = s.openConversation(open, a, task, made, model, emit)
		} else {
			err = s.newSession(open, a, made.Dir, made.Prompt, model)
		}
		cancel()
		if err != nil {
			caused(ctx, err)
			return v1alpha1.OutcomeFailed, err.Error()
		}
		// Before the prompt: what is not recorded here cannot be removed later.
		if err := agenthome.KeepRunSession(s.cfg.DefaultDir, task.ID, a.id); err != nil {
			s.cfg.Log.Error("a task's session was not recorded; forgetting the task leaves it", "task", task.ID, "error", err)
		}
	}

	// However the task ends, nothing it detached outlives it.
	defer func() { _ = a.endLeft() }()

	s.mu.Lock()
	s.emit, s.steps, s.order = emit, map[string]*step{}, nil
	s.text.Reset()
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.unfinished()
		s.flush()
		s.emit = nil
		s.mu.Unlock()
	}()

	var result promptResult
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		err = a.conn.call(context.Background(), "session/prompt", promptParams{SessionID: a.id, Prompt: s.prompt(a, task)}, &result)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		until := time.Now().Add(loginrenewal.Limit)
		loginrenewal.Wait(context.Background(), until)
		_ = a.conn.notify("session/cancel", cancelParams{SessionID: a.id})
		select {
		case <-done:
		case <-time.After(cancelGrace):
			a.stopBy(until)
			<-done
		}
		return v1alpha1.OutcomeStopped, "stopped by the caller"
	}
	if err != nil {
		if errors.Is(err, errExited) {
			a.stop()
			return v1alpha1.OutcomeFailed, a.reason(err).Error()
		}
		caused(ctx, err)
		return v1alpha1.OutcomeFailed, "the agent refused the prompt: " + err.Error()
	}

	return outcomeOf(result.StopReason)
}

// caused says that the credential was refused where err is the agent asking for a login, which is what
// a key its provider does not take leaves it with (EVT-4).
func caused(ctx context.Context, err error) {
	if answered := (*rpcError)(nil); errors.As(err, &answered) && answered.Code == codeAuthRequired {
		agentserver.Caused(ctx, v1alpha1.CauseCredentialRefused)
	}
}

// prompt is the task's inputs as text blocks, after the instructions where the agent did not take
// them as its system prompt (ADR 0048 decision 3).
func (s *session) prompt(a *agent, task v1alpha1.TaskRequest) []contentBlock {
	blocks := make([]contentBlock, 0, len(task.Input)+1)
	if a.instructions != "" && !a.systemPrompt {
		blocks = append(blocks, contentBlock{Type: "text", Text: a.instructions})
	}
	for _, in := range task.Input {
		text := in.Text
		if in.From != "" {
			text = "From " + in.From + ":\n" + in.Text
		}
		blocks = append(blocks, contentBlock{Type: "text", Text: text})
	}

	return blocks
}

// outcomeOf maps a prompt's stopReason to how the task ended (ADR 0048 decision 3).
func outcomeOf(stopReason string) (v1alpha1.Outcome, string) {
	switch stopReason {
	case "end_turn":
		return v1alpha1.OutcomeCompleted, ""
	case "cancelled":
		return v1alpha1.OutcomeStopped, "the agent cancelled the turn"
	default:
		return v1alpha1.OutcomeFailed, "the agent stopped: " + stopReason
	}
}

// handle answers what agent a sends: its session's updates, reported for the running task, and its
// permission requests. It serves no file or terminal method, as the bridge advertises neither.
func (s *session) handle(a *agent, method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "session/update":
		var n sessionNotification
		if err := json.Unmarshal(params, &n); err == nil {
			s.update(a, n)
		}
		return nil, nil
	case "session/request_permission":
		var p permissionParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &rpcError{Code: -32602, Message: "the request's params cannot be read"}
		}
		return permissionResult{Outcome: choose(p.Options)}, nil
	}

	return nil, &rpcError{Code: codeMethodNotFound, Message: "the client serves no " + method}
}

// choose allows a tool call once, as the workspace is the sandbox and a bot's tool permissions are
// enforced at its tool proxy, and rejects it once where the agent offers no such option
// (ADR 0048 decision 4).
func choose(options []permissionOption) permissionOutcome {
	for _, kind := range []string{"allow_once", "reject_once"} {
		for _, o := range options {
			if o.Kind == kind {
				return permissionOutcome{Outcome: "selected", OptionID: o.OptionID}
			}
		}
	}

	return permissionOutcome{Outcome: "cancelled"}
}

// update reports one of a's updates for the running task: message chunks joined into one message
// event per run of them, a tool call, and the result that ends it (ADR 0048 decision 3). An update
// of another session, or between tasks, is not reported.
func (s *session) update(a *agent, n sessionNotification) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.emit == nil || s.agent != a || n.SessionID != a.id {
		return
	}
	u := n.Update
	switch u.SessionUpdate {
	case updateMessageChunk:
		var block contentBlock
		if json.Unmarshal(u.Content, &block) == nil && block.Type == "text" {
			s.text.WriteString(block.Text)
		}
	case updateToolCall:
		s.begin(u)
	case updateToolCallUpdate:
		s.advance(u)
	}
}

// ResultDirs is where the agent saves what a call answered too large for its model (STEP-2), none
// where the profile does not know.
func (s *session) ResultDirs() []string {
	if s.cfg.Profile.ResultDirs == nil {
		return nil
	}

	return s.cfg.Profile.ResultDirs(s.agentEnv(nil, nil))
}

// flush reports the run of message chunks as one message event. s.mu is held.
func (s *session) flush() {
	if s.emit != nil && s.text.Len() > 0 {
		s.emit(v1alpha1.Event{Type: v1alpha1.EventMessage, Text: s.text.String()})
	}
	s.text.Reset()
}

// input is a tool call's rawInput as the event carries it, none where the agent gave none.
func input(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}

	return raw
}

// splitTool reads an MCP tool's name of the form mcp__<server>__<tool>; any other name is a tool of
// the agent's own, whose server is empty.
func splitTool(name string) (server, tool string) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return "", name
	}
	server, tool, ok = strings.Cut(rest, "__")
	if !ok {
		return "", name
	}

	return server, tool
}

// Close stops the agent, closes the session's proxies and removes its files.
func (s *session) Close() {
	s.mu.Lock()
	a := s.agent
	s.agent = nil
	s.mu.Unlock()
	if a != nil {
		a.stop()
	}
	if s.model != nil {
		s.model.Close()
	}
	for _, p := range s.tools {
		p.Close()
	}
	_ = os.RemoveAll(s.dir)
}

func (a *agent) hasExited() bool {
	select {
	case <-a.exited:
		return true
	default:
		return false
	}
}

// stop closes the agent's input, which ends an ACP agent, and stops its process group where it has
// not exited within cancelGrace.
//
// An agent that is renewing its login ends once it has.
func (a *agent) stop() { a.stopBy(time.Now().Add(loginrenewal.Limit)) }

// stopBy is stop, which waits for a renewal until then at most.
func (a *agent) stopBy(until time.Time) {
	defer func() { _ = a.endLeft() }()
	select {
	case <-a.exited:
	default:
		loginrenewal.Wait(context.Background(), until)
	}
	_ = a.stdin.Close()
	select {
	case <-a.exited:
		return
	case <-time.After(cancelGrace):
	}
	_ = syscall.Kill(-a.cmd.Process.Pid, syscall.SIGKILL)
	<-a.exited
}

// EndLeft implements agentserver.Ender. Under a home each task has an agent of its own, which ends
// with it, and otherwise the agent stays for the next.
func (s *session) EndLeft() error {
	a := s.ran
	if a == nil {
		return nil
	}
	if s.spec.Home != nil {
		a.stop()
	}

	return a.endLeft()
}

// endLeft ends what the agent's tasks left running and answers what of it is left, as runleft.End does: once
// the agent has ended, every process of it, and while it runs, those it no longer holds, so that its
// tool servers and what it still waits for go on.
func (a *agent) endLeft() error {
	keep := a.cmd.Process.Pid
	if a.hasExited() {
		keep = 0
	}
	defer runleft.Reap(keep)

	return runleft.End(a.mark, keep)
}

// reason is err with what the agent last wrote to its error output, where it exited.
func (a *agent) reason(err error) error {
	if !errors.Is(err, errExited) {
		return err
	}
	<-a.exited
	if t := a.stderr.String(); t != "" {
		return fmt.Errorf("%w: %s", err, t)
	}

	return err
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
