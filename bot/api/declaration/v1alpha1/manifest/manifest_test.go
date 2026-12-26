package manifest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
)

const mira = `apiVersion: bot.garam.sh/v1alpha1
kind: Bot
metadata: {name: mira}
spec:
  persona: {role: Game Lead}
  agent: {harness: claude-code}
`

func TestParse_ReturnsTheTypedObjectWithDefaults(t *testing.T) {
	object, err := manifest.Parse([]byte(mira))
	require.NoError(t, err)
	bot, ok := object.(*v1alpha1.Bot)
	require.True(t, ok, "Parse returned %T", object)
	assert.Equal(t, "mira", bot.Name)
	assert.Equal(t, "claude-code", bot.Spec.Agent.Harness)
	assert.Equal(t, v1alpha1.PlacementShared, bot.Spec.Placement)
}

func TestParse_FILE1_AdmitsOneJSONDocument(t *testing.T) {
	_, err := manifest.Parse([]byte(`{"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Workspace",
		"metadata": {"name": "neocity-main"}, "spec": {"resources": {"cpu": 2}}}`))
	require.NoError(t, err)
}

func TestParse_FILE1_RefusesAFileThatIsNotOneDocument(t *testing.T) {
	// The control: the same object alone is admitted, also behind a document marker.
	_, err := manifest.Parse([]byte("---\n" + mira))
	require.NoError(t, err)

	for name, data := range map[string]string{
		"two documents":   mira + "---\n" + mira,
		"no document":     "# a comment\n",
		"empty":           "",
		"not an object":   "[1, 2]\n",
		"a duplicate key": mira + "metadata: {name: other}\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := manifest.Parse([]byte(data))
			require.ErrorIs(t, err, manifest.ErrInvalid)
		})
	}
}

func TestParse_SCH3_RefusesAnUnknownMetadataField(t *testing.T) {
	_, err := manifest.Parse([]byte(mira + "  placement: Shared\n"))
	require.NoError(t, err)

	_, err = manifest.Parse([]byte(`apiVersion: bot.garam.sh/v1alpha1
kind: Bot
metadata: {name: mira, owner: sauce}
spec:
  persona: {role: Game Lead}
  agent: {harness: claude-code}
`))
	require.ErrorIs(t, err, manifest.ErrInvalid)
}

// persona is mira with a persona holding soul and instructions and the given config files, each
// of content.
func persona(soul, instructions, content string, paths ...string) string {
	files := ""
	for _, path := range paths {
		files += fmt.Sprintf("    - {path: %q, content: %q}\n", path, content)
	}
	if files != "" {
		files = "    config:\n" + files
	}

	return "apiVersion: bot.garam.sh/v1alpha1\nkind: Bot\nmetadata: {name: mira}\nspec:\n" +
		"  agent: {harness: claude-code}\n  persona:\n    role: Game Lead\n" +
		fmt.Sprintf("    soul: %q\n    instructions: %q\n", soul, instructions) + files
}

// hangul is n bytes of UTF-8, three to a character, plus one ASCII byte where n is not a multiple.
func hangul(n int) string {
	return strings.Repeat("가", n/3) + strings.Repeat("a", n%3)
}

func TestParse_AdmitsAPersonaWithItsSoulAndConfigWithinTheBound(t *testing.T) {
	// Three files of 64 KiB are the config's bound exactly, and 64 KiB the soul's, in UTF-8 bytes.
	object, err := manifest.Parse([]byte(persona(hangul(65536), "Be brief.", hangul(65536),
		"CLAUDE.md", "skills/review/SKILL.md", "agents/critic.md")))
	require.NoError(t, err)
	bot, ok := object.(*v1alpha1.Bot)
	require.True(t, ok, "Parse returned %T", object)
	assert.Len(t, bot.Spec.Persona.Soul, 65536)
	require.Len(t, bot.Spec.Persona.Config, 3)
	assert.Equal(t, "skills/review/SKILL.md", bot.Spec.Persona.Config[1].Path)
}

func TestParse_RefusesAPersonaPastItsBounds(t *testing.T) {
	many := make([]string, 65)
	for i := range many {
		many[i] = fmt.Sprintf("skills/s%d.md", i)
	}
	for name, data := range map[string]string{
		// Each of these is under its bound in characters and over it in bytes.
		"a multibyte soul over 64 KiB":          persona(hangul(65537), "", "x", "CLAUDE.md"),
		"a multibyte file over 64 KiB":          persona("", "", hangul(65537), "CLAUDE.md"),
		"multibyte files over 192 KiB together": persona("", "", hangul(65536), "CLAUDE.md", "skills/a.md", "agents/b.md", "commands/c.md"),
		"ASCII files over 192 KiB together":     persona("", "", strings.Repeat("a", 65536), "CLAUDE.md", "skills/a.md", "agents/b.md", "commands/c.md"),
		"a soul over 64 Ki characters":          persona(strings.Repeat("a", 65537), "", "x", "CLAUDE.md"),
		"instructions over 64 Ki characters":    persona("", strings.Repeat("a", 65537), "x", "CLAUDE.md"),
		"65 files":                              persona("", "", "x", many...),
		"a control character in the soul":       persona("a\x1bb", "", "x", "CLAUDE.md"),
		"a control character in a file":         persona("", "", "a\x00b", "CLAUDE.md"),
		"a parent component":                    persona("", "", "x", "skills/../settings.json"),
		"a hidden component":                    persona("", "", "x", "skills/.hidden"),
		"an absolute path":                      persona("", "", "x", "/etc/passwd"),
		"a path named twice":                    persona("", "", "x", "CLAUDE.md", "CLAUDE.md"),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := manifest.Parse([]byte(data))
			require.ErrorIs(t, err, manifest.ErrInvalid)
		})
	}
	// The control: tab, line feed and carriage return are text, and 64 files are admitted.
	_, err := manifest.Parse([]byte(persona("a\tb\nc\r\n", "", "x", many[:64]...)))
	require.NoError(t, err)
}

const nodeRef = "ghcr.io/garamsh/plugins/node@sha256:" +
	"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestParse_PLUG1_AdmitsPluginsPinnedByDigest(t *testing.T) {
	object, err := manifest.Parse([]byte(mira + `  plugins:
  - {name: node, ref: "` + nodeRef + `", version: 1.2.0-debian-12-amd64, options: {version: lts}, enabled: true}
  - {name: python, ref: "ghcr.io/garamsh/plugins/python@sha256:` + strings.Repeat("a", 64) + `", version: "3", enabled: false}
  workspaceRestart: "2026-12-17T10:00:00Z"
`))
	require.NoError(t, err)
	bot := object.(*v1alpha1.Bot)
	require.Len(t, bot.Spec.Plugins, 2)
	assert.Equal(t, "lts", bot.Spec.Plugins[0].Options["version"])
	assert.False(t, bot.Spec.Plugins[1].Enabled)
	require.NotNil(t, bot.Spec.WorkspaceRestart)
}

func TestParse_PLUG1_RefusesAPluginTheContractDoesNot(t *testing.T) {
	for name, entry := range map[string]string{
		"a ref by tag":           `{name: node, ref: "ghcr.io/garamsh/plugins/node:1", version: "1", enabled: true}`,
		"a ref with no repo":     `{name: node, ref: "node@sha256:` + strings.Repeat("a", 64) + `", version: "1", enabled: true}`,
		"no enabled":             `{name: node, ref: "` + nodeRef + `", version: "1"}`,
		"an upper-case name":     `{name: Node, ref: "` + nodeRef + `", version: "1", enabled: true}`,
		"a version with a slash": `{name: node, ref: "` + nodeRef + `", version: "1/2", enabled: true}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := manifest.Parse([]byte(mira + "  plugins:\n  - " + entry + "\n"))
			require.ErrorIs(t, err, manifest.ErrInvalid)
		})
	}
}

func TestParse_PLUG1_RefusesAPluginNamedTwice(t *testing.T) {
	entry := `  - {name: node, ref: "` + nodeRef + `", version: "1", enabled: true}` + "\n"
	_, err := manifest.Parse([]byte(mira + "  plugins:\n" + entry))
	require.NoError(t, err)
	_, err = manifest.Parse([]byte(mira + "  plugins:\n" + entry + entry))
	require.ErrorIs(t, err, manifest.ErrInvalid)
}
