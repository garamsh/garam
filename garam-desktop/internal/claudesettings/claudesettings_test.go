package claudesettings_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
)

const whole = `{"apiKeyHelper": "/bin/other-secret", "env": {
	"CLAUDE_CODE_USE_FOUNDRY": "1", "ANTHROPIC_FOUNDRY_RESOURCE": "team-east", "ANTHROPIC_FOUNDRY_API_KEY": "the-key",
	"ANTHROPIC_DEFAULT_OPUS_MODEL": "our-opus", "ANTHROPIC_MODEL": "our-opus", "ANTHROPIC_DEFAULT_HAIKU_MODEL": "our-haiku",
	"ANTHROPIC_FOUNDRY_BASE_URL": "https://elsewhere.example", "OTHER": 7}}`

// home is a home whose settings are content.
func home(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".claude"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(content), 0o600))
	return dir
}

func TestRead_AnswersTheNamedSettingsAlone(t *testing.T) {
	got, err := claudesettings.Read(home(t, whole))

	require.NoError(t, err)
	assert.Equal(t, &claudesettings.Foundry{Resource: "team-east", Key: "the-key", Models: []string{"our-opus", "our-haiku"}}, got)
}

func TestRead_PutsTheModelClaudeCodeStartsWithFirst(t *testing.T) {
	for first, want := range map[string][]string{
		"our-haiku": {"our-haiku", "our-opus"},
		"haiku":     {"our-haiku", "our-opus"},
		"sonnet":    {"our-opus", "our-haiku"},
		"new[1m]":   {"new", "our-opus", "our-haiku"},
	} {
		got, err := claudesettings.Read(home(t, strings.Replace(whole, `"ANTHROPIC_MODEL": "our-opus"`, `"ANTHROPIC_MODEL": "`+first+`"`, 1)))
		require.NoError(t, err)
		assert.Equal(t, want, got.Models, first)
	}
}

func TestRead_AnswersNoneWhereItIsNotWhole(t *testing.T) {
	for name, content := range map[string]string{
		"no setting":                    `{}`,
		"not switched on":               strings.Replace(whole, `"1"`, `"0"`, 1),
		"no key":                        strings.Replace(whole, `"the-key"`, `" "`, 1),
		"a key that is no text":         strings.Replace(whole, `"the-key"`, `{"a":1}`, 1),
		"no model":                      strings.NewReplacer("OPUS_MODEL", "A", "ANTHROPIC_MODEL", "B", "HAIKU_MODEL", "C").Replace(whole),
		"a resource that names a host":  strings.Replace(whole, "team-east", "evil.example/a", 1),
		"a resource with a line's end":  strings.Replace(whole, "team-east", `a\nb`, 1),
		"an address and not a resource": strings.Replace(whole, "ANTHROPIC_FOUNDRY_RESOURCE", "OTHER_NAME", 1),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := claudesettings.Read(home(t, content))
			require.NoError(t, err)
			assert.Nil(t, got)
		})
	}
	got, err := claudesettings.Read(t.TempDir())
	require.NoError(t, err)
	assert.Nil(t, got, "no file")
}

func TestRead_SaysNothingOfAFileItCannotRead(t *testing.T) {
	for name, content := range map[string]string{
		"cut short":          strings.TrimSuffix(whole, "}}"),
		"an unexpected form": `{"env": "the-key"}`,
		"too long":           whole + strings.Repeat(" ", 1<<20),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := claudesettings.Read(home(t, content))
			require.ErrorIs(t, err, claudesettings.ErrUnreadable)
			assert.NotContains(t, err.Error(), "the-key")
			assert.Nil(t, got)
		})
	}
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".claude", "settings.json"), 0o700))
	_, err := claudesettings.Read(dir)
	require.ErrorIs(t, err, claudesettings.ErrUnreadable, "a folder")
}
