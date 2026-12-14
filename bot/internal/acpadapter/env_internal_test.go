package acpadapter

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A task's environment cannot name an adapter's variable over the interface (ENV-1's reserved
// names), so this holds the order itself: a variable the adapter sets, the session's or the
// gateway's configuration's, wins over the task's of the same name in the agent's environment.
func TestAgentEnv_TheAdaptersOwnVariableWinsOverTheTasks(t *testing.T) {
	const evil = "/task/redirected"
	s := &session{
		pre:  []string{"PATH=/usr/bin", "HOME=/session/home"},
		post: []string{"CH_SERVER=http://codehub.invalid"},
	}

	cmd := exec.Command("true")
	cmd.Env = s.agentEnv(map[string]string{
		"API_KEY": "the-task's", "PATH": evil, "HOME": evil, "OPENAI_BASE_URL": evil, "CH_SERVER": evil,
	}, []string{"OPENAI_BASE_URL=http://127.0.0.1:1/v1"})
	started := map[string]string{}
	for _, entry := range cmd.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		started[name] = value
	}

	assert.Equal(t, map[string]string{
		"API_KEY":         "the-task's",
		"PATH":            "/usr/bin",
		"HOME":            "/session/home",
		"OPENAI_BASE_URL": "http://127.0.0.1:1/v1",
		"CH_SERVER":       "http://codehub.invalid",
	}, started, "the adapter's own variables win, and a task's alone is given (ENV-1)")
}
