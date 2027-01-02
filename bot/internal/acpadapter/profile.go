package acpadapter

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"

	"github.com/garamsh/garam/bot/api/engineprograms"
)

// Profile is how the bridge runs one harness's ACP agent (ADR 0048 decision 2): its command, and
// how it is pointed at the model.
type Profile struct {
	// Harness is the name Info answers, which a Bot's spec.agent.harness names.
	Harness string
	// Command is the agent's executable, found on PATH where it names no folder, and its arguments.
	Command []string
	// Env is added to the agent's environment whichever way it reaches its model.
	Env []string
	// LoginEnv names variables of the adapter's own environment passed on to the agent where it uses
	// the user's login (MODEL-1), beside HOME, USER, LOGNAME and the XDG base directories: where the
	// agent keeps its login when the user moved it.
	LoginEnv []string
	// Gateway points the agent at the egress gateway's listener through the loopback proxy at base, writing what
	// it needs under home, the session's own folder, which the adapter writes again at each start of
	// the agent, and answers the
	// variables it adds to the agent's environment. Nothing it writes or answers is a credential:
	// the key it gives the agent is placeholderKey, which the proxy replaces. Nil, the agent cannot
	// be pointed at a base URL, and a session through the gateway is refused (MODEL-1).
	Gateway func(home, base, model string) ([]string, error)
	// ConfigDir is the agent's configuration folder under home, the session's own folder, where a
	// Bot's declared config files are written at each task's start, replacing each root of
	// v1alpha1.HomeConfigRoots for Harness whole. It is the folder Gateway points the agent at, and
	// so is not the volume's, which the Bot keeps. Nil, the agent has no folder of the Bot's own, and
	// a session with config files is refused (ADR 0074 decision 4).
	ConfigDir func(home string) string
	// Fenced answers the variables that have the agent leave its own
	// sandbox off, writing what it needs under home as Gateway does. It
	// is asked for only where the place says the agent runs inside a
	// sandbox of its own (guest.FencedVariable), which the agent's cannot
	// be made inside. Nil, the agent is left as it is.
	Fenced func(home string) ([]string, error)
	// Records is the folder the agent keeps its sessions in, relative to the session's own folder, where
	// that is the folder Gateway points it at. Under a home it is the volume's, so a conversation
	// outlives the session (interface 2's CONV-1). Empty, the agent keeps them in its HOME.
	Records string
	// Prepare makes the agent read the user's login the daemon seeded in the agent's home, before the
	// agent starts, with the environment the agent is given. Nil, the agent reads the login where the
	// daemon wrote it. Its error carries no part of a credential.
	Prepare func(env []string) error
	// Kinds is what each of the agent's own tools does, by its name (STEP-1). A tool not named here is
	// of the kind other.
	Kinds map[string]v1alpha1.ToolKind
	// TitledTools says a call with no name carries the tool's name as its first title.
	TitledTools bool
	// WholeOutput says a running call's content is all the output so far.
	WholeOutput bool
	// ResultDirs are the directories the agent saves a large result in, of the environment it is
	// given. Nil, they are not known.
	ResultDirs func(env []string) []string
	// ServerNamedTools says the agent names a tool of an MCP server <server>_<tool>, with no mark of
	// its own that it is one (STEP-1).
	ServerNamedTools bool
}

// placeholderKey is what the agent is given as its API key through the gateway. The proxy replaces
// it with the model token, so it is not a secret.
const placeholderKey = "garam-bot-proxy"

// keyEnv is the variable the agent reads the placeholder key from, where its configuration names
// the variable rather than the key.
const keyEnv = "GARAM_MODEL_KEY"

// Profiles are the harnesses the bridge runs, by name (garam#2477).
var Profiles = map[string]Profile{
	"codex":       codex,
	"opencode":    opencode,
	"antigravity": antigravity,
}

// command is the profile's Command, and for Codex in a sandbox that names a fetched codex-acp, that
// script under the Node fetched with it.
func (p Profile) command() []string {
	script := os.Getenv(engineprograms.CodexACPScriptVariable)
	if p.Harness == codex.Harness && script != "" {
		return []string{os.Getenv(engineprograms.CodexACPRunnerVariable), script}
	}
	return p.Command
}

// fetchedEnv are the variables the profile's agent needs where it was fetched: codex-acp then has no
// Codex beside it and is named one. Fenced, which comes after, names its own starter of it.
func (p Profile) fetchedEnv() []string {
	if fetched := os.Getenv(engineprograms.CodexVariable); p.Harness == codex.Harness && fetched != "" {
		return []string{"CODEX_PATH=" + fetched}
	}
	return nil
}

// codexHome is the CODEX_HOME of a session through the gateway.
func codexHome(home string) string { return filepath.Join(home, ".codex") }

// opencodeConfigDir is the OPENCODE_CONFIG_DIR of a session through the gateway, beside opencode.json.
func opencodeConfigDir(home string) string { return filepath.Join(home, "opencode") }

// codex is Codex through @agentclientprotocol/codex-acp. Through the gateway, its configuration
// names a provider of OpenAI's Responses API at the proxy, its key read from keyEnv.
var codex = Profile{
	Harness:   "codex",
	Command:   []string{"codex-acp"},
	LoginEnv:  []string{"CODEX_HOME"},
	Kinds:     codexKinds,
	ConfigDir: codexHome,
	Records:   ".codex/sessions",
	Fenced:    codexFenced,
	Gateway: func(home, base, _ string) ([]string, error) {
		dir := codexHome(home)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		config := strings.Join([]string{
			`model_provider = "garam"`,
			`[model_providers.garam]`,
			`name = "garam model gateway"`,
			`base_url = ` + strconv.Quote(base+"/v1"),
			`env_key = "` + keyEnv + `"`,
			`wire_api = "responses"`,
			"",
		}, "\n")
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(config), 0o600); err != nil {
			return nil, err
		}
		return []string{"CODEX_HOME=" + dir, keyEnv + "=" + placeholderKey}, nil
	},
}

// opencode is opencode's own `opencode acp`. Through the gateway, its configuration enables the one
// provider model.name names, provider/model, with its base URL at the proxy, and no project's
// configuration is read, since one could name another provider (MODEL-1).
var opencode = Profile{
	Harness:          "opencode",
	ServerNamedTools: true,
	Kinds:            opencodeKinds,
	TitledTools:      true,
	WholeOutput:      true,
	ResultDirs:       opencodeResultDirs,
	Command:          []string{"opencode", "acp"},
	Prepare:          prepareOpencodeLogin,
	ConfigDir:        opencodeConfigDir,
	Env:              []string{"OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_MODELS_FETCH=1", "OPENCODE_DISABLE_LSP_DOWNLOAD=1"},
	Gateway: func(home, base, model string) ([]string, error) {
		provider, _, ok := strings.Cut(model, "/")
		if !ok || provider == "" {
			return nil, errors.New("opencode through the model gateway needs model.name as provider/model, which names the provider the gateway speaks")
		}
		config, err := json.Marshal(map[string]any{
			"model":             model,
			"enabled_providers": []string{provider},
			"provider":          map[string]any{provider: map[string]any{"options": map[string]string{"baseURL": base + "/v1", "apiKey": placeholderKey}}},
			"autoupdate":        false,
			"share":             "disabled",
		})
		if err != nil {
			return nil, err
		}
		path := filepath.Join(home, "opencode.json")
		if err := os.WriteFile(path, config, 0o600); err != nil {
			return nil, err
		}
		return []string{"OPENCODE_CONFIG=" + path, "OPENCODE_CONFIG_DIR=" + opencodeConfigDir(home), "OPENCODE_DISABLE_PROJECT_CONFIG=1"}, nil
	},
}

// antigravity is Google Antigravity's CLI, `agy acp`, which takes the MCP servers a client gives it
// over HTTP only with a process per session. It signs in with a Google login alone and cannot be
// pointed at a base URL, so it runs only with the user's login.
var antigravity = Profile{
	Harness: "antigravity",
	Command: []string{"agy", "acp", "--process-per-session"},
}

// opencodeLogin is the file of the user's opencode login the daemon seeds, below the agent's home
// (bot ADR 0068): the output of `opencode auth export`.
const opencodeLogin = ".local/share/opencode/auth.json"

// prepareOpencodeLogin has opencode hold the login the daemon seeded. opencode keeps its credentials
// in a database of its own and skips an `auth import` entry it already holds, so each seeded
// credential is removed first, and the seeded file is imported: a login the daemon refreshed since
// the last start replaces the old one. Only opencode's own export and import commands are used.
func prepareOpencodeLogin(env []string) error {
	home, path := "", ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			home = v
		}
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	file := filepath.Join(home, opencodeLogin)
	raw, err := os.ReadFile(file) //nolint:gosec // the daemon seeds the file in the agent's own home
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("the seeded opencode login cannot be read")
	}
	var entries []struct {
		ID            string `json:"id"`
		IntegrationID string `json:"integrationID"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return errors.New("the seeded opencode login is not an export of opencode's")
	}
	// The agent is looked up on the PATH it is given, which is not the adapter's own.
	program := "opencode"
	for _, dir := range filepath.SplitList(path) {
		if info, err := os.Stat(filepath.Join(dir, program)); err == nil && !info.IsDir() {
			program = filepath.Join(dir, program)
			break
		}
	}
	run := func(args ...string) error {
		cmd := exec.Command(program, append(args, "--standalone")...)
		cmd.Env = env
		cmd.Dir = home
		return cmd.Run()
	}
	for _, e := range entries {
		// A credential the agent does not hold yet is no failure.
		_ = run("auth", "logout", e.IntegrationID, e.ID)
	}
	if err := run("auth", "import", file); err != nil {
		return errors.New("opencode did not take the seeded login")
	}

	return nil
}
