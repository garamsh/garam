package document

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// The documents and folders of the hub become a personal Cowork's
// pages, canvases and drawers (ADR-0300). This file says what each one
// becomes; disk.Store.Keep keeps it.

// Names given to a document or folder whose title makes no name.
const (
	UntitledDocument = "Document"
	UntitledFolder   = "Folder"
)

// lineBreaks are what a name holds on one line as a space.
var lineBreaks = regexp.MustCompile(`[\t\r\n]+`)

// NameFrom is the node name a title written before Cowork makes, as the
// organization's move makes it (platform migration 000130): a "/"
// becomes a "-", a line break or a tab a space, the spaces and dots it
// starts with go, and it is cut to MaxNameRunes. A title that leaves no
// name is untitled.
func NameFrom(title, untitled string) string {
	s := lineBreaks.ReplaceAllString(strings.ReplaceAll(title, "/", "-"), " ")
	s = strings.TrimLeft(s, " . 　")
	s = CutName(s, MaxNameRunes)
	if n, err := NodeName(s); err != nil || n != s {
		return untitled
	}
	return s
}

// CutName is s cut to at most limit characters, without the spaces it
// would then end with.
func CutName(s string, limit int) string {
	if utf8.RuneCountInString(s) > limit {
		s = string([]rune(s)[:limit])
	}
	return strings.TrimSpace(s)
}

// MovedBody is the body a document becomes: a description, which a node
// has no place for, opens a page's body as a paragraph where the body
// still fits; a canvas keeps its content as it is.
func MovedBody(format Format, description, content string) string {
	if format == FormatCanvas || strings.TrimSpace(description) == "" {
		return content
	}
	body := description + "\n\n" + content
	if len(body) > MaxContentBytes {
		return content
	}
	return body
}

// MovedType is the type of node a document of format becomes.
func MovedType(format Format) NodeType {
	if format == FormatCanvas {
		return NodeCanvas
	}
	return NodePage
}

// MovedKind is the kind of node version a document's version of kind
// becomes: its first is made, and every later one an edit.
func MovedKind(kind Kind) string {
	if kind == KindCreate {
		return VersionCreate
	}
	return VersionEdit
}
