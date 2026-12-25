package v1alpha1

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ShowableSuggestion reports whether text may be handed on as a suggestion (SUGG-1): 1 to
// MaxSuggestionBytes of UTF-8, not blank, in which every character shows. A person takes a suggestion
// into a message they send, so one that holds what they cannot see is dropped whole, never cleaned.
func ShowableSuggestion(text string) bool {
	if len(text) > MaxSuggestionBytes || strings.TrimSpace(text) == "" || !utf8.ValidString(text) {
		return false
	}

	return !strings.ContainsFunc(text, unseen)
}

// unseen is whether r shows nothing: a control or format character, a line or paragraph separator, a
// private or unassigned code point, a variation selector, or a filler drawn as a blank.
func unseen(r rune) bool {
	// Letters, marks, numbers, punctuation, symbols and spaces are all that a text shows. The rest
	// is Cc, Cf, Co, Cs, Zl, Zp and every code point Unicode has not assigned.
	if !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Zs) {
		return true
	}
	// Among those, the marks and letters Unicode itself marks as drawing nothing, U+115F, U+1160,
	// U+3164 and U+FFA0 with them, and U+2800, the braille pattern with no dot.
	return r == '\u2800' || unicode.In(r, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}
