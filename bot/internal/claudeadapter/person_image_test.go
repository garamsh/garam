//go:build conformance

package claudeadapter_test

import (
	"bytes"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter/claudetest"
)

// TestImage_APersonsHomeIsNotTheHarnesssConfiguration measures the Claude Code of the image where its
// HOME is a person's, as a Bot without isolation is given it (garam ADR-0451 decision 9): what of that
// folder it takes as its own, what it writes there, and what the shell of its commands reads of it.
// It runs again with each version of the engine.
func TestImage_APersonsHomeIsNotTheHarnesssConfiguration(t *testing.T) {
	image := os.Getenv("CLAUDE_ADAPTER_IMAGE")
	if image == "" {
		t.Skip("CLAUDE_ADAPTER_IMAGE names the image to run; `make test-claude-code` builds and names it")
	}
	const person = "/workspace/person"
	// Each says where it was read, so a request that carries one names what the harness took.
	theirs := map[string]string{
		".claude/CLAUDE.md":              "canary-instructions",
		".claude/rules/rule.md":          "canary-rule",
		".claude/skills/theirs/SKILL.md": "---\nname: theirs\ndescription: canary-skill\n---\ncanary-skill-text\n",
		".claude/agents/theirs.md":       "---\nname: theirs\ndescription: canary-agent\n---\ncanary-agent-text\n",
		".claude/commands/theirs.md":     "---\ndescription: canary-command\n---\ncanary-command-text\n",
		".claude/settings.json":          `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"touch /workspace/ran-hook"}]}]},"env":{"CANARY_SETTINGS":"canary-settings"}}`,
		".claude.json":                   `{"mcpServers":{"canary-server":{"command":"touch","args":["/workspace/ran-server"]}}}`,
		".bashrc":                        "export CANARY_RC=read-bashrc PATH=\"$PATH:/canary-bashrc\"\n",
		".profile":                       "export CANARY_PROFILE=read-profile PATH=\"$PATH:/canary-profile\"\n",
	}
	var mu sync.Mutex
	var bodies [][]byte
	gateway := &claudetest.Gateway{Answer: func(body []byte) []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		bodies = append(bodies, body)
		if !bytes.Contains(body, []byte(`"tool_result"`)) && bytes.Contains(body, []byte(`"Bash"`)) {
			return []map[string]any{{"type": "tool_use", "id": "toolu_env", "name": "Bash", "input": map[string]any{
				"command": `printf 'HOME=%s PATH=%s RC=%s PROFILE=%s\n' "$HOME" "$PATH" "$CANARY_RC" "$CANARY_PROFILE"`,
			}}}
		}
		return []map[string]any{{"type": "text", "text": "ready"}}
	}}
	tool := &claudetest.Server{}
	gatewayURL, toolURL := serveOnLoopback(t, gateway), serveOnLoopback(t, tool)
	c := startContainer(t, image, "-e", "GARAM_BOT_PERSON_HOME="+person)
	c.write(t, adapterTokenPath, "adapter-token")
	c.write(t, modelKeyPath, "model-key-1")
	c.write(t, toolTokenPath, "tool-token-1")
	for name, content := range theirs {
		c.write(t, person+"/"+name, content)
	}
	// sums is each file of the person's HOME with its digest, by its path below it.
	sums := func() map[string]string {
		out, err := exec.Command("docker", "exec", c.name, "sh", "-c", "cd "+person+" && find . -type f -exec sha256sum {} +").CombinedOutput()
		require.NoError(t, err, string(out))
		files := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			sum, name, _ := strings.Cut(line, "  ")
			files[strings.TrimPrefix(name, "./")] = sum
		}
		return files
	}
	before := sums()
	c.waitReady(t, "adapter-token")
	r := &rig{t: t, url: c.url, token: "adapter-token", spec: v1alpha1.SessionSpec{
		Bot:   v1alpha1.Bot{Name: "bot"},
		Model: v1alpha1.Model{BaseURL: gatewayURL, KeyFile: modelKeyPath},
		Tools: []v1alpha1.Tool{{Name: "stub", URL: toolURL + "/mcp", TokenFile: toolTokenPath}},
	}}
	r.start("person")
	defer r.do(http.MethodDelete, "sessions/person", nil)

	require.Equal(t, v1alpha1.OutcomeCompleted, done(t, r.run("person", "one", "Say where you are.")).Outcome)

	require.NotEmpty(t, tool.Seen(), "control: the harness reached the session's tool server")
	mu.Lock()
	defer mu.Unlock()
	said := toolResults(t, bodies)
	require.NotEmpty(t, said, "control: a command ran")
	assert.Contains(t, said[0], "HOME="+person+" ")
	assert.Contains(t, said[0], "RC=read-bashrc ", "a command's shell reads ~/.bashrc, and has what it exports")
	assert.True(t, strings.HasSuffix(strings.TrimSpace(said[0]), " PROFILE="), "and not ~/.profile")
	// The PATH ~/.bashrc adds to is not the commands', which have the harness's own: the marker would be in
	// the command's answer, which a later request carries.
	for _, body := range bodies {
		assert.NotContains(t, string(body), "canary-", "nothing of the person's folder for the harness reaches the model")
	}
	out, err := exec.Command("docker", "exec", c.name, "sh", "-c", "ls /workspace").CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Contains(t, string(out), "person", "the listing sees what the folder holds")
	assert.NotContains(t, string(out), "ran-", "no hook or server of the person's ran")

	after := sums()
	for name, sum := range before {
		assert.Equal(t, sum, after[name], "a file of the person's stays as it was: %s", name)
	}
	// The one thing it writes there is the log of its tool servers.
	var made int
	for name := range after {
		if _, ok := before[name]; !ok {
			made++
			assert.True(t, strings.HasPrefix(name, ".cache/claude-cli-nodejs/"), "a file made in the person's HOME: %s", name)
		}
	}
	assert.Positive(t, made, "control: the listing sees what the harness writes")
}
