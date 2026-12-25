package v1alpha1

import "unicode"

// Shows reports whether r draws something a person sees. It is false for a control or format character,
// a line or paragraph separator, a private or unassigned code point, a variation selector, and a filler
// drawn as a blank.
func Shows(r rune) bool {
	// Letters, marks, numbers, punctuation, symbols and spaces are all that a text shows.
	if !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Zs) {
		return false
	}
	// Among those, the marks and letters Unicode itself marks as drawing nothing, and U+2800, the braille
	// pattern with no dot.
	return r != '\u2800' && !unicode.In(r, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}
