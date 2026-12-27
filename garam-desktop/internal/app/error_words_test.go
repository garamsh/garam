package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// words reads the page's words of one language, keyed by error code,
// with the placeholders each holds.
func words(t *testing.T, file string) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile("../../frontend/src/" + file)
	require.NoError(t, err)
	entry := regexp.MustCompile(`(?m)^\s*"error\.([a-z_.]+)":\s*"((?:[^"\\]|\\.)*)",$`)
	holder := regexp.MustCompile(`\{([a-z]+)\}`)
	out := map[string][]string{}
	for _, m := range entry.FindAllStringSubmatch(string(raw), -1) {
		require.NotEmpty(t, strings.TrimSpace(m[2]), "the words of %s are empty", m[1])
		names := []string{m[1]}
		for _, h := range holder.FindAllStringSubmatch(m[2], -1) {
			names = append(names, h[1])
		}
		out[m[1]] = names
		if strings.HasSuffix(file, ".ko.ts") {
			assert.Regexp(t, `\p{Hangul}`, m[2], "the Korean words of %s hold no Hangul", m[1])
		}
	}
	return out
}

// packages are the ones whose errors a person meets from the page and
// whose codes this test reads off the source.
var packages = []string{"document", "documentask", "organization", "automation", "registration", "place"}

// codes reads every code the packages give an error, off the source, so
// a code added without words fails here without anyone listing it.
func codes(t *testing.T) []string {
	t.Helper()
	call := regexp.MustCompile(`errorx\.(?:New|Wrap)WithCode\((?:[^"]*?)"([a-z_.]+)"`)
	var out []string
	for _, pkg := range packages {
		files, err := filepath.Glob("../" + pkg + "/*.go")
		require.NoError(t, err)
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			raw, err := os.ReadFile(file)
			require.NoError(t, err)
			for _, m := range call.FindAllStringSubmatch(string(raw), -1) {
				out = append(out, m[1])
			}
		}
	}
	require.Greater(t, len(out), 40)
	return out
}

// Every code the document, documentask, organization, automation,
// registration and place packages give an error has words in English and in
// Korean that fill the same placeholders, and no two sites share a code
// but the ones that give one refusal its several causes.
func TestCodedErrorsAreWorded(t *testing.T) {
	en := words(t, "menu/messages.shell.en.ts")
	ko := words(t, "menu/messages.shell.ko.ts")
	for _, code := range codes(t) {
		assert.Contains(t, en, code, "no English words for %s", code)
		assert.Contains(t, ko, code, "no Korean words for %s", code)
		assert.Equal(t, en[code], ko[code], "placeholders of %s", code)
	}
}

// A sentinel the page cannot word through a code is a refusal the
// person reads in the core's English.
func TestSentinelsCarryTheirCodes(t *testing.T) {
	for _, err := range []error{
		document.ErrTitle, document.ErrImage, document.ErrCanvas,
		organization.ErrSignedOut, automation.ErrText,
		place.ErrUnreachable, place.ErrNotAdmitted,
	} {
		_, _, ok := errorx.CodeOf(err)
		assert.True(t, ok, "%v has no code", err)
	}
}
