package loginrun

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The lines are those of Claude Code 2.1.354. TestEngines_AGuardedLoginThatIsNotTheOwnersRunsNothing
// (pkg/hostworkspace) meets them as the engine writes them, where GARAM_BOT_CLAUDE names it.
func TestClaudeRefused_IsTheProvidersRefusalAlone(t *testing.T) {
	for line, refused := range map[string]bool{
		"2026-12-22T21:28:04.056Z [ERROR] Failed to fetch oauth profile from OAuth token: [REDACTED] Request failed with status code 401": true,
		"2026-12-22T21:28:05.841Z [ERROR] OAuth refresh failed (expected): Request failed with status code 400":                           true,
		"2026-12-22T21:28:05.841Z [ERROR] OAuth refresh failed (expected): Request failed with status code 401":                           true,
		"2026-12-22T21:28:04.056Z [ERROR] Failed to fetch oauth profile from OAuth token: [REDACTED] Request failed with status code 503": false,
		"2026-12-22T21:28:05.841Z [ERROR] OAuth refresh failed (expected): Request failed with status code 500":                           false,
		"2026-12-22T21:28:04.056Z [ERROR] Failed to fetch oauth profile from OAuth token: [REDACTED] connect ECONNREFUSED 127.0.0.1:443":  false,
		"2026-12-22T21:28:04.056Z [ERROR] a request of something else failed with status code 401":                                        false,
	} {
		assert.Equal(t, refused, claudeRefused.MatchString("before\n"+line+"\nafter\n"), line)
	}
}
