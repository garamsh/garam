package remote

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/secretform"
)

// concealed stands where something had the form of a secret.
const concealed = "[secret]"

// keyLine is a line of a key's text: base64, one of its headers, or none.
var keyLine = regexp.MustCompile(`^\s*([A-Za-z0-9+/=]*|(Proc-Type|DEK-Info|Version|Comment): .*)\s*$`)

func ofKey(line string) bool { return keyLine.MatchString(line) }

// conceal is text without what has the form of a secret in it, by the
// rule that the steps of a work are held to (ADR-0447, "What keeps a
// login on its PC", 4). It knows forms and not every secret. A key whose
// end is missing is over where its lines are.
func conceal(text string) string {
	var out strings.Builder
	block := false
	lines := slices.Collect(strings.Lines(text))
	for i, line := range lines {
		if block && !ofKey(line) && !slices.ContainsFunc(lines[i:], func(one string) bool {
			_, over := secretform.BlockEnds(one)
			return over
		}) {
			block = false
		}
		// A block of several lines leaves one mark.
		within, spans := block, secretform.Find(line)
		for from := 0; from < len(line); {
			start := from
			if !block {
				begin, ok := secretform.BlockBegins(line[from:])
				if !ok {
					break
				}
				block, start = true, from+begin
			}
			end := len(line)
			if over, ok := secretform.BlockEnds(line[start:]); ok {
				block, end = false, start+over
			}
			spans = append(spans, secretform.Span{Start: start, End: end})
			from = end
		}
		slices.SortFunc(spans, func(a, b secretform.Span) int { return cmp.Compare(a.Start, b.Start) })
		done := 0
		for _, one := range spans {
			goesOn := one.Start == 0 && within
			if !goesOn && (one.Start > done || one.Start == 0 && done == 0) {
				out.WriteString(line[done:one.Start])
				out.WriteString(concealed)
			}
			done = max(done, one.End)
		}
		out.WriteString(line[done:])
	}
	return out.String()
}
