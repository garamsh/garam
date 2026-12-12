package app

import (
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// words reads the page's words of one language, keyed by error code,
// with the placeholders each holds.
func words(t *testing.T, file string) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile("../../frontend/src/" + file)
	require.NoError(t, err)
	entry := regexp.MustCompile(`(?s)"error\.([a-z_.]+)":\s*"((?:[^"\\]|\\.)*)"`)
	holder := regexp.MustCompile(`\{([a-z]+)\}`)
	out := map[string][]string{}
	for _, m := range entry.FindAllStringSubmatch(string(raw), -1) {
		var names []string
		for _, h := range holder.FindAllStringSubmatch(m[2], -1) {
			names = append(names, h[1])
		}
		out[m[1]] = names
	}
	return out
}

// Every error the document, product, organization and automation
// packages return to a person has a code, and the page words that code
// in English and in Korean, each filling the same params the core sends.
func TestCodedErrorsAreWorded(t *testing.T) {
	sentinels := []error{
		document.ErrStale, document.ErrImage, document.ErrCanvas, document.ErrUnknownPage,
		document.ErrTitle, document.ErrDescription, document.ErrFormat, document.ErrTooLarge,
		document.ErrEncoding, document.ErrAuthor, document.ErrUnknown, document.ErrSuggestOnly,
		document.ErrConflict, document.ErrNoChange, document.ErrOwnerOnly, document.ErrUnknownFolder,
		document.ErrFolderName, document.ErrFolderNotEmpty, document.ErrFolderLoop, document.ErrLevel,
		document.ErrUnknownVersion, document.ErrFirstVersion, document.ErrUnknownSuggestion,
		document.ErrUnknownCopy, document.ErrDecided, document.ErrNotAuthor, document.ErrOld,
		document.ErrNote, document.ErrUnknownSession, document.ErrResync,
		organization.ErrSignedOut, organization.ErrNotMember, organization.ErrUnknown, organization.ErrBot,
		automation.ErrSchedule, automation.ErrText, automation.ErrLong, automation.ErrBot, automation.ErrUnknown,
		product.ErrName, product.ErrTitle, product.ErrTooLarge, product.ErrEncoding, product.ErrManager,
		product.ErrOwner, product.ErrActor, product.ErrNotAllowed, product.ErrNext, product.ErrNotNext,
		product.ErrNotFinal, product.ErrDone, product.ErrWaiting, product.ErrMoved, product.ErrInUse,
		product.ErrState, product.ErrPromotion, product.ErrImage, product.ErrNotPublishable,
		product.ErrPublished, product.ErrNoOrganization, product.ErrUnknownProduct,
		product.ErrUnknownProcess, product.ErrUnknownItem,
	}
	en := words(t, "messages.shell.en.ts")
	ko := words(t, "messages.shell.ko.ts")
	seen := map[string]bool{}
	for _, err := range sentinels {
		code, params, ok := errorx.CodeOf(err)
		require.True(t, ok, "%v has no code", err)
		assert.False(t, seen[code], "the code %s is used twice", code)
		seen[code] = true
		for _, lang := range []map[string][]string{en, ko} {
			holders, worded := lang[code]
			assert.True(t, worded, "no words for %s", code)
			assert.ElementsMatch(t, keys(params), holders, "placeholders of %s", code)
		}
	}
}

func keys(m map[string]string) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	return out
}
