package task

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of a task.
const (
	// MaxTitleRunes is the longest a title is.
	MaxTitleRunes = 100
	// MaxTextRunes is the longest the text is. Longer text is a document
	// the task links.
	MaxTextRunes = 8000
	// MaxNoteRunes is the longest the note of a move is.
	MaxNoteRunes = 2000
	// MaxLinks is how many links a task holds.
	MaxLinks = 20
	// MaxLinkRunes is the longest a link is.
	MaxLinkRunes = 512
	// MaxReaders is how many readers are added beside the parties.
	MaxReaders = 20
)

// The refusals of what a task holds.
var (
	ErrTitle = errorx.NewWithCode(errorx.KindInvalidArgument, "task.title",
		fmt.Sprintf("a title is 1 to %d characters on one line", MaxTitleRunes),
		map[string]string{"max": strconv.Itoa(MaxTitleRunes)})
	ErrText = errorx.NewWithCode(errorx.KindInvalidArgument, "task.text",
		"a task's text is Markdown with no file in it", nil)
	ErrTextLong = errorx.NewWithCode(errorx.KindInvalidArgument, "task.text_long",
		fmt.Sprintf("a task's text is at most %d characters: put the rest in a page and link it", MaxTextRunes),
		map[string]string{"max": strconv.Itoa(MaxTextRunes)})
	ErrDue = errorx.NewWithCode(errorx.KindInvalidArgument, "task.due",
		"a due date is a day as YYYY-MM-DD or a time in RFC 3339", nil)
	ErrLinks = errorx.NewWithCode(errorx.KindInvalidArgument, "task.links",
		fmt.Sprintf("a task holds at most %d links, each once", MaxLinks),
		map[string]string{"max": strconv.Itoa(MaxLinks)})
	ErrReaders = errorx.NewWithCode(errorx.KindInvalidArgument, "task.readers",
		fmt.Sprintf("a task has at most %d added readers, each once", MaxReaders),
		map[string]string{"max": strconv.Itoa(MaxReaders)})
	// ErrChanged refuses a write of the title, the text, the due date or
	// a link that names another version than the task has.
	ErrChanged = errorx.NewWithCode(errorx.KindAborted, "task.changed",
		"the task changed since it was read: read it again", nil)
)

// fileRef is a markdown link or image whose target is a file of a
// document.
var fileRef = regexp.MustCompile(`\]\(\s*<?file:`)

// CheckTitle refuses what is no title.
func CheckTitle(s string) error {
	if !line(s) || !within(s, 1, MaxTitleRunes) {
		return ErrTitle
	}
	return nil
}

// CheckText refuses a text that is too long, holds a control character
// or holds a file. It may be empty.
func CheckText(s string) error {
	if utf8.RuneCountInString(s) > MaxTextRunes {
		return ErrTextLong
	}
	if !text(s) || fileRef.MatchString(s) {
		return ErrText
	}
	return nil
}

// CheckDue refuses a due date that is neither a day nor a time. An
// empty one is none.
func CheckDue(s string) error {
	if s == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, s); err == nil {
		return nil
	}
	if _, err := time.Parse(time.RFC3339, s); err == nil {
		return nil
	}
	return ErrDue
}

// CheckLinks refuses too many links, a repeated one and one that is no
// line of text. What a link names, its keeper checks.
func CheckLinks(links []string) error {
	return each(links, MaxLinks, MaxLinkRunes, ErrLinks)
}

// CheckReaders refuses too many added readers, a repeated one and an
// empty one.
func CheckReaders(readers []string) error {
	return each(readers, MaxReaders, MaxLinkRunes, ErrReaders)
}

// each refuses more than most values, a value of no or over runes
// characters or of more than one line, and one given twice.
func each(values []string, most, runes int, refusal error) error {
	if len(values) > most {
		return refusal
	}
	for i, v := range values {
		if !line(v) || !within(v, 1, runes) || slices.Contains(values[:i], v) {
			return refusal
		}
	}
	return nil
}

// within reports whether s is at most most characters long, and has at
// least least once the space around it is taken off.
func within(s string, least, most int) bool {
	return utf8.RuneCountInString(strings.TrimSpace(s)) >= least && utf8.RuneCountInString(s) <= most
}

// text is valid UTF-8 with no control character but tab and the line
// ends.
func text(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\n' && r != '\r' || r == 0x7f
	})
}

// line is text on one line.
func line(s string) bool {
	return text(s) && !strings.ContainsAny(s, "\r\n")
}
