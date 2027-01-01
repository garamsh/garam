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
		"an answer accepts with one of the card's buttons or 1 to 2000 characters, or declines or closes it", nil)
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
	c.State, c.Answer = StateAnswered, &a
	return c, nil
}

// takes says whether c takes a: an accept has one button or words, and
// a send and a call take no words.
func takes(c Card, a Answer) bool {
	switch a.Action {
	case Decline, Cancel:
		return a.Pick == "" && a.Words == ""
	case Accept:
		if a.Pick != "" {
			return a.Words == "" && slices.ContainsFunc(c.Choices, func(one Choice) bool { return one.Const == a.Pick })
		}
		return c.Kind != KindSend && c.Kind != KindCall && written(a.Words, 1, MaxWordsRunes, true)
	}
	return false
}
