// Package workredact takes secrets out of what a task's steps say before a place reports it (bot
// ADR 0117 decision 4): the values the place knows, what has the form of a key, and the whole output
// of a call that reads a file of secrets. Both kinds of place use it, on the whole text and before it
// is cut to its size.
package workredact

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/garamsh/garam/bot/api/secretform"
)

const (
	// Mark stands for what was taken out.
	Mark = "[redacted]"
	// shortest is the fewest characters of a value that is looked for: a shorter one, such as "1",
	// "true" or "bot", would take out text that says nothing of it.
	shortest = 6
	// longest is the most bytes of one line that is looked through. A longer one is taken out whole,
	// so that a line that never ends is not held without limit.
	longest = 256 << 10
)

// Redactor takes out what one task's place knows and what has the form of a secret. It is safe for
// concurrent use.
type Redactor struct {
	mu     sync.RWMutex
	values []value
}

// value is one text looked for, and the fewest bytes from where it is found to where it may be found
// again.
type value struct {
	text   string
	period int
}

// New answers a Redactor for a task whose environment and place hold values.
func New(values []string) *Redactor {
	r := &Redactor{}
	r.Add(values...)
	return r
}

// Add takes the values the place gets while the task runs. What was answered before is not taken
// back. A value of several lines is looked for line by line, however the lines are indented, and
// each is also looked for as JSON writes it, as a URL does, and in base64.
func (r *Redactor) Add(values ...string) {
	var texts []string
	for _, v := range values {
		lines := strings.FieldsFunc(v, isBreak)
		for _, line := range lines {
			if line = strings.TrimSpace(line); utf8.RuneCountInString(line) >= shortest {
				texts = append(texts, line)
				texts = append(texts, written(line)...)
			}
		}
		if len(lines) > 1 && utf8.RuneCountInString(v) >= shortest {
			texts = append(texts, encoded(v)...)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, text := range texts {
		if !slices.ContainsFunc(r.values, func(known value) bool { return known.text == text }) {
			r.values = append(r.values, value{text, period(text)})
		}
	}
}

// written answers v as other writings of it have it.
func written(v string) []string {
	var found []string
	for _, html := range []bool{true, false} {
		var out bytes.Buffer
		encoder := json.NewEncoder(&out)
		encoder.SetEscapeHTML(html)
		if encoder.Encode(v) == nil {
			found = append(found, strings.TrimSuffix(strings.TrimPrefix(out.String(), `"`), "\"\n"))
		}
	}
	query := url.QueryEscape(v)
	for _, escaped := range []string{query, strings.ReplaceAll(query, "+", "%20"), url.PathEscape(v)} {
		found = append(found, escaped, escapes.ReplaceAllStringFunc(escaped, strings.ToLower))
	}
	return append(found, encoded(v)...)
}

var escapes = regexp.MustCompile(`%[0-9A-F]{2}`)

// encoded answers the base64 characters that v alone settles, wherever in a group of three bytes it
// begins.
func encoded(v string) []string {
	var found []string
	for _, encoding := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		for before := range 3 {
			all := encoding.EncodeToString(append(make([]byte, before), v...))
			from, to := (before*8+5)/6, (before+len(v))*8/6
			if to-from >= shortest {
				found = append(found, all[from:to])
			}
		}
	}
	return found
}

// period is the least shift at which text can be found again after itself.
func period(text string) int {
	border := make([]int, len(text))
	for i, k := 1, 0; i < len(text); i++ {
		for k > 0 && text[i] != text[k] {
			k = border[k-1]
		}
		if text[i] == text[k] {
			k++
		}
		border[i] = k
	}
	return len(text) - border[len(text)-1]
}

// Text answers s with its secrets taken out.
func (r *Redactor) Text(s string) string {
	stream := r.Stream()
	return stream.Write(s) + stream.End()
}

// Stream takes secrets out of a text that comes in pieces. What it answers, put together, is what
// [Redactor.Text] answers for the pieces put together. A Stream is used by one goroutine at a time.
type Stream struct {
	r *Redactor
	// held is the line that has not ended, which may still turn out to hold a secret.
	held strings.Builder
	// block says that a PEM block began and has not ended.
	block bool
	// over says that the line in hand passed longest, and the rest of it is dropped.
	over bool
	// tail is the end of what was dropped of it, where a PEM block's mark may have begun.
	tail string
}

// Stream answers a Stream for one text.
func (r *Redactor) Stream() *Stream { return &Stream{r: r} }

// Write takes the next piece and answers what is now known of the text.
func (s *Stream) Write(piece string) string {
	var out strings.Builder
	for piece != "" {
		end := strings.IndexFunc(piece, isBreak)
		part := piece
		if end >= 0 {
			part = piece[:end]
		}
		if !s.over && s.held.Len()+len(part) > longest {
			s.over = true
			s.skim(s.held.String())
			s.held.Reset()
			out.WriteString(Mark)
		}
		if s.over {
			s.skim(part)
		} else {
			s.held.WriteString(part)
		}
		if end < 0 {
			break
		}
		out.WriteString(s.End())
		out.WriteByte(piece[end])
		piece = piece[end+1:]
	}
	return out.String()
}

// End answers what is left of the line in hand, at the text's end.
func (s *Stream) End() string {
	line := s.held.String()
	s.held.Reset()
	s.over, s.tail = false, ""
	return s.line(line)
}

// markRoom is more than the longest line that begins or ends a PEM block.
const markRoom = 256

// skim looks through a dropped piece of a line for where a PEM block begins and ends.
func (s *Stream) skim(piece string) {
	text := s.tail + piece
	if strings.Contains(text, "-----") {
		clean, _ := plain(text)
		s.blocks(clean)
	}
	s.tail = text[max(0, len(text)-markRoom):]
}

// line answers one whole line with its secrets taken out.
func (s *Stream) line(line string) string {
	if line == "" {
		return ""
	}
	// A colour a tool wrote into the line parts no secret from itself.
	text, at := plain(line)
	var found []secretform.Span
	s.r.mu.RLock()
	for _, v := range s.r.values {
		for from := 0; from < len(text); {
			i := strings.Index(text[from:], v.text)
			if i < 0 {
				break
			}
			found = append(found, secretform.Span{Start: from + i, End: from + i + len(v.text)})
			from += i + v.period
		}
	}
	s.r.mu.RUnlock()
	found = append(found, secretform.Find(text)...)
	found = append(found, s.blocks(text)...)
	if at != nil {
		for i, f := range found {
			found[i] = secretform.Span{Start: at[f.Start], End: at[f.End-1] + 1}
		}
	}
	return without(line, found)
}

// terminal matches what a terminal takes as an order and shows nothing of.
var terminal = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-_])`)

// plain answers line without its terminal codes, and where each byte of that is in line. Where the
// line has none, at is nil.
func plain(line string) (text string, at []int) {
	if !strings.Contains(line, "\x1b") {
		return line, nil
	}
	var out strings.Builder
	done := 0
	for _, code := range append(terminal.FindAllStringIndex(line, -1), []int{len(line), len(line)}) {
		for i := done; i < code[0]; i++ {
			at = append(at, i)
		}
		out.WriteString(line[done:code[0]])
		done = code[1]
	}
	return out.String(), at
}

// blocks answers what of line is inside a PEM block, and keeps whether one goes on.
func (s *Stream) blocks(line string) []secretform.Span {
	var found []secretform.Span
	for from := 0; from < len(line); {
		start := from
		if !s.block {
			at, ok := secretform.BlockBegins(line[from:])
			if !ok {
				break
			}
			s.block, start = true, from+at
		}
		end := len(line)
		if at, ok := secretform.BlockEnds(line[start:]); ok {
			s.block, end = false, start+at
		}
		found = append(found, secretform.Span{Start: start, End: end})
		from = end
	}
	return found
}

// without answers line with each run of found, overlapping or touching, replaced by one Mark.
func without(line string, found []secretform.Span) string {
	if len(found) == 0 {
		return line
	}
	slices.SortFunc(found, func(a, b secretform.Span) int { return a.Start - b.Start })
	var out strings.Builder
	done, end := 0, found[0].End
	start := found[0].Start
	for _, f := range append(found[1:], secretform.Span{Start: len(line) + 1, End: len(line) + 1}) {
		if f.Start <= end {
			end = max(end, f.End)
			continue
		}
		out.WriteString(line[done:start])
		out.WriteString(Mark)
		done, start, end = end, f.Start, f.End
	}
	out.WriteString(line[done:])
	return out.String()
}

func isBreak(r rune) bool { return r == '\n' || r == '\r' }
