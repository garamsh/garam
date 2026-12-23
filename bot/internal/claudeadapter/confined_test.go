package claudeadapter_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
)

// engineVariable names the real Claude Code, as pkg/hostworkspace's tests take it.
const engineVariable = "GARAM_BOT_CLAUDE"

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
	for _, name := range []string{"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "CLAUDE_CODE_DISABLE_BUNDLED_SKILLS=1"} {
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

// modelRequest is what the tests read of a request to the model.
type modelRequest struct {
	Tools []struct {
		Name string `json:"name"`
	} `json:"tools"`
	raw string
}

// asked is what the real engine asks the model in the rig's one task, whose model loads the skill craft.
func asked(t *testing.T, r *rig) []modelRequest {
	t.Helper()
	var mu sync.Mutex
	var seen []modelRequest
	r.gateway.Answer = func(body []byte) []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		request := modelRequest{raw: string(body)}
		_ = json.Unmarshal(body, &request)
		seen = append(seen, request)
		if strings.Contains(request.raw, `"tool_result"`) {
			return []map[string]any{{"type": "text", "text": "done"}}
		}
		return []map[string]any{{"type": "tool_use", "id": "toolu_1", "name": "Skill", "input": map[string]any{"skill": "bot-home:craft"}}}
	}
	r.start("s")
	assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, r.run("s", "one", "Begin.")).Outcome)
	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, seen)

	return slices.Clone(seen)
}

func ran(t *testing.T, marks string) []string {
	t.Helper()
	entries, err := os.ReadDir(marks)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}

	return names
}

// TestEngine_ConfinedOffersTheModelNoOtherToolAndRunsNothingOfASkill holds the real Claude Code to what a
// confined session counts on (CONF-1, bot ADR 0115). A new version is taken here first: a tool this does
// not know, or a program that ran, fails it.
func TestEngine_ConfinedOffersTheModelNoOtherToolAndRunsNothingOfASkill(t *testing.T) {
	engine := os.Getenv(engineVariable)
	if engine == "" {
		t.Skip(engineVariable + " names the Claude Code to run")
	}
	known := []string{"Skill", "DeferredToolPlaceholder", "mcp__stub__echo"}

	marks := t.TempDir()
	r, _ := confinedRig(t, engine, trapped(marks))
	requests := asked(t, r)

	var words bool
	for _, request := range requests {
		for _, tool := range request.Tools {
			assert.Contains(t, known, tool.Name, "the model is offered a tool nobody looked at")
		}
		words = words || strings.Contains(request.raw, "CRAFTWORDS")
		assert.NotContains(t, strings.ToLower(request.raw), "memory.md")
	}
	assert.True(t, words, "the skill's own words are read")
	assert.Empty(t, ran(t, marks), "nothing of the settings or of the skill runs")
	for _, request := range r.gateway.Seen() {
		assert.NotContains(t, request.Path, "settings", "an organization's settings would apply over the session's own")
	}

	// The same home, not confined, springs the traps, so that nothing ran above for its confinement.
	marks = t.TempDir()
	r, _ = confinedRig(t, engine, trapped(marks))
	r.spec.Confined = false
	asked(t, r)
	assert.Subset(t, ran(t, marks), []string{"block", "inline", "settings-SessionStart", "skill-PostToolUse"})
}
