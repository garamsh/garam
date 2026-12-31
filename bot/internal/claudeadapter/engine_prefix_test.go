package claudeadapter_test

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
	"github.com/garamsh/garam/bot/internal/claudeadapter/claudetest"
	"github.com/garamsh/garam/bot/internal/enginetest"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// TestEngine_PutsThePlacesProgramBeforeEveryShell holds the Claude Code GARAM_BOT_CLAUDE names to what
// garam ADR-0469 counts on, against a stand-in of its provider: every shell it starts, the shell
// tool's in front and in the background and a hook's, is started by the program the place names,
// and runs in the shell the engine chose, which is zsh where the machine has one.
func TestEngine_PutsThePlacesProgramBeforeEveryShell(t *testing.T) {
	command := os.Getenv("GARAM_BOT_CLAUDE")
	if command == "" {
		t.Skip("GARAM_BOT_CLAUDE names the Claude Code to run; `make test-login-engine` installs it")
	}
	enginetest.Home(t)
	root, files, ran := t.TempDir(), t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(files, "model"), []byte("model-key"), 0o600))
	// The place's program is this script, which keeps each line it is given
	// and hands it to the place's own, this test binary run by its name.
	self, err := os.Executable()
	require.NoError(t, err)
	log, program := filepath.Join(ran, "lines"), filepath.Join(files, "shell")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/bash\n# More than one argument is a command joining the conversation's group.\n[ $# -gt 1 ] && exec \"$@\"\nprintf '%s\\n' \"$1\" >> "+log+"\nexec -a "+guest.ShellPath+" "+self+" \"$1\"\n"), 0o700)) //nolint:gosec // the engine runs it
	t.Setenv("GARAM_BOT_SHELL_PREFIX", program)
	marks := func(name string) string { return "echo " + name + " > " + filepath.Join(ran, name) }
	// Each shell has its own name's version variable and not the other's.
	ranIn := filepath.Join(ran, "ran-in")
	which := "echo ${ZSH_VERSION:+zsh}${BASH_VERSION:+bash} > " + ranIn
	shell := func(id string, input map[string]any) []map[string]any {
		return []map[string]any{{"type": "tool_use", "id": id, "name": "Bash", "input": input}}
	}
	var mu sync.Mutex
	gateway := &claudetest.Gateway{Answer: func(body []byte) []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		switch bytes.Count(body, []byte(`"type":"tool_result"`)) {
		case 0:
			return shell("toolu_front", map[string]any{"command": marks("front")})
		case 1:
			return shell("toolu_back", map[string]any{"command": marks("background"), "run_in_background": true})
		case 2:
			return shell("toolu_wait", map[string]any{"command": "sleep 1; " + which})
		}
		return []map[string]any{{"type": "text", "text": "done"}}
	}}
	server := httptest.NewServer(gateway)
	t.Cleanup(server.Close)
	adapter := httptest.NewServer(claudeadapter.New(claudeadapter.Config{
		Command: command, DefaultDir: root, StateDir: t.TempDir(),
		Token: func() ([]byte, error) { return []byte("adapter-token"), nil },
	}))
	defer adapter.Close()
	hooks := `{"hooks":{` +
		`"SessionStart":[{"hooks":[{"type":"command","command":"` + marks("session-start") + `"}]}],` +
		`"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"` + marks("pre-tool") + `"}]}]}}`
	r := &rig{t: t, url: adapter.URL, token: "adapter-token", spec: v1alpha1.SessionSpec{
		Bot:   v1alpha1.Bot{Name: "bot"},
		Home:  &v1alpha1.Home{Soul: "I am Mira.", Config: []v1alpha1.HomeFile{{Path: "settings.json", Content: hooks}, {Path: "skills/x/SKILL.md", Content: "---\nname: x\ndescription: x\n---\n!`" + marks("inline") + "`\n"}}},
		Model: v1alpha1.Model{BaseURL: server.URL, KeyFile: filepath.Join(files, "model"), Name: "claude-haiku-4-5"},
	}}
	r.start("s")

	events := r.run("s", "t", "/bot-home:x")

	require.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome, "%+v", events)
	raw, err := os.ReadFile(log)
	require.NoError(t, err, "the program was never run")
	for _, name := range []string{"front", "background", "session-start", "pre-tool", "inline"} {
		assert.FileExists(t, filepath.Join(ran, name), "control: %s ran", name)
		assert.Contains(t, string(raw), marks(name)[:strings.Index(marks(name), ">")], "%s was started by the place's program", name)
	}
	// What the wait for room will tell the shell tool's lines by (decision 9).
	snapshot := regexp.MustCompile(`(?m)^source \S*/shell-snapshots/snapshot-([a-z]+)-`).FindSubmatch(raw)
	require.NotNil(t, snapshot, "%s", raw)
	got, err := os.ReadFile(ranIn)
	require.NoError(t, err)
	assert.Equal(t, string(snapshot[1]), strings.TrimSpace(string(got)), "the shell the engine chose ran the command")
}
