package workredact

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// terminal takes out of a text that comes in pieces what a terminal takes as an order: its escape
// sequences with the text inside them, and its control characters but the tab and the line's ends. A
// NUL and a sequence that moves the cursor part what stands on their two sides, so a space is left of
// each. A line's end closes a sequence, so that one left open hides no more than its line.
type terminal struct {
	state terminalState
	// partial is the start of a character that the last piece ended in.
	partial string
}

type terminalState int

const (
	ground terminalState = iota
	escape
	// intermediate is an escape of three characters or more, such as ESC ( B.
	intermediate
	sequence
	// stringed is inside OSC, DCS and their like, which a BEL or ST closes.
	stringed
	stringedEscape
)

// write answers the next piece without its orders.
func (t *terminal) write(piece string) string {
	text := t.partial + piece
	t.partial = ""
	var out strings.Builder
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == utf8.RuneError && size == 1 {
			if !utf8.FullRuneInString(text[i:]) {
				t.partial = text[i:]
				break
			}
			// A byte of an 8-bit control stands alone.
			if b := text[i]; b >= 0x80 && b <= 0x9f {
				r = rune(b)
			}
		}
		parts := r == 0 || t.state == sequence && strings.ContainsRune("ABCDEFGHfd`", r)
		switch {
		case t.takes(r):
			out.WriteString(text[i : i+size])
		case parts:
			out.WriteByte(' ')
		}
		i += size
	}
	return out.String()
}

// end answers what is left of the text's last character, at its end.
func (t *terminal) end() string {
	left := t.partial
	*t = terminal{}
	// A character that never ended is no order, and is shown as one that is not known.
	if left != "" {
		return string(utf8.RuneError)
	}
	return ""
}

// takes says whether r is part of the text, and follows the order it is otherwise part of.
func (t *terminal) takes(r rune) bool {
	if r == '\n' || r == '\r' {
		t.state = ground
		return true
	}
	control := r < 0x20 && r != '\t' || r >= 0x7f && r <= 0x9f
	switch t.state {
	case escape:
		switch {
		case r == '[':
			t.state = sequence
		case r == ']' || r == 'P' || r == 'X' || r == '^' || r == '_':
			t.state = stringed
		case r >= 0x20 && r <= 0x2f:
			t.state = intermediate
		case r >= 0x30 && r <= 0x7e:
			t.state = ground
		case r == 0x1b:
		default:
			t.state = ground
			return !control
		}
		return false
	case intermediate, sequence:
		last := rune(0x3f)
		if t.state == intermediate {
			last = 0x2f
		}
		switch {
		case r >= 0x20 && r <= last:
		case r > last && r <= 0x7e:
			t.state = ground
		case r == 0x1b:
			t.state = escape
		case control:
		default:
			t.state = ground
			return true
		}
		return false
	case stringed:
		switch r {
		case 0x07, 0x9c:
			t.state = ground
		case 0x1b:
			t.state = stringedEscape
		}
		return false
	case stringedEscape:
		if r == '\\' {
			t.state = ground
			return false
		}
		t.state = escape
		return t.takes(r)
	}
	switch r {
	case 0x1b:
		t.state = escape
	case 0x9b:
		t.state = sequence
	case 0x90, 0x98, 0x9d, 0x9e, 0x9f:
		t.state = stringed
	}
	return !control
}

// unescaped is a line with escapes undone, and where in the line each of its bytes came from: the
// bytes [from, to).
type unescaped struct {
	text     string
	from, to []int
}

// undo answers u with each %XX and each JSON escape undone once, and false where it holds none.
func (u unescaped) undo() (unescaped, bool) {
	if !strings.ContainsAny(u.text, `%\`) {
		return u, false
	}
	var out strings.Builder
	var next unescaped
	found := false
	for i := 0; i < len(u.text); {
		said, size := unescape(u.text[i:])
		if size == 0 {
			said, size = u.text[i:i+1], 1
		} else {
			found = true
		}
		from, to := i, i+size
		if u.from != nil {
			from, to = u.from[i], u.to[i+size-1]
		}
		for range len(said) {
			next.from, next.to = append(next.from, from), append(next.to, to)
		}
		out.WriteString(said)
		i += size
	}
	next.text = out.String()
	return next, found
}

// unescape answers what the escape text begins with says, and its length, 0 where it begins with
// none.
func unescape(text string) (string, int) {
	switch {
	case len(text) >= 3 && text[0] == '%':
		if b, err := strconv.ParseUint(text[1:3], 16, 8); err == nil {
			return string([]byte{byte(b)}), 3
		}
	case len(text) >= 2 && text[0] == '\\':
		switch text[1] {
		case '/', '"', '\\':
			return text[1:2], 2
		case 'n':
			return "\n", 2
		case 'r':
			return "\r", 2
		case 't':
			return "\t", 2
		case 'u':
			r, ok := codeUnit(text)
			if !ok {
				break
			}
			if utf16.IsSurrogate(r) {
				if low, ok := codeUnit(text[6:]); ok {
					return string(utf16.DecodeRune(r, low)), 12
				}
			}
			return string(r), 6
		}
	}
	return "", 0
}

// codeUnit reads the \uXXXX text begins with.
func codeUnit(text string) (rune, bool) {
	if len(text) < 6 || text[0] != '\\' || text[1] != 'u' {
		return 0, false
	}
	n, err := strconv.ParseUint(text[2:6], 16, 32)
	return rune(n), err == nil
}
