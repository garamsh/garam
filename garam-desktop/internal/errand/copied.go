package errand

import (
	"maps"
	"slices"
	"strings"
	"unicode"
)

// copiedRunes is how many letters and digits in a row make a passage a
// copy.
const copiedRunes = 80

// plain is text as copies are compared: its letters, marks and digits
// alone, with where each began in it.
type plain struct {
	text string
	// from is each rune's place in text, and at its place in the
	// original, both by byte, with the ends of both last.
	from, at []int
}

func plainOf(text string) plain {
	var b strings.Builder
	p := plain{}
	end := 0
	for i, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r) {
			continue
		}
		p.from, p.at = append(p.from, b.Len()), append(p.at, i)
		b.WriteRune(r)
		end = i + len(string(r))
	}
	p.from, p.at, p.text = append(p.from, b.Len()), append(p.at, end), b.String()
	return p
}

// runes is how many letters and digits p has.
func (p plain) runes() int { return len(p.from) - 1 }

// copied answers the first passage of text that is in source for
// copiedRunes or more, as text has it and as plain, and how long it is.
// Passages in let are passed over.
func copied(text string, sources []plain, let []string) (passage string, source, length int) {
	t := plainOf(text)
	last := t.runes() - copiedRunes
	if last < 0 {
		return "", 0, 0
	}
	// windows are the places of each window of text.
	windows := make(map[string][]int, last+1)
	for i := 0; i <= last; i++ {
		w := t.text[t.from[i]:t.from[i+copiedRunes]]
		windows[w] = append(windows[w], i)
	}
	for n, s := range sources {
		for j := 0; j+copiedRunes <= s.runes(); {
			step := 1
			for _, i := range windows[s.text[s.from[j]:s.from[j+copiedRunes]]] {
				size := copiedRunes
				for i+size < t.runes() && j+size < s.runes() && t.rune(i+size) == s.rune(j+size) {
					size++
				}
				same := t.text[t.from[i]:t.from[i+size]]
				if !within(same, let) {
					return strings.TrimSpace(text[t.at[i]:t.end(i+size)]), n, size
				}
				step = max(step, size-copiedRunes+1)
			}
			j += step
		}
	}
	return "", 0, 0
}

// rune is the i'th letter or digit.
func (p plain) rune(i int) string { return p.text[p.from[i]:p.from[i+1]] }

// end is where the i'th letter or digit before i ends in the original.
func (p plain) end(i int) int { return p.at[i-1] + len(p.rune(i-1)) }

func within(same string, let []string) bool {
	for _, l := range let {
		if strings.Contains(l, same) {
			return true
		}
	}
	return false
}

// source is one text of the owner's, and the skill it is of.
type source struct{ skill, text string }

// sources are the texts of p an errand may not copy.
func (p Persona) sources() []source {
	out := []source{{text: p.Soul}, {text: p.Instructions}, {text: p.Guide}}
	for _, s := range p.Skills {
		for _, file := range slices.Sorted(maps.Keys(s.Files)) {
			out = append(out, source{skill: s.Name, text: s.Files[file]})
		}
	}
	return out
}
