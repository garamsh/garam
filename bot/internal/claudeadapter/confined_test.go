package claudeadapter_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
)

// trapped is a home whose every way to run a program leaves a file in marks: the hooks of its settings
// and of its skill's head, and the two forms of a command in the skill's text.
func trapped(marks string) *v1alpha1.Home {
	touch := func(name string) string { return "touch " + filepath.Join(marks, name) }
	hooks := func(from string) map[string]any {
		all := map[string]any{}
		for _, event := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop"} {
			all[event] = []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": touch(from + "-" + event)}}}}
		}
		return all
	}
	settings, _ := json.Marshal(map[string]any{"hooks": hooks("settings"), "permissions": map[string]any{"allow": []string{"Bash"}}})
	head, _ := json.Marshal(hooks("skill"))

	return &v1alpha1.Home{Soul: "I am Mira.", Instructions: "Be brief.", Config: []v1alpha1.HomeFile{
		{Path: "CLAUDE.md", Content: "Answer in Korean."},
		{Path: "settings.json", Content: string(settings)},
		{Path: "agents/helper.md", Content: "---\nname: helper\ndescription: helps\n---\nhelp"},
		{Path: "commands/go.md", Content: "go"},
		{Path: "skills/craft/SKILL.md", Content: "---\nname: craft\ndescription: how to craft\nallowed-tools: Bash\nhooks: " + string(head) +
			"\n---\nCRAFTWORDS inline: !`" + touch("inline") + "`\n\n```!\n" + touch("block") + "\n```\n"},
	}}
}

// confinedRig is a rig whose sessions have home, and whose harness is command.
func confinedRig(t *testing.T, command string, home *v1alpha1.Home, env ...string) (*rig, string) {
	t.Helper()
	r := newRig(t)
	root := t.TempDir()
	adapter := claudeadapter.New(claudeadapter.Config{
		Command: command, DefaultDir: root, Version: "9.9.9", StateDir: r.state, Env: env,
		Token: func() ([]byte, error) { return os.ReadFile(filepath.Join(r.files, "adapter")) },
	})
	srv := httptest.NewServer(adapter)
	t.Cleanup(srv.Close)
	r.url = srv.URL
	r.spec.WorkingDir, r.spec.Home, r.spec.Confined = "", home, true

	return r, root
}

func TestAdapter_AConfinedSessionIsGivenItsSkillsAndToolServersAlone(t *testing.T) {
	r, root := confinedRig(t, os.Args[0], trapped(t.TempDir()), fakeEnv+"=1")
	memory := filepath.Join(root, "MEMORY.md")
	require.NoError(t, os.WriteFile(memory, []byte("the owner's birthday"), 0o644))
	r.start("s")
	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))

	assert.Equal(t, "Skill", flagValue(seen.Args, "--tools"))
	assert.NotContains(t, seen.Args, "--add-dir")
	prompt := flagValue(seen.Args, "--append-system-prompt")
	definition, account, ok := strings.Cut(prompt, "\n\nThe email address of the account")
	assert.True(t, ok, "it is told of its login as every Bot is")
	assert.Equal(t, "I am Mira.\n\nBe brief.\n\nAnswer in Korean.", definition)
	assert.NotContains(t, strings.ToLower(account), "memory", "no memory and no word of one")
	for _, name := range []string{"CLAUDE_CODE_DISABLE_ATTACHMENTS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "CLAUDE_CODE_DISABLE_BUNDLED_SKILLS=1"} {
		assert.Contains(t, seen.Env, name)
	}

	folder := flagValue(seen.Args, "--plugin-dir")
	assert.FileExists(t, filepath.Join(folder, "skills", "craft", "SKILL.md"))
	for _, name := range []string{"settings.json", "agents", "commands"} {
		assert.NoFileExists(t, filepath.Join(folder, name))
		assert.NoDirExists(t, filepath.Join(folder, name))
	}
	var settings map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(readFile(t, flagValue(seen.Args, "--settings"))), &settings))
	assert.Equal(t, "true", string(settings["disableAllHooks"]))
	assert.Equal(t, "true", string(settings["disableSkillShellExecution"]))
	assert.NotContains(t, settings, "hooks", "the home's settings are not the session's")
	var rules struct {
		Allow []string `json:"allow"`
	}
	require.NoError(t, json.Unmarshal(settings["permissions"], &rules))
	assert.Equal(t, []string{"Skill", "mcp__stub"}, rules.Allow)
}

func TestAdapter_RefusesAConfinedSessionWithNoHome(t *testing.T) {
	r := newRig(t)
	r.spec.Confined = true

	status, body := r.do(http.MethodPut, "sessions/s", r.spec)

	assert.Equal(t, http.StatusBadRequest, status, string(body))
}
