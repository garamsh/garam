package card

import (
	"slices"

	"github.com/garamsh/garam/lib/errorx"
)

// The refusals of an answer.
var (
	ErrAnswered = errorx.NewWithCode(errorx.KindFailedPrecondition, "card.answered",
		"this was already answered", nil)
	ErrWithdrawn = errorx.NewWithCode(errorx.KindFailedPrecondition, "card.withdrawn",
		"the bot asked again and took this one back", nil)
	ErrChanged = errorx.NewWithCode(errorx.KindAborted, "card.changed",
		"what this asks has changed: look at it again", nil)
	ErrAnswer = errorx.NewWithCode(errorx.KindInvalidArgument, "card.answer",
		"an answer accepts with one of the card's buttons, several where the card takes several, or 1 to 2000 "+
			"characters, or declines or closes it", nil)
)

// Answered is c as a answers it, where revision is the one the person
// was shown. Only an open card is answered, so the first answer stands.
func Answered(c Card, revision string, a Answer) (Card, error) {
	switch c.State {
	case StateOpen:
	case StateWithdrawn:
		return Card{}, ErrWithdrawn
	default:
		return Card{}, ErrAnswered
	}
	if revision != c.Revision {
		return Card{}, ErrChanged
	}
	if !takes(c, a) {
		return Card{}, ErrAnswer
	}
	if c.Multiple && a.Action == Accept && a.Words == "" {
		a = picked(c, a)
	}
	c.State, c.Answer = StateAnswered, &a
	return c, nil
}

// picked is a with what it pressed in the card's order. One button, as
// an app that knows no Multiple sends it, is one pick.
func picked(c Card, a Answer) Answer {
	given := a.Picks
	if a.Pick != "" {
		given = []string{a.Pick}
	}
	a.Pick, a.Picks = "", nil
	for _, one := range c.Choices {
		if slices.Contains(given, one.Const) {
			a.Picks = append(a.Picks, one.Const)
		}
	}
	if len(a.Picks) == 1 {
		a.Pick = a.Picks[0]
	}
	return a
}

// takes says whether c takes a: an accept has one button, several
// buttons of a Multiple card, or words, and a send and a call take no
// words.
func takes(c Card, a Answer) bool {
	switch a.Action {
	case Decline, Cancel:
		return a.Pick == "" && len(a.Picks) == 0 && a.Words == ""
	case Accept:
		has := func(pick string) bool {
			return slices.ContainsFunc(c.Choices, func(one Choice) bool { return one.Const == pick })
		}
		if a.Pick != "" {
			return len(a.Picks) == 0 && a.Words == "" && has(a.Pick)
		}
		if len(a.Picks) > 0 {
			for i, pick := range a.Picks {
				if !has(pick) || slices.Contains(a.Picks[:i], pick) {
					return false
				}
			}
			return c.Multiple && a.Words == ""
		}
		return c.Kind != KindSend && c.Kind != KindCall && written(a.Words, 1, MaxWordsRunes, true)
	}
	return false
}
