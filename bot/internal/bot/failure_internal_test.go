package bot

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFailureReason_KeepsTheEnginesWordsAndDropsWhatLooksLikeACredential(t *testing.T) {
	for _, keep := range []string{
		"Not logged in · Please run /login",
		"the model refused: {\"ok\": false, \"retry\": true}",
		"You've hit your weekly limit",
		"the harness cannot start: fork/exec /home/sam/.local/bin/claude: no such file or directory",
		"the harness cannot start: fork/exec /home/sam/.local/bin/claude: permission denied",
	} {
		assert.Equal(t, keep, failureReason(keep), "control: what holds no credential is kept as it is")
	}

	for name, reason := range map[string]string{
		"a labelled token":    "the harness ended without a result: auth failed, token=abc123 refused",
		"a bearer header":     "the model refused: Authorization: Bearer abc.def.ghi",
		"a prefixed key":      "the model refused key sk-ant-api03-AbCdEf0123456789",
		"a quoted JSON value": `the model refused: {"token":"abc123shortval"}`,
		"a quoted key":        `the model refused: {"api_key": "abc123shortval", "ok": false}`,
		"a flag and a space":  "the harness cannot start: claude --token abc123shortval --model x",
		"a flag and an equal": "the harness cannot start: claude --api-key=abc123shortval",
		"an email address":    "Not logged in as sam.lee+work@example.co.kr",
		"a long opaque run":   "the harness ended: " + strings.Repeat("Ab3_", 12),
	} {
		got := failureReason(reason)
		assert.Contains(t, got, "[redacted]", name)
		assert.NotContains(t, got, "abc123", name)
		assert.NotContains(t, got, "example.co.kr", name)
		assert.NotContains(t, got, "abc.def.ghi", name)
		assert.NotContains(t, got, "AbCdEf0123456789", name)
		assert.NotContains(t, got, "Ab3_Ab3_", name)
	}
}

func TestFailureReason_IsOneLineOfBoundedLength(t *testing.T) {
	assert.Equal(t, "a b c", failureReason("a\n\tb\x00 c"), "a control character is a space and a line is one")

	long := failureReason(strings.Repeat("word ", 200))
	assert.LessOrEqual(t, len(long), maxFailureReason+len("..."))
	assert.True(t, strings.HasSuffix(long, "..."))

	wide := failureReason(strings.Repeat("한", 200))
	assert.True(t, strings.HasSuffix(wide, "..."), "a cut lands on a character boundary")
	assert.Equal(t, strings.ToValidUTF8(wide, "�"), wide)
}
