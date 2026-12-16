package claudeadapter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/internal/agenthome"
)

// allowedTools are the built-in tools a Bot's harness is given (--tools), and allowed without a
// question by its settings file. Agent is Task in older releases of Claude Code; a name the harness
// does not know is ignored by it.
var allowedTools = []string{"Agent", "Bash", "Edit", "Glob", "Grep", "NotebookEdit", "Read", "Skill", "Task", "TodoWrite", "Write"}

// deniedTools are the built-in tools a Bot's harness is refused (--disallowedTools): reading the
// web, which the session grants no Bot.
var deniedTools = []string{"WebFetch", "WebSearch"}

// pluginName is the name of the plugin a home's skills, agents and commands are given as.
const pluginName = "garam-bot"

// limits is what one run of the harness is limited by.
type limits struct {
	// args are the harness's arguments that carry the limits.
	args []string
	// claudeMD is the home's CLAUDE.md, which the harness is given in its system prompt.
	claudeMD string
}

// limits writes the session's settings file, and the plugin manifest of a home's configuration, and
// returns the arguments that name them. It writes in the session's folder alone (garam#3004).
func (s *session) limits(home agenthome.Task) (limits, error) {
	var defined []byte
	var out limits
	if s.spec.Home != nil {
		var err error
		if defined, err = readOptional(filepath.Join(s.botConfigDir(), "settings.json")); err != nil {
			return limits{}, err
		}
		md, err := readOptional(filepath.Join(s.botConfigDir(), "CLAUDE.md"))
		if err != nil {
			return limits{}, err
		}
		out.claudeMD = strings.TrimSpace(string(md))
	}
	settings, err := s.settings(defined)
	if err != nil {
		return limits{}, err
	}
	path := filepath.Join(s.dir, "settings.json")
	// It holds rules alone, and no credential.
	if err := os.WriteFile(path, settings, 0o600); err != nil {
		return limits{}, err
	}
	out.args = []string{
		"--permission-mode", "dontAsk",
		"--restricted",
		"--setting-sources", "",
		"--tools", strings.Join(allowedTools, ","),
		"--disallowedTools", strings.Join(deniedTools, ","),
		"--settings", path,
		"--strict-mcp-config",
		"--mcp-config", filepath.Join(s.dir, "mcp.json"),
	}
	if s.spec.Home != nil {
		if err := writePlugin(s.botConfigDir()); err != nil {
			return limits{}, err
		}
		out.args = append(out.args, "--plugin-dir", s.botConfigDir(), "--add-dir", home.MemoryDir)
	}

	return out, nil
}

// settings is the session's settings file: the home's settings.json where it names one, with the
// adapter's rules over it. The definition keeps its own rules and hooks, and does not choose the
// permission mode, which is the adapter's.
func (s *session) settings(defined []byte) ([]byte, error) {
	doc := map[string]any{}
	if len(bytes.TrimSpace(defined)) > 0 {
		if err := json.Unmarshal(defined, &doc); err != nil || doc == nil {
			return nil, errors.New("the home's settings.json is not a JSON object")
		}
	}
	permissions := map[string]any{}
	if raw, ok := doc["permissions"]; ok {
		if permissions, ok = raw.(map[string]any); !ok {
			return nil, errors.New("the home's settings.json has permissions that are not an object")
		}
	}
	delete(permissions, "defaultMode")
	allow, err := rules(permissions, "allow")
	if err != nil {
		return nil, err
	}
	deny, err := rules(permissions, "deny")
	if err != nil {
		return nil, err
	}
	for _, tool := range allowedTools {
		allow = append(allow, tool)
	}
	for _, name := range slices.Sorted(maps.Keys(s.tools)) {
		allow = append(allow, "mcp__"+name)
	}
	permissions["allow"] = allow
	for _, rule := range s.deniedPaths() {
		deny = append(deny, rule)
	}
	permissions["deny"] = deny
	doc["permissions"] = permissions

	return json.MarshalIndent(doc, "", "  ")
}

// deniedPaths are the file rules that keep the harness's file tools out of the user's Claude folder:
// ~/.claude, and the configuration folder the user's login is in where it is elsewhere.
func (s *session) deniedPaths() []string {
	folders := []string{"~/.claude/**"}
	if s.spec.Model.UserLogin {
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); filepath.IsAbs(dir) {
			// An absolute path is written with a leading // in a rule.
			folders = append(folders, "/"+filepath.ToSlash(filepath.Clean(dir))+"/**")
		}
	}
	var out []string
	for _, folder := range folders {
		for _, tool := range []string{"Read", "Edit", "Write"} {
			out = append(out, tool+"("+folder+")")
		}
	}

	return out
}

// botConfigDir is the folder a home's configuration files are written in: the session's own where
// the harness runs on the user's login, whose configuration folder is theirs and is never written,
// and the harness's configuration folder otherwise, which is the Bot's own.
func (s *session) botConfigDir() string {
	if s.spec.Model.UserLogin {
		return filepath.Join(s.dir, "bot")
	}

	return s.configDir()
}

// writePlugin makes dir a plugin of the harness, so the skills, agents and commands in it are given.
func writePlugin(dir string) error {
	manifest := filepath.Join(dir, ".claude-plugin")
	if err := os.MkdirAll(manifest, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(map[string]string{"name": pluginName, "description": "The Bot's own skills, agents and commands."})
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(manifest, "plugin.json"), raw, 0o644)
}

// rules is the list of permission rules permissions holds under name, empty where it holds none.
func rules(permissions map[string]any, name string) ([]any, error) {
	raw, ok := permissions[name]
	if !ok {
		return []any{}, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("the home's settings.json has permissions.%s that is not a list", name)
	}

	return list, nil
}

// readOptional is the file at path, or nothing where there is none.
func readOptional(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	return raw, err
}
