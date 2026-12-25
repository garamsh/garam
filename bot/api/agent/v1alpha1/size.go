package v1alpha1

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// MaxEventPage is the most bytes the body of an events read has, encoded (EVT-3). Since 0.17.0.
const MaxEventPage = 48 << 10

// The most bytes a member of an event has as encoded, so that every event fits in a page. A longer
// member keeps its beginning and its end (STEP-3), and a longer message text is several events.
const (
	maxText    = 40 << 10
	maxOutput  = 32 << 10
	maxInput   = 32 << 10
	maxSubject = 2 << 10
	maxReason  = 4 << 10
	maxPhrase  = 1 << 10
	maxName    = 512
)

// gap stands where the middle of a member other than an output was left out.
const gap = "…"

// Cut says that an output is not the whole of what there was: Bytes is its size before, and At the
// byte of the kept output where the left-out part was, its beginning before it and its end after.
type Cut struct {
	Bytes int `json:"bytes"`
	At    int `json:"at"`
}

// Fit is e as the events it is told in, each small enough for a page of its own (STEP-3): a long
// message text is split, and every other long member is cut. e's members are not changed.
func Fit(e Event) []Event {
	e.Parent = shorten(e.Parent, maxName)
	e.Reason = shorten(e.Reason, maxReason)
	if e.Call != nil {
		call := *e.Call
		fitCall(&call)
		e.Call = &call
	}
	if e.Result != nil {
		result := *e.Result
		result.ID = shorten(result.ID, maxName)
		result.Output, result.OutputCut = cutOutput(result.Output, result.OutputCut)
		e.Result = &result
	}
	if e.Update != nil {
		update := *e.Update
		update.ID = shorten(update.ID, maxName)
		update.Output, update.OutputCut = cutOutput(update.Output, update.OutputCut)
		update.Input, update.InputBytes = cutInput(update.Input, update.InputBytes)
		e.Update = &update
		if size, _ := rawLen(update.Input); size+encodedLen(update.Output) > maxOutput {
			input, output := update, update
			input.Output, input.OutputCut = "", nil
			output.Input, output.InputBytes = nil, 0
			first, second := e, e
			first.Update, second.Update = &input, &output

			return []Event{first, second}
		}
	}

	var events []Event
	for text := e.Text; ; {
		piece := head(text, maxText)
		if len(piece) < len(text) {
			// A line's end is the better place to part two pieces.
			if end := strings.LastIndexByte(piece, '\n'); end >= len(piece)/2 {
				piece = piece[:end+1]
			}
		}
		next := e
		next.Text, next.Continued = piece, e.Continued || len(events) > 0
		events = append(events, next)
		if text = text[len(piece):]; text == "" {
			return events
		}
	}
}

func fitCall(call *ToolCall) {
	call.ID = shorten(call.ID, maxName)
	call.Tool = shorten(call.Tool, maxName)
	call.Name = shorten(call.Name, maxName)
	call.Label = shorten(call.Label, maxPhrase)
	call.Title = shorten(call.Title, maxPhrase)
	if subject := shorten(call.Subject, maxSubject); subject != call.Subject {
		call.Subject, call.SubjectBytes = subject, len(call.Subject)
	}
	call.Input, call.InputBytes = cutInput(call.Input, call.InputBytes)
}

func cutOutput(output string, cut *Cut) (string, *Cut) {
	if encodedLen(output) <= maxOutput {
		return output, cut
	}
	begin, end := head(output, maxOutput/2), tail(output, maxOutput/2)
	// An output the adapter already left a middle out of keeps the size it had before that.
	size := len(output)
	if cut != nil {
		size = max(size, cut.Bytes)
	}

	return begin + end, &Cut{Bytes: size, At: len(begin)}
}

func shorten(s string, most int) string {
	if encodedLen(s) <= most {
		return s
	}
	half := (most - len(gap)) / 2

	return head(s, half) + gap + tail(s, half)
}

// cutInput is input within maxInput, and the size it had where it was cut. Its long strings keep
// their beginning and end, so it stays the object the call gave. An input that is long otherwise, or
// is no JSON, is left out.
func cutInput(input json.RawMessage, before int) (json.RawMessage, int) {
	if len(input) == 0 {
		return input, before
	}
	encoded, valid := rawLen(input)
	if valid && encoded <= maxInput {
		return input, before
	}
	size := len(input)
	var value any
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.UseNumber()
	if !valid || decoder.Decode(&value) != nil {
		return nil, size
	}
	for most := maxInput / 2; most >= maxName; most /= 2 {
		short, err := encode(shortenAll(value, most))
		if err != nil {
			break
		}
		if len(short) <= maxInput {
			return short, size
		}
	}

	return json.RawMessage("{}"), size
}

// encode is value as an events answer writes it.
func encode(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	// HTML's characters would have six bytes each, of the few a page has.
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)

	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), err
}

// rawLen is how many bytes input has in an answer, and false where it is no JSON.
func rawLen(input json.RawMessage) (int, bool) {
	if len(input) == 0 {
		return 0, true
	}
	encoded, err := encode(input)

	return len(encoded), err == nil
}

func shortenAll(value any, most int) any {
	switch v := value.(type) {
	case string:
		return shorten(v, most)
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = shortenAll(v[i], most)
		}

		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for name := range v {
			out[name] = shortenAll(v[name], most)
		}

		return out
	}

	return value
}

// runeLen is how many bytes the rune r, read in n bytes, has in a JSON string that does not escape
// HTML's characters.
func runeLen(r rune, n int) int {
	switch {
	case r == '"' || r == '\\' || r == '\n' || r == '\r' || r == '\t' || r == '\b' || r == '\f':
		return 2
	case r < 0x20 || r == 0x2028 || r == 0x2029 || r == utf8.RuneError && n == 1:
		return 6
	}

	return n
}

func encodedLen(s string) int {
	total := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		total += runeLen(r, n)
		i += n
	}

	return total
}

// head is the longest beginning of s, ending between two characters, of at most most bytes encoded.
func head(s string, most int) string {
	i := 0
	for total := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if total += runeLen(r, n); total > most {
			break
		}
		i += n
	}

	return s[:i]
}

// tail is the longest end of s, beginning between two characters, of at most most bytes encoded.
func tail(s string, most int) string {
	i := len(s)
	for total := 0; i > 0; {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if total += runeLen(r, n); total > most {
			break
		}
		i -= n
	}

	return s[i:]
}

// PageAfter is what a read of events answers, events being all of a session's from seq 1: those
// after after, oldest first, as many as a page holds and at least one.
func PageAfter(events []Event, after uint64) EventPage {
	page := EventPage{Events: []Event{}, Next: after}
	if after >= uint64(len(events)) {
		return page
	}
	// The page's own members, with the longest next there is.
	size := len(`{"events":[],"next":18446744073709551615}` + "\n")
	for _, e := range events[after:] {
		encoded, err := encode(e)
		// One byte more for the comma between two events.
		if err != nil || size+len(encoded)+1 > MaxEventPage && len(page.Events) > 0 {
			break
		}
		size += len(encoded) + 1
		page.Events = append(page.Events, e)
		page.Next = e.Seq
	}

	return page
}
