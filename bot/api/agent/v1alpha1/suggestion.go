package v1alpha1

import (
	"strings"
	"unicode/utf8"
)

// ShowableSuggestion reports whether text may be handed on as a suggestion (SUGG-1): 1 to
// MaxSuggestionBytes of UTF-8, not blank, in which every character shows. A person takes a suggestion
// into a message they send, so one that holds what they cannot see is dropped whole, never cleaned.
func ShowableSuggestion(text string) bool {
	if len(text) > MaxSuggestionBytes || strings.TrimSpace(text) == "" || !utf8.ValidString(text) {
		return false
	}

	return !strings.ContainsFunc(text, func(r rune) bool { return !Shows(r) })
}
