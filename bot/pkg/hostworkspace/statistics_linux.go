package hostworkspace

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// claudeStatistics are the environment variables that switch off the statistics and error reports of
// Claude Code (2.1.354), which reads some of them as on whatever their value is.
var claudeStatistics = []string{
	"DISABLE_TELEMETRY", "DO_NOT_TRACK", "DISABLE_ERROR_REPORTING", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC",
}

// codexStatisticsOff is what switches the statistics of Codex off in its config.toml.
const codexStatisticsOff = "\n[analytics]\nenabled = false\n"

// personsFolder is the folder of the person's own configuration of an engine: the one the environment
// names by variable, or login below their home.
func (p *Provider) personsFolder(variable, login string) string {
	if dir := os.Getenv(variable); filepath.IsAbs(dir) {
		return dir
	}

	return filepath.Join(p.cfg.PersonHome, login)
}

// claudeStatisticsOff is what the person switched off of the statistics of their own Claude Code, by the
// daemon's environment or the env of their settings.json, which wins as it does there. Nothing else of
// either is read. Where the file cannot be read, statistics and error reports are off.
func (p *Provider) claudeStatisticsOff() map[string]string {
	if p.cfg.PersonHome == "" {
		return nil
	}
	off := map[string]string{}
	for _, name := range claudeStatistics {
		if value := os.Getenv(name); value != "" {
			off[name] = value
		}
	}
	file := filepath.Join(p.personsFolder("CLAUDE_CONFIG_DIR", Profiles[ClaudeHarness].Login), "settings.json")
	var said struct{ Env map[string]any }
	raw, err := os.ReadFile(file) //nolint:gosec // the person's own settings
	if errors.Is(err, fs.ErrNotExist) {
		return off
	}
	if err == nil {
		err = json.Unmarshal(raw, &said)
	}
	if err != nil {
		p.log.Warn("the person's settings of the engine were not read, so it sends no statistics", "harness", ClaudeHarness, "error", err)
		return map[string]string{"DISABLE_TELEMETRY": "1", "DISABLE_ERROR_REPORTING": "1"}
	}
	for _, name := range claudeStatistics {
		if value, ok := said.Env[name].(string); ok {
			off[name] = value
		}
	}

	return off
}

// accountOf is how the engine shares its login, its configuration with the statistics off where the
// person switched them off in the config.toml of their own Codex, or where that file cannot be read. login is
// the host folder of its login, empty for none.
func (p *Provider) accountOf(harness, login string) *AccountLogin {
	account := Profiles[harness].Account.kept(login)
	if harness != "codex" || p.cfg.PersonHome == "" {
		return account
	}
	var said struct{ Analytics struct{ Enabled *bool } }
	raw, err := os.ReadFile(filepath.Join(p.personsFolder("CODEX_HOME", Profiles[harness].Login), "config.toml")) //nolint:gosec // the person's own configuration
	if errors.Is(err, fs.ErrNotExist) {
		return account
	}
	if err == nil {
		err = toml.Unmarshal(raw, &said)
	}
	if err != nil {
		p.log.Warn("the person's settings of the engine were not read, so it sends no statistics", "harness", harness, "error", err)
	} else if said.Analytics.Enabled == nil || *said.Analytics.Enabled {
		return account
	}
	quiet := *account
	quiet.Settings = maps.Clone(account.Settings)
	quiet.Settings["config.toml"] += codexStatisticsOff

	return &quiet
}
