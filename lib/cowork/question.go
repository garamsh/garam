package cowork

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of a question and of its answer.
const (
	// MaxQuestionRunes is the longest a question is.
	MaxQuestionRunes = 200
	// MaxButtons is how many answers a question offers.
	MaxButtons = 6
	// MaxButtonRunes is the longest the label of a button is.
	MaxButtonRunes = 40
	// MaxButtonNoteRunes is the longest the line on a button is.
	MaxButtonNoteRunes = 100
	// MaxAnswerRunes is the longest an answer in one's own words is.
	MaxAnswerRunes = 2000
)

// The refusals of a question and an answer.
var (
	ErrQuestion = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.question",
		"a question has 1 to 200 characters and at most 6 buttons, each a label of its own of 1 to 40 characters, "+
			"a kind, at most one of them primary, and a note of at most 100", nil)
	ErrAnswer = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.answer",
		"an answer is one of the question's buttons or 1 to 2000 characters, and not both", nil)
)

// ButtonKind is how much a button stands out. Its colour is the
// screen's to choose.
type ButtonKind string

// The kinds of button.
const (
	ButtonPrimary ButtonKind = "primary"
	ButtonDefault ButtonKind = "default"
	ButtonDanger  ButtonKind = "danger"
)

// Button is an answer a question offers. Pressing it picks that answer
// and does nothing else: it carries no command and no link.
type Button struct {
	Label string
	Kind  ButtonKind
	Note  string
}

// Question is what whoever sends a task, or asks about one, asks with
// it. It is kept beside the page and never changes once sent. One with
// no buttons is answered in words, and one with buttons may be.
type Question struct {
	Text    string
	Buttons []Button
}

// Check refuses a question past its limits, a button of no known kind,
// two of one label and a second primary one.
func (q Question) Check() error {
	if !text(q.Text) || !within(q.Text, 1, MaxQuestionRunes) || len(q.Buttons) > MaxButtons {
		return ErrQuestion
	}
	labels := map[string]bool{}
	primary := false
	for _, b := range q.Buttons {
		label := strings.TrimSpace(b.Label)
		if !line(b.Label) || !within(b.Label, 1, MaxButtonRunes) || labels[label] ||
			!line(b.Note) || !within(b.Note, 0, MaxButtonNoteRunes) ||
			!slices.Contains([]ButtonKind{ButtonPrimary, ButtonDefault, ButtonDanger}, b.Kind) ||
			primary && b.Kind == ButtonPrimary {
			return ErrQuestion
		}
		labels[label] = true
		primary = primary || b.Kind == ButtonPrimary
	}
	return nil
}

// CheckAnswer refuses an answer that is not one of the question's
// buttons, by its place from 0, or words, and one that is both.
func (q Question) CheckAnswer(button *int, words string) error {
	if button != nil {
		if words != "" || *button < 0 || *button >= len(q.Buttons) {
			return ErrAnswer
		}
		return nil
	}
	if !text(words) || !within(words, 1, MaxAnswerRunes) {
		return ErrAnswer
	}
	return nil
}

// within reports whether s is at most most characters long, and has at
// least least once the space around it is taken off.
func within(s string, least, most int) bool {
	return utf8.RuneCountInString(strings.TrimSpace(s)) >= least && utf8.RuneCountInString(s) <= most
}
