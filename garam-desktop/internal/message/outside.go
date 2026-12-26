package message

import (
	"strings"
	"unicode"
)

// What stands between the owner's instruction and the request from
// outside in a task's input (ADR-0428 decision 11).
const (
	outsideNote = "A request from outside started this automation (unknown)."
	outsideCut  = "The request was longer and is cut here."
)

// outsideInput is the input of a task a request from outside started:
// the owner's instruction, and the request quoted, so that every line
// of it reads as material.
func outsideInput(sender, instruction, request string, cut bool) string {
	var b strings.Builder
	b.WriteString(input(sender, instruction, 0))
	b.WriteString("\n\n---\n" + outsideNote + "\n")
	if cut {
		b.WriteString(outsideCut + "\n")
	}
	b.WriteString(Material + "\n" + Quote(plain(request)))
	return b.String()
}

// lineEnds makes every mark a reader may take for the end of a line the
// one Quote splits at.
var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")

// The characters nobody sees that stay: they join or part the letters
// and pictures around them in emoji and in some scripts.
const (
	nonJoiner      = '\u200c'
	joiner         = '\u200d'
	graphemeJoiner = '\u034f'
)

// plain is text without the characters that hide or reorder what is
// read: the controls but tab and newline, the marks that turn the
// direction of writing, and what is not drawn, the tag characters among
// it, but the joiners.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || r == nonJoiner || r == joiner || r == graphemeJoiner:
			return r
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r),
			unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r),
			unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r):
			return -1
		}
		return r
	}, lineEnds.Replace(text))
}
