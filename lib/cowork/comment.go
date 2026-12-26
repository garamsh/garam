package cowork

import (
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of the comments on a page.
const (
	// MaxCommentBytes is the longest a comment is.
	MaxCommentBytes = 8 << 10
	// MaxThreads is how many conversations on one page are open.
	MaxThreads = 500
	// MaxThreadComments is how many comments one conversation holds.
	MaxThreadComments = 200
	// MaxQuoteRunes is the longest the words a conversation is on are.
	MaxQuoteRunes = 2000
	// ContextUnits is how much of the body on each side of the words is
	// kept with them, in UTF-16 code units.
	ContextUnits = 32
	// nearUnits is how much of it must stand beside words found where
	// the place already was.
	nearUnits = 8
)

// The refusals of a comment and of its place.
var (
	ErrComment = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.comment",
		"a comment is 1 byte to 8 KiB of text", nil)
	ErrPlace = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.place",
		"a place is 1 to 2000 characters of the page's body, not all of them blank", nil)
	ErrPlaceGone = errorx.NewWithCode(errorx.KindAborted, "cowork.place_gone",
		"the page does not hold those words there: read it again", nil)
	ErrPlaceRepeated = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.place_repeated",
		"the page holds those words more than once: name the block, or quote more of the text around them", nil)
)

// CheckComment refuses what is no comment.
func CheckComment(s string) error {
	if strings.TrimSpace(s) == "" || len(s) > MaxCommentBytes || !text(s) {
		return ErrComment
	}
	return nil
}

// Span is a stretch of a body, from Start up to End, in UTF-16 code
// units, as Yjs and a browser count.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Quote is the words a conversation is on, as the body's markdown held
// them when it began, with what stood on each side.
type Quote struct {
	Text   string `json:"text"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Repeated says that the body held the same words between the same
	// sides elsewhere too, so they alone never tell the place again.
	Repeated bool `json:"repeated,omitempty"`
}

// Hint is what whoever begins a conversation says beside the words.
type Hint struct {
	// At is where the words start, for a screen that shows them; nil
	// where it is not known.
	At *int
	// Within is the block the words start in, for a bot; nil where it
	// names none.
	Within *Span
}

// Pin answers where in body the words q names are, and the quote to
// keep of them. The words that start at the hint are the ones meant.
// Without it, they are those that start in the block and stand between
// the sides q gives, and there must be one: Pin never picks.
func Pin(body string, q Quote, h Hint) (Span, Quote, error) {
	if !utf8.ValidString(q.Text) || strings.TrimSpace(q.Text) == "" || utf8.RuneCountInString(q.Text) > MaxQuoteRunes {
		return Span{}, Quote{}, ErrPlace
	}
	b, n := utf16.Encode([]rune(body)), len(utf16.Encode([]rune(q.Text)))
	all := occurrences(b, q.Text)
	if h.At != nil && slices.Contains(all, *h.At) {
		s := Span{*h.At, *h.At + n}
		return s, quoteOf(b, s), nil
	}
	var found []int
	for _, at := range all {
		if h.Within != nil && (at < h.Within.Start || at >= h.Within.End) {
			continue
		}
		if q.sides(b, Span{at, at + n}, ContextUnits) {
			found = append(found, at)
		}
	}
	switch len(found) {
	case 0:
		return Span{}, Quote{}, ErrPlaceGone
	case 1:
		s := Span{found[0], found[0] + n}
		return s, quoteOf(b, s), nil
	}
	return Span{}, Quote{}, ErrPlaceRepeated
}

// Hold answers where in body the conversation on q stands now. s is
// where its two ends were carried to; it is empty where every character
// between them was deleted, which a revert and a take-back do to words
// they bring back. It reports false where the place is lost: a
// conversation with no place is better than one on other words.
func Hold(body string, s Span, q Quote) (Span, bool) {
	b := utf16.Encode([]rune(body))
	s.Start = min(max(s.Start, 0), len(b))
	s.End = min(max(s.End, s.Start), len(b))
	held := string(utf16.Decode(b[s.Start:s.End]))
	if held == q.Text {
		return s, true
	}
	n := len(utf16.Encode([]rune(q.Text)))
	var near, far []Span
	for _, at := range occurrences(b, q.Text) {
		o := Span{at, at + n}
		if o.Start <= s.End && o.End >= s.Start && q.sides(b, o, nearUnits) {
			near = append(near, o)
		}
		if q.sides(b, o, ContextUnits) {
			far = append(far, o)
		}
	}
	switch {
	case len(near) == 1:
		return near[0], true
	case strings.TrimSpace(held) != "":
		return s, true
	case len(near) == 0 && len(far) == 1 && quoteOf(b, far[0]) == q:
		return far[0], true
	}
	return Span{}, false
}

// Run is a stretch a later body keeps of an earlier one: Len units at
// From in the earlier and at To in the later.
type Run struct{ From, To, Len int }

// Carry answers where s of an earlier body stands in a later one that
// keeps runs of it, in order. What was put in at either end stays out,
// and what was put in between stays in. A span whose every character
// went is empty, where it stood.
func Carry(s Span, runs []Run) Span {
	out, at, found := Span{}, 0, false
	for _, r := range runs {
		from, to := max(s.Start, r.From), min(s.End, r.From+r.Len)
		if from < to {
			if !found {
				out.Start, found = r.To+from-r.From, true
			}
			out.End = r.To + to - r.From
		}
		if r.From < s.Start {
			at = r.To + min(r.Len, s.Start-r.From)
		}
	}
	if !found {
		return Span{at, at}
	}
	return out
}

// occurrences answers where in b the words start, each place they do.
func occurrences(b []uint16, words string) []int {
	w := utf16.Encode([]rune(words))
	var out []int
	for at := 0; len(w) > 0 && at+len(w) <= len(b); at++ {
		if b[at] == w[0] && slices.Equal(b[at:at+len(w)], w) {
			out = append(out, at)
		}
	}
	return out
}

// quoteOf is the quote of what s of b holds.
func quoteOf(b []uint16, s Span) Quote {
	q := Quote{
		Text:   string(utf16.Decode(b[s.Start:s.End])),
		Before: string(utf16.Decode(b[whole(b, max(s.Start-ContextUnits, 0)):s.Start])),
		After:  string(utf16.Decode(b[s.End:whole(b, min(s.End+ContextUnits, len(b)))])),
	}
	for _, at := range occurrences(b, q.Text) {
		if at != s.Start && q.sides(b, Span{at, at + s.End - s.Start}, ContextUnits) {
			q.Repeated = true
		}
	}
	return q
}

// whole moves at off the middle of a character of two units.
func whole(b []uint16, at int) int {
	if at > 0 && at < len(b) && utf16.IsSurrogate(rune(b[at])) && b[at] >= 0xdc00 {
		return at + 1
	}
	return at
}

// sides reports whether up to limit units of each side q keeps stand
// beside s.
func (q Quote) sides(b []uint16, s Span, limit int) bool {
	before, after := utf16.Encode([]rune(q.Before)), utf16.Encode([]rune(q.After))
	before = before[max(len(before)-limit, 0):]
	after = after[:min(len(after), limit)]
	return s.Start >= len(before) && slices.Equal(b[s.Start-len(before):s.Start], before) &&
		s.End+len(after) <= len(b) && slices.Equal(b[s.End:s.End+len(after)], after)
}
