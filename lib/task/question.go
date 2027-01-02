package task

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of a question and of its answer.
const (
	// MaxQuestionRunes is the longest a question is.
	MaxQuestionRunes = 200
	// MaxContextRunes is the longest the context of a question is.
	MaxContextRunes = 400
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
	ErrQuestion = errorx.NewWithCode(errorx.KindInvalidArgument, "task.question",
		"a question has 1 to 200 characters, a context of at most 400 with no markup and no link, and at most 6 "+
			"buttons, each a label of its own of 1 to 40 characters, a kind, at most one of them primary unless the "+
			"question takes several, and a note of at most 100", nil)
	ErrAnswer = errorx.NewWithCode(errorx.KindInvalidArgument, "task.answer",
		"an answer is one of the question's buttons, several where it takes several, or 1 to 2000 characters, "+
			"and only one of these", nil)
)

// ButtonKind is how much a button stands out. Its colour is the
// screen's to choose.
type ButtonKind string

// The kinds of button. A primary button is the one whoever asks
// recommends.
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
// it. It is kept beside the task and never changes once sent. One with
// no buttons is answered in words, and one with buttons may be.
type Question struct {
	Text string
	// Context is what the one asked needs to know to answer from the
	// question alone, empty on one sent without.
	Context string
	Buttons []Button
	// Multiple says that an answer may take more than one button.
	Multiple bool
}

// Check refuses a question past its limits, a button of no known kind,
// two of one label, several answers where there is no button, and a
// second primary button where one answer is taken.
func (q Question) Check() error {
	if !text(q.Text) || !within(q.Text, 1, MaxQuestionRunes) || len(q.Buttons) > MaxButtons ||
		!plain(q.Context) || q.Multiple && len(q.Buttons) == 0 {
		return ErrQuestion
	}
	labels := map[string]bool{}
	primary := false
	for _, b := range q.Buttons {
		label := strings.TrimSpace(b.Label)
		if !line(b.Label) || !within(b.Label, 1, MaxButtonRunes) || labels[label] ||
			!line(b.Note) || !within(b.Note, 0, MaxButtonNoteRunes) ||
			!slices.Contains([]ButtonKind{ButtonPrimary, ButtonDefault, ButtonDanger}, b.Kind) ||
			primary && b.Kind == ButtonPrimary && !q.Multiple {
			return ErrQuestion
		}
		labels[label] = true
		primary = primary || b.Kind == ButtonPrimary
	}
	return nil
}

// CheckAnswer refuses an answer that is not exactly one of: a button of
// the question by its place from 0, several places of one that takes
// several, each once, and words.
func (q Question) CheckAnswer(button *int, picks []int, words string) error {
	offered := func(place int) bool { return place >= 0 && place < len(q.Buttons) }
	switch {
	case button != nil:
		if len(picks) > 0 || words != "" || !offered(*button) {
			return ErrAnswer
		}
	case len(picks) > 0:
		for i, place := range picks {
			if !offered(place) || slices.Contains(picks[:i], place) {
				return ErrAnswer
			}
		}
		if !q.Multiple || words != "" {
			return ErrAnswer
		}
	case !text(words) || !within(words, 1, MaxAnswerRunes):
		return ErrAnswer
	}
	return nil
}

// Picked answers what an answer that CheckAnswer took is kept as. Of a
// question that takes several, picks are every button pressed, in the
// question's order, and button is set where exactly one was, as an app
// that knows no Multiple reads it.
func (q Question) Picked(button *int, picks []int) (*int, []int) {
	if !q.Multiple {
		return button, nil
	}
	if button != nil {
		picks = []int{*button}
	}
	if len(picks) == 0 {
		return nil, nil
	}
	picks = slices.Sorted(slices.Values(picks))
	if len(picks) > 1 {
		return nil, picks
	}
	return &picks[0], picks
}

// tag finds the start of an HTML tag or comment.
var tag = regexp.MustCompile(`<[A-Za-z/!]`)

// plain says whether s may be a question's context: none, or plain text
// that holds no address, no Markdown link and no tag.
func plain(s string) bool {
	if s == "" {
		return true
	}
	lower := strings.ToLower(s)
	turns := func(r rune) bool { return unicode.Is(unicode.Bidi_Control, r) }
	return text(s) && within(s, 1, MaxContextRunes) && !strings.ContainsFunc(s, turns) &&
		!strings.Contains(lower, "://") &&
		!strings.Contains(lower, "www.") && !strings.Contains(s, "](") && !tag.MatchString(s)
}
