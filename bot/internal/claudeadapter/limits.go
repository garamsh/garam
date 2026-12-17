package claudeadapter

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// allowedTools are the built-in tools the harness is given (--tools) and that its settings file
// allows without asking. --restricted drops the tools that run commands and fetch the web unless
// --tools names them, so the list names the ones a Bot keeps — Bash among them — and the work the
// rest does goes through the session's tool servers.
var allowedTools = []string{"Agent", "Bash", "Edit", "Glob", "Grep", "NotebookEdit", "Read", "Skill", "Task", "TodoWrite", "Write"}

// disallowedTools are the built-in tools refused whatever the session grants (--disallowedTools):
// fetching the web, which a Bot reaches through its tool servers alone.
var disallowedTools = []string{"WebFetch"}

// settingsFolder is the folder under the workspace where a Bot's settings file lives, one file per
// Bot. It is named apart from .claude, the configuration folder of a home (ADR 0059 decision 1), so
// the two never cross.
const settingsFolder = ".claude-adapter"

// limitArgs are the arguments that carry the limits of one run (garam#3004): --restricted takes the
// built-in tools down to the named list, dontAsk denies whatever the rules do not allow
// (bypassPermissions is refused under --restricted), and the settings and the MCP servers are the
// Bot's own files. The empty --setting-sources reads no settings source: the user's, the project's
// and the machine's never reach a Bot.
func limitArgs(settingsPath, mcpPath string) []string {
	return []string{
		"--restricted",
		"--permission-mode", "dontAsk",
		"--tools", strings.Join(allowedTools, ","),
		"--disallowedTools", strings.Join(disallowedTools, ","),
		"--settings", settingsPath,
		"--setting-sources", "",
		"--strict-mcp-config",
		"--mcp-config", mcpPath,
	}
}

// botSettings is the settings file of one Bot: the rules its harness runs under, and nothing else.
// The file is the harness's only source of settings — --setting-sources names none, and
// --restricted ignores the rest — so it carries the whole of the permission rules.
type botSettings struct {
	Permissions struct {
		Allow []string `json:"allow"`
		Deny  []string `json:"deny"`
	} `json:"permissions"`
}

// settingsPath is the path of the session's settings file, under the workspace's settings folder.
func (s *session) settingsPath() string {
	return filepath.Join(s.cfg.DefaultDir, settingsFolder, "settings.json")
}

// writeSettings writes the session's settings file: the allowed built-in tools, one rule per tool
// server of the session, and the rules that keep the file tools out of the user's Claude folder.
// It writes the Bot's own file alone (garam#3004).
func (s *session) writeSettings() error {
	allow := slices.Clone(allowedTools)
	for _, name := range slices.Sorted(maps.Keys(s.tools)) {
		allow = append(allow, "mcp__"+name)
	}
	var settings botSettings
	settings.Permissions.Allow = allow
	settings.Permissions.Deny = []string{
		"Read(~/.claude/**)",
		"Edit(~/.claude/**)",
		"Write(~/.claude/**)",
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.settingsPath()), 0o755); err != nil {
		return err
	}
	// It holds rules alone, and no credential.
	return os.WriteFile(s.settingsPath(), raw, 0o600)
}
