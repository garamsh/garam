package v1alpha1_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

func valid() v1alpha1.SessionSpec {
	return v1alpha1.SessionSpec{
		Bot:   v1alpha1.Bot{Name: "mira"},
		Model: v1alpha1.Model{BaseURL: "http://egress.example", KeyFile: "/run/garam-bot/model/key"},
		Tools: []v1alpha1.Tool{{Name: "memory", URL: "http://127.0.0.1:7701/mcp", TokenFile: "/run/garam-bot/tools/memory"}},
	}
}

func codehub() v1alpha1.Service {
	return v1alpha1.Service{
		Name: v1alpha1.ServiceCodehub, URL: "https://codehub.example", Placeholder: "{{connection:codehub}}",
	}
}

func TestCheckPresented_SVC2(t *testing.T) {
	spec := valid()
	spec.Services = []v1alpha1.Service{codehub()}
	require.NoError(t, v1alpha1.CheckPresented(spec, []string{v1alpha1.ServiceCodehub}), "control: a presented service")
	require.NoError(t, v1alpha1.CheckPresented(valid(), nil), "control: no service named")
	assert.Error(t, v1alpha1.CheckPresented(spec, nil), "a service the adapter does not present")
}

func TestCheckSession_SES1(t *testing.T) {
	require.NoError(t, v1alpha1.CheckSession("s", valid())) // control
	served := valid()
	served.Services = []v1alpha1.Service{codehub()}
	require.NoError(t, v1alpha1.CheckSession("s", served), "control: codehub")
	trusted := valid()
	trusted.Tools[0].URL, trusted.Tools[0].TrustFile = "https://tools.example/memory", "/run/garam-bot/tools/memory/trust.pem"
	require.NoError(t, v1alpha1.CheckSession("s", trusted), "control: a trust file for an https tool")
	login := valid()
	login.Model = v1alpha1.Model{UserLogin: true, Name: "a-model"}
	require.NoError(t, v1alpha1.CheckSession("s", login), "control: the user's login without a gateway")
	https := valid()
	https.Model.BaseURL = "https://egress.example"
	require.NoError(t, v1alpha1.CheckSession("s", https), "control: an https listener")
	socket := valid()
	socket.Tools[0].URL, socket.Tools[0].Socket = "", "/run/garam-tools/memory"
	require.NoError(t, v1alpha1.CheckSession("s", socket), "control: a tool named by its socket")
	assert.Error(t, v1alpha1.CheckSession("S", valid()), "an identifier that is not a DNS label")
	for name, change := range map[string]func(*v1alpha1.SessionSpec){
		"the user's login with a gateway URL": func(s *v1alpha1.SessionSpec) {
			s.Model = v1alpha1.Model{UserLogin: true, BaseURL: "http://egress.example"}
		},
		"the user's login with a key file": func(s *v1alpha1.SessionSpec) {
			s.Model = v1alpha1.Model{UserLogin: true, KeyFile: "/run/garam-bot/model/key"}
		},
		"no model gateway":      func(s *v1alpha1.SessionSpec) { s.Model = v1alpha1.Model{} },
		"no bot name":           func(s *v1alpha1.SessionSpec) { s.Bot.Name = "" },
		"a relative model URL":  func(s *v1alpha1.SessionSpec) { s.Model.BaseURL = "/v1" },
		"a model URL of ftp":    func(s *v1alpha1.SessionSpec) { s.Model.BaseURL = "ftp://egress.example" },
		"no key file":           func(s *v1alpha1.SessionSpec) { s.Model.KeyFile = "" },
		"a relative key file":   func(s *v1alpha1.SessionSpec) { s.Model.KeyFile = "key" },
		"an unclean key file":   func(s *v1alpha1.SessionSpec) { s.Model.KeyFile = "/run/garam-bot/../key" },
		"an unclean token file": func(s *v1alpha1.SessionSpec) { s.Tools[0].TokenFile = "/run/../token" },
		"a relative tool trust file": func(s *v1alpha1.SessionSpec) {
			s.Tools[0].URL, s.Tools[0].TrustFile = "https://tools.example/memory", "trust.pem"
		},
		"a tool trust file for http":   func(s *v1alpha1.SessionSpec) { s.Tools[0].TrustFile = "/run/garam-bot/tools/memory/trust.pem" },
		"a tool without a name":        func(s *v1alpha1.SessionSpec) { s.Tools[0].Name = "" },
		"a tool repeated":              func(s *v1alpha1.SessionSpec) { s.Tools = append(s.Tools, s.Tools[0]) },
		"a tool of a url and a socket": func(s *v1alpha1.SessionSpec) { s.Tools[0].Socket = "/run/garam-tools/memory" },
		"a relative tool socket": func(s *v1alpha1.SessionSpec) {
			s.Tools[0].URL, s.Tools[0].Socket = "", "garam-tools/memory"
		},
		"an unclean tool socket": func(s *v1alpha1.SessionSpec) {
			s.Tools[0].URL, s.Tools[0].Socket = "", "/run/garam-tools/../memory"
		},
		"a socket tool's relative token file": func(s *v1alpha1.SessionSpec) {
			s.Tools[0].URL, s.Tools[0].Socket, s.Tools[0].TokenFile = "", "/run/garam-tools/memory", "token"
		},
		"a socket tool's trust file": func(s *v1alpha1.SessionSpec) {
			s.Tools[0].URL, s.Tools[0].Socket = "", "/run/garam-tools/memory"
			s.Tools[0].TrustFile = "/run/garam-bot/tools/memory/trust.pem"
		},
		"a relative working dir": func(s *v1alpha1.SessionSpec) { s.WorkingDir = "work" },
		"a service of no name in the release": func(s *v1alpha1.SessionSpec) {
			s.Services = []v1alpha1.Service{codehub()}
			s.Services[0].Name = "gitea"
		},
		"a service repeated": func(s *v1alpha1.SessionSpec) { s.Services = []v1alpha1.Service{codehub(), codehub()} },
		"a service with no placeholder": func(s *v1alpha1.SessionSpec) {
			s.Services = []v1alpha1.Service{codehub()}
			s.Services[0].Placeholder = ""
		},
		"a service placeholder with a space": func(s *v1alpha1.SessionSpec) {
			s.Services = []v1alpha1.Service{codehub()}
			s.Services[0].Placeholder = "{{connection: codehub}}"
		},
		"a service URL of http": func(s *v1alpha1.SessionSpec) {
			s.Services = []v1alpha1.Service{codehub()}
			s.Services[0].URL = "http://codehub.example"
		},
	} {
		spec := valid()
		change(&spec)
		assert.Error(t, v1alpha1.CheckSession("s", spec), name)
	}
}

func TestTaskRequestCheck_TASK1(t *testing.T) {
	ok := v1alpha1.TaskRequest{ID: "task-1.a_b", Input: []v1alpha1.Input{{Text: "hi"}}}
	require.NoError(t, ok.Check()) // control
	assert.Error(t, v1alpha1.TaskRequest{ID: "a/b", Input: ok.Input}.Check(), "an identifier with a slash")
	assert.Error(t, v1alpha1.TaskRequest{ID: "a"}.Check(), "no input")
}

func TestReservedEnvironmentName_ENV1(t *testing.T) {
	for _, name := range []string{
		"ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CONFIG_DIR", "GARAM_TOKEN", "CH_SERVER",
		"HTTP_PROXY", "https_proxy", "NO_PROXY", "ALL_PROXY", "LD_PRELOAD", "LD_LIBRARY_PATH", "NODE_OPTIONS", "BASH_ENV", "ENV",
		"PATH", "HOME", "USER", "LOGNAME", "SHELL", "TMPDIR",
		// The loader and interpreter hooks ADR 0087 adds.
		"LD_AUDIT", "LD_BIND_NOT", "DYLD_INSERT_LIBRARIES", "PYTHONPATH", "PYTHONSTARTUP", "PYTHONHOME",
		"GIT_SSH_COMMAND", "GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_EXEC_PATH", "PERL5OPT", "PERL5LIB", "RUBYOPT",
		"NODE_PATH", "JAVA_TOOL_OPTIONS", "GCONV_PATH", "SHELLOPTS", "PS4", "EDITOR", "PAGER", "XDG_CONFIG_HOME",
		"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS", "npm_config_registry", "NPM_CONFIG_USERCONFIG", "SSH_AUTH_SOCK",
	} {
		assert.True(t, v1alpha1.ReservedEnvironmentName(name), name)
		err := v1alpha1.CheckEnvironment(map[string]string{name: "secret-value"})
		require.Error(t, err, name)
		assert.NotContains(t, err.Error(), "secret-value")
	}
	for _, name := range []string{"API_KEY", "OPENAI_API_KEY", "ENVIRONMENT", "PATHS", "MY_HOME", "PROXY_URL", "anthropic_key", "CHROME",
		"GITHUB_TOKEN", "GITLAB_TOKEN", "OLD_PATH", "MY_PYTHONPATH", "NPM_TOKEN", "LDAP_PASSWORD"} {
		assert.False(t, v1alpha1.ReservedEnvironmentName(name), name)
		assert.NoError(t, v1alpha1.CheckEnvironment(map[string]string{name: "v"}), name)
	}
}

func TestCheckSession_MODEL1Cloud(t *testing.T) {
	spec := func(url string, cloud v1alpha1.Cloud) v1alpha1.SessionSpec {
		return v1alpha1.SessionSpec{
			Bot:   v1alpha1.Bot{Name: "ada"},
			Model: v1alpha1.Model{BaseURL: url, KeyFile: "/run/garam-bot/model/key", Cloud: &cloud},
		}
	}
	bedrock := v1alpha1.Cloud{API: v1alpha1.CloudBedrock, Region: "eu-west-1"}
	vertex := v1alpha1.Cloud{API: v1alpha1.CloudVertex, Region: "global", Project: "our-project"}
	for _, cloud := range []v1alpha1.Cloud{bedrock, vertex} {
		require.NoError(t, v1alpha1.CheckSession("s", spec("https://cloud.example", cloud)))
		require.Error(t, v1alpha1.CheckSession("s", spec("http://cloud.example", cloud)), "no TLS")
	}
	for name, cloud := range map[string]v1alpha1.Cloud{
		"no form":             {Region: "eu-west-1"},
		"another form":        {API: "other", Region: "eu-west-1"},
		"no region":           {API: v1alpha1.CloudBedrock},
		"a region of a path":  {API: v1alpha1.CloudBedrock, Region: "eu/west"},
		"bedrock's project":   {API: v1alpha1.CloudBedrock, Region: "eu-west-1", Project: "our-project"},
		"vertex's no project": {API: v1alpha1.CloudVertex, Region: "global"},
	} {
		require.Error(t, v1alpha1.CheckSession("s", spec("https://cloud.example", cloud)), name)
	}
	require.Error(t, v1alpha1.CheckSession("s", v1alpha1.SessionSpec{Bot: v1alpha1.Bot{Name: "ada"}, Model: v1alpha1.Model{UserLogin: true, Cloud: &bedrock}}))
}

func TestCheckSession_HOME1(t *testing.T) {
	home := func(files ...v1alpha1.HomeFile) v1alpha1.SessionSpec {
		spec := valid()
		spec.Home = &v1alpha1.Home{Soul: "I am Mira.", Instructions: "Be brief.", Config: files}
		return spec
	}
	file := func(path string) v1alpha1.HomeFile { return v1alpha1.HomeFile{Path: path, Content: "x"} }

	require.NoError(t, v1alpha1.CheckSession("one", home()), "control: a home with no config")
	require.NoError(t, v1alpha1.CheckSession("one", home(file("settings.json"), file("CLAUDE.md"), file("skills/tidy/SKILL.md"), file("agents/a.md"), file("commands/c.md"))))

	withDir := home()
	withDir.WorkingDir = "/workspace"
	assert.Error(t, v1alpha1.CheckSession("one", withDir), "a home and a working directory")
	withInstructions := home()
	withInstructions.Instructions = "again"
	assert.Error(t, v1alpha1.CheckSession("one", withInstructions), "a home and instructions of the session's own")

	for _, path := range []string{"", "/settings.json", "../settings.json", "skills/../../x", "skills//a", "./settings.json", "commands/"} {
		assert.Error(t, v1alpha1.CheckSession("one", home(file(path))), "path %q", path)
	}
	assert.Error(t, v1alpha1.CheckSession("one", home(file("settings.json"), file("settings.json"))), "a repeated path")
}

func TestHomeCheckConfig_HOME1PerHarness(t *testing.T) {
	config := func(paths ...string) *v1alpha1.Home {
		h := &v1alpha1.Home{}
		for _, p := range paths {
			h.Config = append(h.Config, v1alpha1.HomeFile{Path: p, Content: "x"})
		}
		return h
	}
	accepted := map[string][]string{
		"claude-code": {"settings.json", "CLAUDE.md", "skills/tidy/SKILL.md", "agents/a.md", "commands/c.md"},
		"codex":       {"AGENTS.md", "skills/tidy/SKILL.md"},
		"opencode":    {"agents/a.md", "commands/c.md"},
	}
	for harness, paths := range accepted {
		require.NoError(t, config(paths...).CheckConfig(harness), harness)
	}
	refused := map[string][]string{
		"claude-code": {"other.json", "skills", "settings.json/x", "CLAUDE.md/x", ".claude.json", "AGENTS.md"},
		"codex":       {"config.toml", "auth.json", "skills", "AGENTS.md/x", "settings.json", "sessions/a"},
		"opencode":    {"opencode.json", "AGENTS.md", "skills/a/SKILL.md", "agents", "settings.json"},
		"antigravity": {"settings.json", "AGENTS.md"},
	}
	for harness, paths := range refused {
		for _, p := range paths {
			assert.Error(t, config(p).CheckConfig(harness), "%s: %q", harness, p)
		}
	}
	assert.NoError(t, config().CheckConfig("antigravity"), "a harness with no roots takes a home without config")
	for _, p := range []string{"skills/../../x", "skills//a", "./AGENTS.md", "/AGENTS.md", "skills/a/../b", "../AGENTS.md"} {
		assert.Error(t, config(p).CheckConfig("codex"), "unclean: %q", p)
	}
	var none *v1alpha1.Home
	assert.NoError(t, none.CheckConfig("codex"), "no home")
}

func TestTaskCheckHome_HOME3(t *testing.T) {
	task := func(id string) v1alpha1.TaskRequest {
		return v1alpha1.TaskRequest{ID: id, Input: []v1alpha1.Input{{Text: "go"}}}
	}
	for _, id := range []string{"t1", "msg-0192", "a.b", "a_b", "x.lockx", "a-b-"} {
		require.NoError(t, task(id).Check(), id)
		assert.NoError(t, task(id).CheckHome(), "control: %q", id)
	}
	for _, id := range []string{".hidden", "-flag", "a..b", "end.", "task.lock", ".", "..", "-"} {
		if err := task(id).Check(); err != nil {
			continue // TASK-1 refuses it already
		}
		assert.Error(t, task(id).CheckHome(), id)
	}
}

func TestTaskSame_ComparesTheConversation_CONV1(t *testing.T) {
	task := v1alpha1.TaskRequest{ID: "one", Conversation: "0b6f3f0e-5c1c-4a53-9d2e-1f7f6a0c1a11", Input: []v1alpha1.Input{{Text: "hello"}}}
	other, none := task, task
	other.Conversation, none.Conversation = "7d1b7f52-2a0e-4c0b-8a77-62d1f0b9e222", ""

	if !task.Same(task) {
		t.Error("a task is not the same as itself")
	}
	if task.Same(other) || task.Same(none) {
		t.Error("a task of another conversation, or of none, is the same")
	}
}

func TestTaskSame_IgnoresWhatWasSaidEarlier_CONV4(t *testing.T) {
	task := v1alpha1.TaskRequest{ID: "one", Conversation: "0b6f3f0e-5c1c-4a53-9d2e-1f7f6a0c1a11", Input: []v1alpha1.Input{{Text: "hello"}}}
	with := task
	with.Earlier = "the word was plum"

	if !task.Same(with) {
		t.Error("a task is another for what was said earlier")
	}
}

func TestTaskCheck_BoundsWhatWasSaidEarlier_CONV4(t *testing.T) {
	const conversation = "0b6f3f0e-5c1c-4a53-9d2e-1f7f6a0c1a11"
	check := func(conversation, earlier string) error {
		return v1alpha1.TaskRequest{ID: "one", Conversation: conversation, Earlier: earlier, Input: []v1alpha1.Input{{Text: "hello"}}}.Check()
	}

	if err := check(conversation, strings.Repeat("a", v1alpha1.MaxEarlierBytes)); err != nil {
		t.Errorf("the most it may be is refused: %v", err)
	}
	if check(conversation, strings.Repeat("a", v1alpha1.MaxEarlierBytes+1)) == nil {
		t.Error("more is taken")
	}
	if check("", "the word was plum") == nil {
		t.Error("it is taken with no conversation")
	}
}

func TestTaskRequestCheck_ORIGIN1(t *testing.T) {
	check := func(origins ...v1alpha1.Origin) error {
		task := v1alpha1.TaskRequest{ID: "one"}
		for _, origin := range origins {
			task.Input = append(task.Input, v1alpha1.Input{Text: "hello", Origin: origin})
		}

		return task.Check()
	}
	person, controller, material := v1alpha1.OriginPerson, v1alpha1.OriginController, v1alpha1.OriginMaterial

	for _, taken := range [][]v1alpha1.Origin{{""}, {"", ""}, {person}, {controller}, {material, person, material}} {
		assert.NoError(t, check(taken...), "%q", taken)
	}
	for _, refused := range [][]v1alpha1.Origin{{person, ""}, {"", material}, {"owner"}, {material}, {person, controller}, {person, person}} {
		assert.Error(t, check(refused...), "%q", refused)
	}
}

func TestTaskSame_IgnoresTheOrigin_ORIGIN1(t *testing.T) {
	task := v1alpha1.TaskRequest{ID: "one", Input: []v1alpha1.Input{{Text: "hello", Origin: v1alpha1.OriginPerson}}}
	other := v1alpha1.TaskRequest{ID: "one", Input: []v1alpha1.Input{{Text: "hello"}}}

	assert.True(t, task.Same(other))
}
