// Package skilltext is the rules of a skill's text, which the platform,
// the desktop app and garam's public list share (ADR-0431 decision 11):
// how a SKILL.md is read, which texts are refused and how one is named
// by its bytes.
package skilltext

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/garamsh/garam/lib/errorx"
)

// The bounds of one skill.
const (
	// MaxNameRunes is the most characters a skill's name holds.
	MaxNameRunes = 100
	// MaxSummaryRunes is the most characters of the line that says
	// what a skill is for.
	MaxSummaryRunes = 200
	// MaxBodyBytes is the most bytes of UTF-8 a skill's text holds.
	MaxBodyBytes = 64 << 10
	// MaxHeadBytes is the most bytes the head of a file holds.
	MaxHeadBytes = 8 << 10
)

// Text is what a bot is given of a skill, and what the screen that adds
// it shows, character for character.
type Text struct {
	Name, Summary, Body string
}

// Error is a text that is refused.
type Error struct {
	coded
	// Line is the line of the body that holds the character refused,
	// counted from 1, and 0 where the refusal is of no line of it.
	Line int
}

// Unwrap answers the coded refusal.
func (e *Error) Unwrap() error { return e.coded }

// coded keeps the refusal's own kind and reason reachable through a
// typed error.
type coded = errorx.Error

func refused(line int, format string, args ...any) error {
	return &Error{Line: line, coded: errorx.NewWithReason(
		errorx.KindInvalidArgument,
		errorx.Reason{Code: "skill.text"},
		fmt.Sprintf(format, args...),
	)}
}

// Parse reads a SKILL.md. The head, which is what stands between a
// first line of `---` and the next such line, gives the name and the
// summary by its `name` and `description` and is no part of the body;
// its other keys are dropped. A file with no head, or with one that is
// never closed, is all body. A carriage return before a line feed is
// dropped, and nothing else of the body is changed: a command, a file
// named with `@` and an HTML comment are words like any other.
//
// Parse refuses no text for what it holds; Check does.
func Parse(file []byte) (Text, error) {
	s := strings.TrimPrefix(string(file), "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	head, body, found := split(s)
	if !found {
		return Text{Body: s}, nil
	}
	if len(head) > MaxHeadBytes {
		return Text{}, refused(0, "a skill file's head is at most %d bytes", MaxHeadBytes)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(head), &doc); err != nil {
		// The parser's message quotes the head, which no error holds.
		return Text{}, refused(0, "the skill file's head is not YAML")
	}
	if aliased(&doc) {
		return Text{}, refused(0, "the skill file's head uses a YAML alias")
	}
	t := Text{Body: body}
	if len(doc.Content) == 0 {
		return t, nil
	}
	keys := doc.Content[0]
	if keys.Kind != yaml.MappingNode {
		return Text{}, refused(0, "the skill file's head is not a list of keys")
	}
	for i := 0; i+1 < len(keys.Content); i += 2 {
		key, value := keys.Content[i].Value, keys.Content[i+1]
		if key != "name" && key != "description" {
			continue
		}
		if value.Kind != yaml.ScalarNode {
			return Text{}, refused(0, "the skill file's %s is not text", key)
		}
		var line string
		if value.Tag != "!!null" {
			line = oneLine(value.Value)
		}
		if key == "name" {
			t.Name = line
		} else {
			t.Summary = cut(line, MaxSummaryRunes)
		}
	}
	return t, nil
}

// split answers the head of s and what follows it, and false where s
// has no head.
func split(s string) (head, body string, found bool) {
	first, rest, ok := strings.Cut(s, "\n")
	if !ok || !marks(first) {
		return "", "", false
	}
	for at := 0; at < len(rest); {
		line, _, more := strings.Cut(rest[at:], "\n")
		end := at + len(line)
		if more {
			end++
		}
		if marks(line) {
			return rest[:at], rest[end:], true
		}
		at = end
	}
	return "", "", false
}

// marks says whether line opens or closes a head.
func marks(line string) bool { return strings.TrimRight(line, " \t") == "---" }

// aliased says whether n or a node under it is an alias, by which a
// short head stands for a very large one.
func aliased(n *yaml.Node) bool {
	if n.Kind == yaml.AliasNode {
		return true
	}
	for _, c := range n.Content {
		if aliased(c) {
			return true
		}
	}
	return false
}

// oneLine answers s as one line. Only the line breaks of a YAML block
// become spaces: any other character stays for Check to see.
func oneLine(s string) string {
	return strings.ReplaceAll(strings.Trim(s, " \t\n"), "\n", " ")
}

// cut answers s up to its n-th character.
func cut(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// Check refuses a text that no bot is given: one with no name or no
// body, one past its bounds, one that is not UTF-8, or one that holds a
// character nobody sees or one that turns the direction of the text.
func Check(t Text) error {
	switch {
	case !utf8.ValidString(t.Name) || !utf8.ValidString(t.Summary) || !utf8.ValidString(t.Body):
		return refused(0, "a skill is UTF-8 text")
	case t.Name == "":
		return refused(0, "a skill has a name")
	case utf8.RuneCountInString(t.Name) > MaxNameRunes:
		return refused(0, "a skill's name is at most %d characters", MaxNameRunes)
	case utf8.RuneCountInString(t.Summary) > MaxSummaryRunes:
		return refused(0, "a skill's summary is at most %d characters", MaxSummaryRunes)
	case strings.TrimSpace(t.Body) == "":
		return refused(0, "a skill has a text")
	case len(t.Body) > MaxBodyBytes:
		return refused(0, "a skill's text is at most %d bytes", MaxBodyBytes)
	}
	for _, line := range []string{t.Name, t.Summary} {
		if strings.ContainsAny(line, "\r\n") || unseenLine(line) != 0 {
			return refused(0, "a skill's name and summary are one line each, "+
				"with no character nobody sees")
		}
	}
	if line := unseenLine(t.Body); line != 0 {
		return refused(line, "line %d of the skill's text holds a character nobody sees", line)
	}
	return nil
}

// Plain says whether s is one line with no character nobody sees, as
// what is shown beside a text is to be: a path, an author, a licence's
// name.
func Plain(s string) bool { return !strings.ContainsAny(s, "\r\n") && Visible(s) }

// Visible says whether every character of s is one a reader sees, by the
// rule of a skill's text.
func Visible(s string) bool { return unseenLine(s) == 0 }

// Sum answers the SHA-256 of body's bytes in lower-case hex, by which a
// text is told from another.
func Sum(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// unseenLine answers the line, counted from 1, of the first character
// of s that a reader does not see, and 0 where there is none. Tab and
// line feed are seen, and so is the carriage return before a line feed.
// The joiner and the selector that emoji are written with are taken
// between emoji alone.
func unseenLine(s string) int {
	runes := []rune(s)
	at := func(i int) rune {
		if i < 0 || i >= len(runes) {
			return 0
		}
		return runes[i]
	}
	line := 1
	for i, r := range runes {
		switch {
		case r == '\n':
			line++
		case r == '\t', r == '\r' && at(i+1) == '\n':
		case r == zeroWidthJoiner:
			before := at(i - 1)
			if before == emojiSelector {
				before = at(i - 2)
			}
			if !emoji(before) || !emoji(at(i+1)) {
				return line
			}
		case r == emojiSelector:
			// A keycap is a digit, # or * with the selector and the
			// enclosing mark.
			keycap := strings.ContainsRune("0123456789#*", at(i-1)) && at(i+1) == enclosingKeycap
			if !emoji(at(i-1)) && !keycap {
				return line
			}
		case unseen(r):
			return line
		}
	}
	return 0
}

const (
	zeroWidthJoiner = '\u200d'
	emojiSelector   = '\ufe0f'
	enclosingKeycap = '\u20e3'
)

// unseen says whether r is a control, a character nobody sees or one
// that turns the direction of the text.
func unseen(r rune) bool {
	return unicode.IsControl(r) ||
		unicode.In(r, unicode.Zl, unicode.Zp, unicode.Variation_Selector,
			unicode.Other_Default_Ignorable_Code_Point) ||
		unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r)
}

// emoji says whether r is drawn as a picture: the symbols, the planes
// emoji are kept in with their skin tones, and the few emoji that are
// punctuation, arrows or letters.
func emoji(r rune) bool {
	return unicode.Is(unicode.So, r) || r >= 0x1f000 && r <= 0x1faff ||
		strings.ContainsRune("\u203c\u2049\u2139\u2194\u2195\u25fb\u25fc\u25fd\u25fe\u2934\u2935\u3030", r)
}
