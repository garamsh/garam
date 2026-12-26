package contacts

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// hit is how well a query names an entry, 0 where it does not. It is
// added to a score, so a whole name comes before anything else.
type hit float64

const (
	hitWhole   hit = 2
	hitStart   hit = 1
	hitOneOff  hit = 0.9
	hitWithin  hit = 0.5
	hitNothing hit = 0
)

// nameHit compares a folded query with a folded name.
func nameHit(query, name string, queryRunes, nameRunes []rune) hit {
	switch {
	case query == "" || name == "":
		return hitNothing
	case name == query:
		return hitWhole
	case strings.HasPrefix(name, query):
		return hitStart
	case oneOff(queryRunes, nameRunes):
		return hitOneOff
	case strings.Contains(name, query):
		return hitWithin
	}
	return hitNothing
}

// oneOff says a is b but for one letter put in, left out, changed or
// swapped with its neighbour.
func oneOff(a, b []rune) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 || len(a) < 2 {
		return false
	}
	start := 0
	for start < len(a) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	restA, restB := len(a)-start-end, len(b)-start-end
	if restA <= 1 && restB <= 1 {
		return true
	}
	return restA == 2 && restB == 2 && a[start] == b[start+1] && a[start+1] == b[start]
}

// lookAlikes are the Cyrillic and Greek letters drawn as a Latin one, a
// capital by the capital it is drawn as.
var lookAlikes = map[rune]rune{
	'А': 'a', 'В': 'b', 'Е': 'e', 'К': 'k', 'М': 'm', 'Н': 'h', 'О': 'o', 'Р': 'p', 'С': 'c', 'Т': 't',
	'У': 'y', 'Х': 'x', 'Ѕ': 's', 'І': 'i', 'Ј': 'j', 'Ԛ': 'q', 'Ԝ': 'w', 'Һ': 'h',
	'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'у': 'y', 'х': 'x', 'ѕ': 's', 'і': 'i', 'ј': 'j',
	'ԁ': 'd', 'ԛ': 'q', 'ԝ': 'w', 'һ': 'h', 'к': 'k',
	'Α': 'a', 'Β': 'b', 'Ε': 'e', 'Ζ': 'z', 'Η': 'h', 'Ι': 'i', 'Κ': 'k', 'Μ': 'm', 'Ν': 'n', 'Ο': 'o',
	'Ρ': 'p', 'Τ': 't', 'Υ': 'y', 'Χ': 'x',
	'α': 'a', 'ι': 'i', 'κ': 'k', 'ν': 'v', 'ο': 'o', 'ρ': 'p', 'υ': 'u', 'χ': 'x',
}

// look is what is left of a name when width, case, marks, spaces and
// the script of a letter are set aside. Two names with one look are
// drawn alike. It is empty for a name with no letter or digit.
func look(name string) string {
	var out strings.Builder
	// Decomposed, an accent is a mark of its own and falls out.
	for _, c := range norm.NFKD.String(name) {
		// Some characters that are not drawn are letters to Unicode,
		// the Hangul fillers among them.
		if unicode.Is(unicode.Other_Default_Ignorable_Code_Point, c) {
			continue
		}
		// A kana voicing mark makes another letter and stays.
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '\u3099' && c != '\u309a' {
			continue
		}
		if latin, ok := lookAlikes[c]; ok {
			c = latin
		}
		switch c = unicode.ToLower(c); c {
		case '0':
			c = 'o'
		case '1', 'i':
			c = 'l'
		}
		out.WriteRune(c)
	}
	// Hangul syllables and kana are put together again.
	return norm.NFC.String(out.String())
}
