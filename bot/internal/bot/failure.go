package bot

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxFailureReason is the longest reason, in bytes, the daemon's log keeps of a failed task.
const maxFailureReason = 300

var (
	secretLabel = regexp.MustCompile(`(?i)(password|secret|api[_-]?key|token)["']?\s*(?:[:=]|is)\s*["']?[^\s"',}]+`)
	secretFlag  = regexp.MustCompile(`(?i)--(?:password|secret|api[_-]?key|token)(?:=|\s+)\S+`)
	emailAddr   = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	bearerToken = regexp.MustCompile(`(?i)bearer\s+\S+`)
	opaqueToken = regexp.MustCompile(`\b(?:sk-|ghp_|gho_|github_pat_|xox[a-z]-)[A-Za-z0-9_-]{8,}|[A-Za-z0-9_+/=-]{32,}`)
)

// failureReason is a failed task's reason as the daemon's log keeps it: one line, a credential
// replaced, at most maxFailureReason bytes. The reason is the engine's own result or the harness's
// start error with the tail of its stderr, which can hold whatever the engine printed.
func failureReason(reason string) string {
	reason = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, reason)
	reason = strings.Join(strings.Fields(reason), " ")
	reason = secretLabel.ReplaceAllString(reason, "[redacted]")
	reason = secretFlag.ReplaceAllString(reason, "[redacted]")
	reason = emailAddr.ReplaceAllString(reason, "[redacted]")
	reason = bearerToken.ReplaceAllString(reason, "[redacted]")
	reason = opaqueToken.ReplaceAllString(reason, "[redacted]")
	if len(reason) > maxFailureReason {
		cut := maxFailureReason
		for cut > 0 && !utf8.RuneStart(reason[cut]) {
			cut--
		}
		reason = reason[:cut] + "..."
	}

	return reason
}
