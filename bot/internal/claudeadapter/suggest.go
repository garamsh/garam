package claudeadapter

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/runleft"
)

// The harness's suggestion of what the person says next (SUGG-1, ADR 0118): a `prompt_suggestion`
// line after the `result` line, from a model request the harness makes itself.

// suggestFlag is the argument that has `claude -p` print the line. Without it the line is never
// printed, and a release that does not know it refuses to run.
const suggestFlag = "--prompt-suggestions"

// suggestionLine is the type of the line.
const suggestionLine = "prompt_suggestion"

// suggestWait bounds how long a task's end waits for the harness to exit once it has reported a
// result with no task of its own open, on a task that asked for a suggestion.
var suggestWait = 3 * time.Second

// probeTimeout bounds asking the harness whether it takes suggestFlag.
const probeTimeout = 10 * time.Second

// suggestions is what the adapter has learned of the harness's taking suggestFlag.
type suggestions struct {
	mu     sync.Mutex
	probed bool
	taken  bool
}

// supported is whether command, run with env, takes suggestFlag, read from its help and asked once. A
// harness that could not be asked is asked again at the next task.
func (s *suggestions) supported(ctx context.Context, command string, env []string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.probed {
		return s.taken
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	runleft.Starting()
	cmd := exec.CommandContext(ctx, command, "--help")
	cmd.Env = env
	cmd.WaitDelay = time.Second
	help, err := cmd.Output()
	if err != nil {
		return false
	}
	s.probed, s.taken = true, strings.Contains(string(help), suggestFlag)

	return s.taken
}

// suggestion is text as a suggestion is reported, empty where it may not be shown.
func suggestion(text string) string {
	text = strings.TrimSpace(text)
	if !v1alpha1.ShowableSuggestion(text) {
		return ""
	}

	return text
}
