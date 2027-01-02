package card

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of what a bot asks.
const (
	// MaxMessageRunes is the longest a question is.
	MaxMessageRunes = 200
	// MaxContextRunes is the longest the context of a question is.
	MaxContextRunes = 400
	// MaxChoices is how many buttons a bot gives, contacts among them.
	MaxChoices = 6
	// MaxSkills is how many skills one card offers.
	MaxSkills = 3
	// MaxTitleRunes is the longest the label of a button is.
	MaxTitleRunes = 40
	// MaxNoteRunes is the longest the line on a button is.
	MaxNoteRunes = 100
	// MaxWordsRunes is the longest an answer in one's own words is.
	MaxWordsRunes = 2000
	// maxRefRunes is the longest an ID a bot gives is.
	maxRefRunes = 500
)

// ErrDraft is a card a bot may not ask.
var ErrDraft = errorx.NewWithCode(errorx.KindInvalidArgument, "card.draft",
	"a card has a question of 1 to 200 characters, a context of at most 400 with no markup and no link, and, "+
		"by its kind, 1 to 6 labels of their own of 1 to 40 characters with notes of at most 100, 1 to 6 contacts, "+
		"1 to 3 skills or one connector; only a choose card takes several answers or recommends one, and one "+
		"that takes one answer recommends one at most", nil)

// Draft is what a bot asks. A choose card has choices, and every other
// kind a bot may ask has the IDs it means.
type Draft struct {
	Kind    Kind
	Message string
	// Context is optional here: a bot's tool requires it, and a caller
	// of the public API may leave it out.
	Context string
	// Choices carry a title, a note and a recommendation; their Const is
	// not the bot's.
	Choices []Choice
	// Multiple lets a press of a choose card take several choices.
	Multiple bool
	// Refs are the IDs of contacts, of skills or of one connector.
	Refs []string
}

// refs is how many IDs a kind of card takes; choose takes none and
// send, which no bot asks, is absent.
var refs = map[Kind]int{KindChoose: 0, KindContact: MaxChoices, KindSkill: MaxSkills, KindConnector: 1}

// Check refuses a draft past its limits, of a kind no bot asks, and one
// with what its kind does not take.
func Check(d Draft) error {
	most, ok := refs[d.Kind]
	if !ok || !written(d.Message, 1, MaxMessageRunes, true) || !plain(d.Context) ||
		d.Multiple && d.Kind != KindChoose {
		return ErrDraft
	}
	if d.Kind == KindChoose {
		return checkChoices(d)
	}
	if len(d.Choices) > 0 || len(d.Refs) < 1 || len(d.Refs) > most {
		return ErrDraft
	}
	for i, ref := range d.Refs {
		if !written(ref, 1, maxRefRunes, false) || slices.Contains(d.Refs[:i], ref) {
			return ErrDraft
		}
	}
	return nil
}

func checkChoices(d Draft) error {
	if len(d.Refs) > 0 || len(d.Choices) < 1 || len(d.Choices) > MaxChoices {
		return ErrDraft
	}
	titles := map[string]bool{}
	recommended := 0
	for _, c := range d.Choices {
		title := strings.TrimSpace(c.Title)
		if c.Const != "" || titles[title] || !written(c.Title, 1, MaxTitleRunes, false) ||
			!written(c.Note, 0, MaxNoteRunes, false) {
			return ErrDraft
		}
		titles[title] = true
		if c.Recommended {
			recommended++
		}
	}
	if recommended > 1 && !d.Multiple {
		return ErrDraft
	}
	return nil
}

// tag finds the start of an HTML tag or comment.
var tag = regexp.MustCompile(`<[A-Za-z/!]`)

// plain says whether s may be a card's context: none, or plain text
// that holds no address, no Markdown link and no tag.
func plain(s string) bool {
	if s == "" {
		return true
	}
	lower := strings.ToLower(s)
	return written(s, 1, MaxContextRunes, true) && !strings.Contains(lower, "://") &&
		!strings.Contains(lower, "www.") && !strings.Contains(s, "](") && !tag.MatchString(s)
}

// written says whether s is text of at most most characters and, space
// around it aside, at least least, with no control character and none
// that turns the direction of the text around it. lines allows line
// breaks.
func written(s string, least, most int, lines bool) bool {
	bad := func(r rune) bool {
		if lines && (r == '\n' || r == '\r' || r == '\t') {
			return false
		}
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || unicode.In(r, unicode.Zl, unicode.Zp)
	}
	return utf8.ValidString(s) && !strings.ContainsFunc(s, bad) &&
		utf8.RuneCountInString(strings.TrimSpace(s)) >= least && utf8.RuneCountInString(s) <= most
}
