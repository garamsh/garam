package v1alpha1

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	sessionPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
	taskPattern    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	// conversationPattern is a conversation's name (CONV-1).
	conversationPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	modelPattern        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@\[\]-]{0,127}$`)
	envPattern          = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
)

// CheckSession returns the first rule of SES-1 that the session identifier id or spec breaks, nil
// when neither breaks one.
func CheckSession(id string, spec SessionSpec) error {
	if !sessionPattern.MatchString(id) {
		return fmt.Errorf("session %q is not a DNS label", id)
	}
	if spec.Bot.Name == "" {
		return errors.New("bot.name is empty")
	}
	if err := checkModel(spec.Model); err != nil {
		return err
	}
	names := map[string]bool{}
	for _, t := range spec.Tools {
		if t.Name == "" || names[t.Name] {
			return fmt.Errorf("tool name %q is empty or repeated", t.Name)
		}
		names[t.Name] = true
		if err := checkTool(t); err != nil {
			return err
		}
		if err := checkTrust("tool "+t.Name, t.URL, t.TrustFile); err != nil {
			return err
		}
	}
	if err := checkServices(spec.Services); err != nil {
		return err
	}
	if spec.WorkingDir != "" && !absolute(spec.WorkingDir) {
		return fmt.Errorf("workingDir %q is not an absolute, clean path", spec.WorkingDir)
	}

	if spec.Confined && spec.Home == nil {
		return errors.New("confined is named without home")
	}

	return checkHome(spec)
}

// ConfigRoot is a path of a harness's configuration folder that a Home's Config may name: a file, or
// a directory whose files lie beneath it.
type ConfigRoot struct {
	Name string
	Dir  bool
}

// HomeConfigRoots are, by harness name, the roots of its configuration folder that a Home's Config
// may name and that a session replaces whole (HOME-2). A harness not named has none, and its adapter
// refuses a Config. A file the adapter writes itself to reach the model gateway is no root: codex's
// config.toml and opencode's opencode.json.
var HomeConfigRoots = map[string][]ConfigRoot{
	"claude-code": {{Name: "settings.json"}, {Name: "CLAUDE.md"}, {Name: "skills", Dir: true}, {Name: "agents", Dir: true}, {Name: "commands", Dir: true}},
	"codex":       {{Name: "AGENTS.md"}, {Name: "skills", Dir: true}},
	"opencode":    {{Name: "agents", Dir: true}, {Name: "commands", Dir: true}},
}

// checkHome holds a session's home to HOME-1: it names no working directory and no instructions of
// its own, and each file of its config is a clean relative path, named once. Which roots the paths
// may lie under is the harness's, which CheckConfig answers.
func checkHome(spec SessionSpec) error {
	home := spec.Home
	if home == nil {
		return nil
	}
	if spec.WorkingDir != "" {
		return errors.New("home and workingDir are both named: the task's worktree is the working directory")
	}
	if spec.Instructions != "" {
		return errors.New("home and instructions are both named: home.instructions are the Bot's")
	}
	paths := map[string]bool{}
	for _, f := range home.Config {
		switch {
		case !cleanRelative(f.Path):
			return fmt.Errorf("home.config path %q is not a clean relative path", f.Path)
		case paths[f.Path]:
			return fmt.Errorf("home.config path %q is repeated", f.Path)
		}
		paths[f.Path] = true
	}

	return nil
}

// cleanRelative reports whether p is a relative path that path.Clean leaves as it is and that does not
// leave the folder it is relative to.
func cleanRelative(p string) bool {
	return p != "" && !path.IsAbs(p) && path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../")
}

// CheckConfig returns an error for the first file of the home's config that lies outside the
// configuration roots of harness (HomeConfigRoots): a file root is named alone, a directory root has
// its files beneath it. Each path is also held to be clean and relative here, since an adapter's write does not rely on an earlier check. A home with no config is taken.
func (h *Home) CheckConfig(harness string) error {
	if h == nil || len(h.Config) == 0 {
		return nil
	}
	roots := HomeConfigRoots[harness]
	if len(roots) == 0 {
		return fmt.Errorf("home.config: the harness %s is given no configuration files", harness)
	}
	for _, f := range h.Config {
		if !cleanRelative(f.Path) {
			return fmt.Errorf("home.config path %q is not a clean relative path", f.Path)
		}
		root, _, nested := strings.Cut(f.Path, "/")
		if !slices.ContainsFunc(roots, func(r ConfigRoot) bool { return r.Name == root && r.Dir == nested }) {
			return fmt.Errorf("home.config path %q is not under a root of the harness %s: %v", f.Path, harness, rootNames(roots))
		}
	}

	return nil
}

// RootNames are the names of the roots of harness, in order.
func RootNames(harness string) []string { return rootNames(HomeConfigRoots[harness]) }

func rootNames(roots []ConfigRoot) []string {
	names := make([]string, len(roots))
	for i, r := range roots {
		names[i] = r.Name
	}

	return names
}

// CheckHome returns the first rule of HOME-3 the task's identifier breaks under a session with a
// home: it is also a safe path component and branch name, which is the task's worktree and branch.
// It does not begin with ".", or "-", holds no "..", and does not end in "." or ".lock".
func (t TaskRequest) CheckHome() error {
	id := t.ID
	if strings.HasPrefix(id, ".") || strings.HasPrefix(id, "-") || strings.Contains(id, "..") ||
		strings.HasSuffix(id, ".") || strings.HasSuffix(id, ".lock") {
		return fmt.Errorf("task id %q is no safe worktree name: it begins with . or -, holds .., or ends in . or .lock", id)
	}

	return nil
}

// CheckPresented returns an error naming the first service of spec that is not among presented, the
// services an adapter answers in Info.Services (SVC-2), nil when every one is.
func CheckPresented(spec SessionSpec, presented []string) error {
	for _, s := range spec.Services {
		if !slices.Contains(presented, s.Name) {
			return fmt.Errorf("service %q is not one this adapter presents", s.Name)
		}
	}

	return nil
}

// checkServices holds each service to a name of the release, named once, an https URL and an
// (SES-1).
func checkServices(services []Service) error {
	names := map[string]bool{}
	for _, s := range services {
		if !slices.Contains(ServiceNames, s.Name) || names[s.Name] {
			return fmt.Errorf("service name %q is not one of %v, or is repeated", s.Name, ServiceNames)
		}
		names[s.Name] = true
		if u, err := url.Parse(s.URL); err != nil || u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("service %s URL %q is not an absolute https URL", s.Name, s.URL)
		}
		if err := checkPlaceholder(s.Placeholder); err != nil {
			return fmt.Errorf("service %s placeholder: %w", s.Name, err)
		}
	}

	return nil
}

// checkPlaceholder holds a service's placeholder to 1 to MaxPlaceholderBytes visible ASCII characters,
// which a header's value carries as it is (SVC-1).
func checkPlaceholder(p string) error {
	if p == "" || len(p) > MaxPlaceholderBytes {
		return fmt.Errorf("is empty or over %d bytes", MaxPlaceholderBytes)
	}
	for _, r := range p {
		if r < 0x21 || r > 0x7e {
			return errors.New("holds a character that is not visible ASCII")
		}
	}

	return nil
}

// Check returns the first rule of TASK-1 the request breaks, nil when it breaks none.
func (t TaskRequest) Check() error {
	if !taskPattern.MatchString(t.ID) {
		return fmt.Errorf("task id %q is not 1 to 128 of [A-Za-z0-9._-]", t.ID)
	}
	if len(t.Input) == 0 {
		return errors.New("input is empty")
	}

	if err := checkOrigins(t); err != nil {
		return err
	}

	if t.Model != "" && !modelPattern.MatchString(t.Model) {
		return errors.New("task model is not 1 to 128 of a letter or digit, then letters, digits and . _ : / [ ] -")
	}

	if err := CheckTurn(t.Conversation, t.Earlier); err != nil {
		return err
	}

	return CheckEnvironment(t.Environment)
}

// checkOrigins holds a task that names an origin to one for every input, each one the release knows,
// and to exactly one input that is not material (ORIGIN-1).
func checkOrigins(t TaskRequest) error {
	if !t.NamesOrigin() {
		return nil
	}
	speaking := 0
	for _, in := range t.Input {
		switch in.Origin {
		case OriginPerson, OriginController:
			speaking++
		case OriginMaterial:
		case "":
			return errors.New("input origin is named for some inputs and not for all")
		default:
			return errors.New("input origin is not person, controller or material")
		}
	}
	if speaking != 1 {
		return errors.New("a task that names origins has exactly one input that is not material")
	}

	return nil
}

// CheckTurn returns an error where conversation, empty for none, is no conversation's name (CONV-1), or
// earlier is not what a task of it may carry (CONV-4). It repeats neither.
func CheckTurn(conversation, earlier string) error {
	switch {
	case conversation == "" && earlier != "":
		return errors.New("earlier is given with no conversation")
	case conversation == "":
		return nil
	case len(earlier) > MaxEarlierBytes:
		return fmt.Errorf("earlier is over %d bytes", MaxEarlierBytes)
	}

	return CheckConversation(conversation)
}

// CheckConversation returns an error where name is no conversation's name (CONV-1). It does not repeat
// the name, which the bot is not told.
func CheckConversation(name string) error {
	if !conversationPattern.MatchString(name) {
		return errors.New("conversation is not 16 to 128 of [A-Za-z0-9_-]")
	}

	return nil
}

// Same says whether t and other are one task's body as TASK-1 compares them: its identifier, its
// inputs and its conversation, and not its environment (ENV-1), its model (WMODEL-1), what was said
// earlier (CONV-4) or whose words its inputs are (ORIGIN-1).
func (t TaskRequest) Same(other TaskRequest) bool {
	return t.ID == other.ID && t.Conversation == other.Conversation && slices.EqualFunc(t.Input, other.Input,
		func(a, b Input) bool { return a.Text == b.Text && a.From == b.From })
}

// reservedEnvironmentNames are the variables a task's environment never names (ENV-1): they
// load code into the harness's processes or the interpreters and tools they run, change what those
// run, where they look or whom they trust, or are the harness's own account (ADR 0066, ADR 0087).
var reservedEnvironmentNames = []string{
	// The shell, the loader and the account.
	"NODE_OPTIONS", "NODE_PATH", "BASH_ENV", "ENV", "SHELLOPTS", "BASHOPTS", "PS4", "PROMPT_COMMAND", "IFS",
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "GCONV_PATH", "GLIBC_TUNABLES",
	// Interpreters' own hooks.
	"PERL5OPT", "PERL5LIB", "PERLLIB", "PERL5DB", "RUBYOPT", "RUBYLIB",
	"JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS", "JDK_JAVA_OPTIONS", "CLASSPATH",
	// What a tool runs, reads its configuration from or signs in through.
	"EDITOR", "VISUAL", "PAGER", "XDG_CONFIG_HOME", "SSH_AUTH_SOCK",
	// Whom a tool trusts.
	"SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE",
}

// reservedEnvironmentPrefixes start the names that are the adapter's for MODEL-1 and SVC-1, those
// of garam itself, and families of hooks: the dynamic loader's (LD_, DYLD_), git's, whose
// GIT_SSH_COMMAND, GIT_CONFIG_* and GIT_EXEC_PATH run commands (GIT_), Python's (PYTHON) and npm's
// configuration (npm_config_, NPM_CONFIG_).
var reservedEnvironmentPrefixes = []string{
	"ANTHROPIC_", "CLAUDE_", "GARAM_", "CH_",
	"LD_", "DYLD_", "GIT_", "PYTHON", "npm_config_", "NPM_CONFIG_",
}

// ReservedEnvironmentName says whether name is one ENV-1 reserves: the names of
// reservedEnvironmentNames, any with a prefix of reservedEnvironmentPrefixes, and any that ends in
// _PROXY or _proxy.
func ReservedEnvironmentName(name string) bool {
	if slices.Contains(reservedEnvironmentNames, name) {
		return true
	}
	if strings.HasSuffix(name, "_PROXY") || strings.HasSuffix(name, "_proxy") {
		return true
	}
	for _, prefix := range reservedEnvironmentPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}

	return false
}

// CheckEnvironment returns the first rule of ENV-1 the environment env breaks, nil when it breaks
// none. What it says names a variable at most, never a value.
func CheckEnvironment(env map[string]string) error {
	if len(env) > MaxEnvironmentVariables {
		return fmt.Errorf("environment names more than %d variables", MaxEnvironmentVariables)
	}
	size := 0
	for name, value := range env {
		if !envPattern.MatchString(name) {
			return errors.New("an environment variable's name is not a letter or _, then letters, digits or _, at most 128")
		}
		if ReservedEnvironmentName(name) {
			return fmt.Errorf("environment variable %s is reserved", name)
		}
		if strings.ContainsRune(value, 0) {
			return fmt.Errorf("environment variable %s holds a NUL", name)
		}
		size += len(name) + len(value)
	}
	if size > MaxEnvironmentBytes {
		return fmt.Errorf("environment holds more than %d bytes", MaxEnvironmentBytes)
	}

	return nil
}

// checkModel holds a model to the egress gateway's listener and the file of its key, or to none of
// them with the user's login (MODEL-1).
func checkModel(m Model) error {
	if m.UserLogin {
		if m.BaseURL != "" || m.KeyFile != "" || m.Cloud != nil {
			return errors.New("model.userLogin is given with the egress gateway's baseUrl, keyFile or cloud")
		}

		return nil
	}
	u, err := url.Parse(m.BaseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("model URL %q is not an absolute http or https URL", m.BaseURL)
	}
	if !absolute(m.KeyFile) {
		return fmt.Errorf("model keyFile %q is not an absolute, clean path", m.KeyFile)
	}
	if m.Cloud == nil {
		return nil
	}
	if u.Scheme != "https" {
		return errors.New("model.cloud is given with a baseUrl that is no https URL")
	}

	return checkCloud(*m.Cloud)
}

// cloudWord is a cloud's region or project.
var cloudWord = regexp.MustCompile(`^[a-z][-a-z0-9]{0,62}$`)

// checkCloud holds a cloud to a form this version names, its region,
// and a project with CloudVertex alone (MODEL-1).
func checkCloud(c Cloud) error {
	switch {
	case c.API != CloudBedrock && c.API != CloudVertex:
		return fmt.Errorf("model.cloud.api %q is neither %s nor %s", c.API, CloudBedrock, CloudVertex)
	case !cloudWord.MatchString(c.Region):
		return fmt.Errorf("model.cloud.region %q is no region", c.Region)
	case c.API == CloudVertex && !cloudWord.MatchString(c.Project), c.API != CloudVertex && c.Project != "":
		return errors.New("model.cloud.project is given with vertex, and with it alone")
	}

	return nil
}

// checkTool holds a tool to one endpoint, its url or its socket, and its token file (TOOL-1, TOOL-3).
func checkTool(t Tool) error {
	if t.Socket == "" {
		return checkEndpoint("tool "+t.Name, t.URL, t.TokenFile)
	}
	switch {
	case t.URL != "":
		return fmt.Errorf("tool %s names both a url and a socket", t.Name)
	case !absolute(t.Socket):
		return fmt.Errorf("tool %s socket %q is not an absolute, clean path", t.Name, t.Socket)
	case !absolute(t.TokenFile):
		return fmt.Errorf("tool %s tokenFile %q is not an absolute, clean path", t.Name, t.TokenFile)
	}

	return nil
}

func checkEndpoint(what, rawURL, tokenFile string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("%s URL %q is not an absolute http or https URL", what, rawURL)
	}
	if !absolute(tokenFile) {
		return fmt.Errorf("%s tokenFile %q is not an absolute, clean path", what, tokenFile)
	}

	return nil
}

// checkTrust refuses a trust file that is not an absolute, clean path, or is given for a URL that is
// not https (TOOL-2).
func checkTrust(what, rawURL, trustFile string) error {
	if trustFile == "" {
		return nil
	}
	if !absolute(trustFile) {
		return fmt.Errorf("%s trustFile %q is not an absolute, clean path", what, trustFile)
	}
	if u, _ := url.Parse(rawURL); u.Scheme != "https" {
		return fmt.Errorf("%s trustFile is given for %q, which is not an https URL", what, rawURL)
	}

	return nil
}

func absolute(p string) bool {
	return path.IsAbs(p) && path.Clean(p) == p
}
