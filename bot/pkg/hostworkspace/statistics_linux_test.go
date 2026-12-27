package hostworkspace

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// noStatisticsChosen is an environment that says nothing of an engine's statistics or folders.
func noStatisticsChosen(t *testing.T) {
	t.Helper()
	for _, name := range append([]string{"CLAUDE_CONFIG_DIR", "CODEX_HOME"}, claudeStatistics...) {
		t.Setenv(name, "")
	}
}

func TestStatistics_FollowsWhatThePersonSwitchedOffInClaudeCodeAndNothingElse(t *testing.T) {
	both := map[string]string{"DISABLE_TELEMETRY": "1", "DISABLE_ERROR_REPORTING": "1"}
	for name, tt := range map[string]struct {
		environment map[string]string
		settings    string
		want        map[string]string
	}{
		"nothing said":                   {want: map[string]string{}},
		"settings that say nothing":      {settings: `{"env": {"SECRET": "s", "ANTHROPIC_BASE_URL": "u"}, "model": "opus"}`, want: map[string]string{}},
		"switched off in the settings":   {settings: `{"env": {"DISABLE_TELEMETRY": "1", "SECRET": "s"}}`, want: map[string]string{"DISABLE_TELEMETRY": "1"}},
		"switched off by the daemon's":   {environment: map[string]string{"DO_NOT_TRACK": "1", "ANTHROPIC_API_KEY": "k"}, want: map[string]string{"DO_NOT_TRACK": "1"}},
		"the settings win":               {environment: map[string]string{"DO_NOT_TRACK": "1"}, settings: `{"env": {"DO_NOT_TRACK": "0"}}`, want: map[string]string{"DO_NOT_TRACK": "0"}},
		"settings that are not read":     {settings: `{"env": `, want: both},
		"settings of an unexpected form": {settings: `{"env": "DISABLE_TELEMETRY"}`, want: both},
	} {
		t.Run(name, func(t *testing.T) {
			noStatisticsChosen(t)
			home := t.TempDir()
			for name, value := range tt.environment {
				t.Setenv(name, value)
			}
			if tt.settings != "" {
				writeFiles(t, filepath.Join(home, ".claude"), map[string]string{"settings.json": tt.settings})
			}
			p := &Provider{cfg: Config{PersonHome: home}, log: slog.New(slog.DiscardHandler)}
			assert.Equal(t, tt.want, p.claudeStatisticsOff())
		})
	}
}

func TestStatistics_FollowsThePersonsCodex(t *testing.T) {
	for name, tt := range map[string]struct {
		config string
		off    bool
	}{
		"no file":             {},
		"nothing said":        {config: "model = \"m\"\n"},
		"on":                  {config: "[analytics]\nenabled = true\n"},
		"off":                 {config: "model = \"m\"\n[analytics]\nenabled = false\n", off: true},
		"a file that is none": {config: "[analytics", off: true},
	} {
		t.Run(name, func(t *testing.T) {
			noStatisticsChosen(t)
			home := t.TempDir()
			if tt.config != "" {
				writeFiles(t, filepath.Join(home, ".codex"), map[string]string{"config.toml": tt.config})
			}
			p := &Provider{cfg: Config{PersonHome: home}, log: slog.New(slog.DiscardHandler)}
			want := Profiles["codex"].Account.Settings["config.toml"]
			if tt.off {
				want += codexStatisticsOff
			}
			assert.Equal(t, want, p.accountOf("codex", "").Settings["config.toml"])
			assert.NotContains(t, Profiles["codex"].Account.Settings["config.toml"], "analytics")
		})
	}
}

// A choice made while the daemon runs is followed by the next question and the next start.
func TestStatistics_ReachesTheEnginesQuestionsAndWorkspaces(t *testing.T) {
	requireSandbox(t)
	noStatisticsChosen(t)
	home := t.TempDir()
	cfg := loginsConfig(t, anOwner(t))
	cfg.PersonHome = home
	p := newTestProvider(t, cfg)
	asked := func(harness string) string {
		var said bytes.Buffer
		_, err := p.RunEngine(t.Context(), EngineCommand{Harness: harness, Account: DefaultAccount, Stdout: &said, Script: `echo "off:$DISABLE_TELEMETRY"; cat ~/.codex/config.toml 2>/dev/null || true`})
		require.NoError(t, err)
		return said.String()
	}
	require.Equal(t, "off:\n", asked(ClaudeHarness))
	require.NotContains(t, asked("codex"), "analytics")
	writeFiles(t, home, map[string]string{
		".claude/settings.json": `{"env": {"DISABLE_TELEMETRY": "1"}}`, ".codex/config.toml": "[analytics]\nenabled = false\n",
	})

	assert.Equal(t, "off:1\n", asked(ClaudeHarness))
	assert.Contains(t, asked("codex"), codexStatisticsOff)
	running(t, p, "w", engineSpec("codex", DefaultAccount))
	res, err := p.Exec(t.Context(), "w", v1alpha1.ExecRequest{Command: []string{"cat", filepath.Join(homePath, ".codex/config.toml")}})
	require.NoError(t, err)
	assert.Contains(t, string(res.Stdout), codexStatisticsOff)
}
