// Package document owns the hub's documents: a title, a description and
// content in md, html or txt, which every participant reads and writes
// (ADR-0219 decision 18).
package document

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// Format is how a document's content is written.
type Format string

// The formats a document's content is in.
const (
	FormatMarkdown Format = "md"
	FormatHTML     Format = "html"
	FormatText     Format = "txt"
)

// Formats are the formats a document may be in.
var Formats = []Format{FormatMarkdown, FormatHTML, FormatText}

// The limits on what a document says. Content is counted in bytes of
// UTF-8, so that a bot reading the largest document in one tool answer
// still stays within what the daemon carries; a title and a description
// in characters.
const (
	MaxContentBytes  = 256 << 10
	MaxTitleRunes    = 200
	MaxDescribeRunes = 1000
)

// Summary is a document without its content, as a list shows it.
type Summary struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Format      Format `json:"format"`
	// Author is the participant that created the document.
	Author string `json:"author"`
	// Editor is the participant that last changed it, its author until
	// another does.
	Editor    string    `json:"editor"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
}

// Document is a document with its content.
type Document struct {
	Summary
	Content string `json:"content"`
}

// Draft is what a participant writes of a document. Who wrote it is the
// caller's identity, never the draft's.
type Draft struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Content     string `json:"content"`
	Format      Format `json:"format"`
}

var (
	// ErrTitle is a document with no title, or one too long.
	ErrTitle = errorx.New(errorx.KindInvalidArgument,
		fmt.Sprintf("a document needs a title of at most %d characters", MaxTitleRunes))
	// ErrDescription is a description too long.
	ErrDescription = errorx.New(errorx.KindInvalidArgument,
		fmt.Sprintf("a document's description is at most %d characters", MaxDescribeRunes))
	// ErrFormat is content in a format the hub does not keep.
	ErrFormat = errorx.New(errorx.KindInvalidArgument, "a document's format is md, html or txt")
	// ErrTooLarge is content over MaxContentBytes.
	ErrTooLarge = errorx.New(errorx.KindInvalidArgument,
		fmt.Sprintf("a document's content is at most %d bytes (%d KiB)", MaxContentBytes, MaxContentBytes>>10))
	// ErrEncoding is content, a title or a description that is not UTF-8.
	ErrEncoding = errorx.New(errorx.KindInvalidArgument, "a document is text in UTF-8")
	// ErrAuthor is a writer that is no participant of the hub.
	ErrAuthor = errorx.New(errorx.KindInvalidArgument, "a document is written by a participant")
	// ErrUnknown is a document the hub does not hold.
	ErrUnknown = errorx.New(errorx.KindNotFound, "no such document")
)

// valid answers d with its title trimmed, or why it cannot be kept.
func (d Draft) valid() (Draft, error) {
	if !utf8.ValidString(d.Title) || !utf8.ValidString(d.Description) || !utf8.ValidString(d.Content) {
		return Draft{}, ErrEncoding
	}
	d.Title = strings.TrimSpace(d.Title)
	if d.Title == "" || utf8.RuneCountInString(d.Title) > MaxTitleRunes {
		return Draft{}, ErrTitle
	}
	if utf8.RuneCountInString(d.Description) > MaxDescribeRunes {
		return Draft{}, ErrDescription
	}
	if !slices.Contains(Formats, d.Format) {
		return Draft{}, ErrFormat
	}
	if len(d.Content) > MaxContentBytes {
		return Draft{}, ErrTooLarge
	}
	return d, nil
}
