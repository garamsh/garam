package contacts

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The weight of a piece, in hundredths. How rare a piece is does not
// count: it found no more, and it would let an entry the asker may not
// see change the order of those they may (garam-server ADR-0394).
const (
	weightWhole  = 100
	weightPart   = 34
	weightCommon = 10
)

// common are the words every duty shares, by their stems.
var common = func() map[string]bool {
	const words = "담당 담당자 관련 사람 곳 팀 봇 문의 요청 처리 신청 업무 관리 확인 어디 누구 주는 해주는" +
		" the a an of for to and on in is who what my your owner contact person team bot admin maker" +
		" request requests question questions"
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[stem(w)] = true
	}
	return out
}()

// piece is a part of a text that is looked for by itself.
type piece struct {
	text   string
	weight int
}

// fold sets width and case aside.
func fold(s string) string { return strings.ToLower(norm.NFKC.String(s)) }

// pieces cuts a text into what it is matched by, each once. Hangul is
// cut into pairs of neighbouring syllables, across a space too, so a
// particle, a compound and another spacing still meet. Any other word
// is its stem and, at less weight, the stem's three-letter pieces. A
// common word is itself alone, and no pair is made across it.
func pieces(s string) []piece {
	weights := map[string]int{}
	add := func(text string, weight int) { weights[text] = max(weights[text], weight) }
	var syllables []rune
	endHangul := func() {
		for i := 0; i+1 < len(syllables); i++ {
			add(string(syllables[i:i+2]), weightWhole)
		}
		if len(syllables) == 1 {
			add(string(syllables), weightWhole)
		}
		syllables = nil
	}
	for _, word := range strings.FieldsFunc(fold(s), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }) {
		if common[stem(word)] {
			endHangul()
			add("="+stem(word), weightCommon)
			continue
		}
		var letters []rune
		endLetters := func() {
			if len(letters) == 0 {
				return
			}
			endHangul()
			st := stem(string(letters))
			add("="+st, weightWhole)
			marked := []rune("^" + st)
			for i := 0; i+2 < len(marked); i++ {
				add(string(marked[i:i+3]), weightPart)
			}
			letters = nil
		}
		for _, c := range word {
			if unicode.Is(unicode.Hangul, c) {
				endLetters()
				syllables = append(syllables, c)
			} else {
				letters = append(letters, c)
			}
		}
		endLetters()
	}
	endHangul()
	out := make([]piece, 0, len(weights))
	for text, weight := range weights {
		out = append(out, piece{text, weight})
	}
	slices.SortFunc(out, func(a, b piece) int { return strings.Compare(a.text, b.text) })
	return out
}

// stem takes an English ending off a word that stays longer than three
// letters without it.
func stem(word string) string {
	for _, ending := range []string{"ings", "ing", "ies", "ied", "es", "ed", "s"} {
		if len(word) > len(ending)+3 && strings.HasSuffix(word, ending) {
			return strings.TrimSuffix(word, ending)
		}
	}
	return word
}
