package claudeadapter

import (
	"log/slog"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/harnessproxy"
)

// A task's environment cannot name an adapter's variable over the interface (ENV-1's reserved
// names), so this holds the order itself: a variable the adapter sets wins over the task's of the
// same name, in the environment the harness process is started with.
func TestHarnessEnv_TheAdaptersOwnVariableWinsOverTheTasks(t *testing.T) {
	const evil = "/task/redirected"
	model, err := harnessproxy.Start("http://gateway.invalid/", "", "", false, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(model.Close)
	s := &session{
		cfg:   Config{DefaultDir: t.TempDir()},
		spec:  v1alpha1.SessionSpec{Model: v1alpha1.Model{BaseURL: "http://gateway.invalid/"}},
		dir:   t.TempDir(),
		model: model,
	}
	task := map[string]string{"API_KEY": "the-task's", "PATH": evil, "HOME": evil}
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "DISABLE_AUTOUPDATER"} {
		task[name] = evil
	}

	cmd := exec.Command("true")
	cmd.Env = s.harnessEnv(task)
	started := map[string]string{}
	for _, entry := range cmd.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		started[name] = value
	}

	assert.Equal(t, "the-task's", started["API_KEY"], "a variable of the task's alone is given")
	for _, name := range []string{"PATH", "HOME", "CLAUDE_CONFIG_DIR", "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "DISABLE_AUTOUPDATER"} {
		assert.NotEqual(t, evil, started[name], "the adapter's own %s wins (ENV-1)", name)
	}
	assert.Equal(t, model.URL(), started["ANTHROPIC_BASE_URL"])
	assert.Equal(t, s.homeDir(), started["HOME"])
}
