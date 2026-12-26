package skilltext

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Fewer shared pairs of letters than this say nothing.
const leastShared = 2

// Match is a text and the one of abouts it suits best, both by place.
type Match struct{ Text, About int }

// Fit answers which of texts, each a skill's name and summary, suit one
// of abouts, by the pairs of letters their words share: the closest
// first and at most most of them. It is the desktop screens' matching
// in Go, held to the same table (testdata/fit.json).
func Fit(abouts, texts []string, most int) []Match {
	of := make([]map[string]bool, len(abouts))
	for i, about := range abouts {
		of[i] = pairs(about)
	}
	type scored struct {
		Match
		score int
	}
	var found []scored
	for i, text := range texts {
		words := pairs(text)
		best := scored{Match: Match{Text: i}}
		for j, about := range of {
			score := 0
			for pair := range words {
				if about[pair] {
					score++
				}
			}
			if score >= leastShared && score > best.score {
				best.About, best.score = j, score
			}
		}
		if best.score > 0 {
			found = append(found, best)
		}
	}
	slices.SortStableFunc(found, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	out := make([]Match, 0, min(most, len(found)))
	for _, one := range found[:min(most, len(found))] {
		out = append(out, one.Match)
	}
	return out
}

// pairs answers the pairs of letters that stand side by side in a word.
func pairs(text string) map[string]bool {
	found := map[string]bool{}
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	for _, word := range words {
		letters := []rune(word)
		for i := 1; i < len(letters); i++ {
			found[string(letters[i-1:i+1])] = true
		}
	}
	return found
}
