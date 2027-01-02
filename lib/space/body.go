package space

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// mergeBound is the most blocks of one side times blocks of the other
// that are compared one by one. A longer pair is one changed place, which
// asks the owner and loses nothing.
const mergeBound = 4_000_000

// body merges two Markdown bodies block by block: a place one side
// changed takes that change, and a place both changed is asked, as
// path/0, path/1 and so on. A canvas is merged by its elements.
func (m *merging) body(path, base, mine, theirs string) any {
	if out, ok := m.canvas(path, base, mine, theirs); ok {
		return out
	}
	was, ours, others := units(base), units(mine), units(theirs)
	inMine, inTheirs := matches(was, ours), matches(was, others)
	out := []unit{}
	places := 0
	b, o, t := 0, 0, 0
	between := func(toB, toO, toT int) {
		before, my, their := was[b:toB], ours[o:toO], others[t:toT]
		switch {
		case sameWords(before, my):
			out = append(out, their...)
		case sameWords(before, their), sameWords(my, their):
			out = append(out, my...)
		default:
			at := path + "/" + strconv.Itoa(places)
			places++
			if m.takesMine(Clash{Path: at, Mine: shown(my), Theirs: shown(their)}) {
				out = append(out, my...)
			} else {
				out = append(out, their...)
			}
		}
	}
	for at := range was {
		inO, inT := inMine[at], inTheirs[at]
		if inO < 0 || inT < 0 {
			continue
		}
		between(at, inO, inT)
		// Kept by both. A line break alone may differ; garam's stands
		// unless only this device changed it.
		kept := others[inT]
		if kept.end == was[at].end {
			kept = ours[inO]
		}
		out = append(out, kept)
		b, o, t = at+1, inO+1, inT+1
	}
	between(len(was), len(ours), len(others))

	eol := "\n"
	if strings.Contains(base, "\r\n") || strings.Contains(theirs, "\r\n") {
		eol = "\r\n"
	}
	ends := mine
	if strings.HasSuffix(mine, "\n") == strings.HasSuffix(base, "\n") {
		ends = theirs
	}
	var s strings.Builder
	for i, u := range out {
		s.WriteString(u.words)
		if i == len(out)-1 && !strings.HasSuffix(ends, "\n") {
			break
		}
		if u.end == "" {
			u.end = eol
		}
		s.WriteString(u.end)
	}
	return s.String()
}

// unit is one block of a body and the line break after it.
type unit struct{ words, end string }

// shown is a place as a clash has it: nil where its words were taken
// away, which an empty line is not.
func shown(units []unit) json.RawMessage {
	if len(units) == 0 {
		return nil
	}
	words := make([]string, 0, len(units))
	for _, u := range units {
		words = append(words, u.words)
	}
	return raw(strings.Join(words, "\n"))
}

func sameWords(a, b []unit) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].words != b[i].words {
			return false
		}
	}
	return true
}

// matches says, for each block of base that other kept, where it stands
// there, and -1 for the rest: a longest run the two have in one order.
func matches(base, other []unit) []int {
	found := make([]int, len(base))
	for i := range found {
		found[i] = -1
	}
	short := min(len(base), len(other))
	head, tail := 0, 0
	for head < short && base[head].words == other[head].words {
		found[head] = head
		head++
	}
	for tail < short-head && base[len(base)-1-tail].words == other[len(other)-1-tail].words {
		found[len(base)-1-tail] = len(other) - 1 - tail
		tail++
	}
	rows, columns := len(base)-head-tail, len(other)-head-tail
	if rows == 0 || columns == 0 || rows*columns > mergeBound {
		return found
	}
	// How long the longest such run is from each pair of blocks onwards.
	width := columns + 1
	length := make([]int32, (rows+1)*width)
	for i := rows - 1; i >= 0; i-- {
		for j := columns - 1; j >= 0; j-- {
			if base[head+i].words == other[head+j].words {
				length[i*width+j] = length[(i+1)*width+j+1] + 1
			} else {
				length[i*width+j] = max(length[(i+1)*width+j], length[i*width+j+1])
			}
		}
	}
	for i, j := 0, 0; i < rows && j < columns; {
		switch {
		case base[head+i].words == other[head+j].words:
			found[head+i] = head + j
			i++
			j++
		case length[(i+1)*width+j] >= length[i*width+j+1]:
			i++
		default:
			j++
		}
	}
	return found
}

// A space as every device reads one, and any character of a line.
const (
	sp  = `[\s\v\x{85}\p{Z}\x{FEFF}]`
	nsp = `[^\s\v\x{85}\p{Z}\x{FEFF}]`
	dot = `[^\n\r\x{2028}\x{2029}]`
)

// What a line is, as the editor reads it
// (lib/design/src/cowork/editor/markdown.ts).
var (
	lineOf    = regexp.MustCompile(`[^\n]*\n|[^\n]+$`)
	heading   = regexp.MustCompile(`^#{1,3}` + sp + dot + `*$`)
	listed    = regexp.MustCompile(`^` + sp + `*(?:[-*]|[0-9]{1,9}[.)])` + sp + dot + `*$`)
	breaksOff = regexp.MustCompile(nsp + dot + `* {2}$`)
	linkAlone = regexp.MustCompile(`^\[[^\[\]\n]*\]\((?:node|file|question|task):[^()\s\v\x{85}\p{Z}\x{FEFF}]+\)$`)
	keptMark  = regexp.MustCompile(`^` + sp + `*(?:>|<|\||:::|\[\]\(|#{4,}` + sp + `|(?:-{3,}|\*{3,}|_{3,})` + sp + `*$)`)
	dashes    = regexp.MustCompile(`^:?-+:?$`)
	trimmed   = regexp.MustCompile(`^` + sp + `+|` + sp + `+$`)
)

// units are the blocks of body. A table and a fenced code are one block
// each, and so is a line with those that go on from it after Markdown's
// break of two spaces; every other line is a block.
func units(body string) []unit {
	var lines []string
	var ends []string
	for _, line := range lineOf.FindAllString(body, -1) {
		words := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if !strings.HasSuffix(line, "\n") {
			words = line
		}
		lines, ends = append(lines, words), append(ends, line[len(words):])
	}
	out := []unit{}
	for at := 0; at < len(lines); {
		next := at + 1
		table := tableEnd(lines, at)
		switch {
		case strings.HasPrefix(lines[at], "```"):
			for next < len(lines) && !strings.HasPrefix(lines[next], "```") {
				next++
			}
			next = min(next+1, len(lines))
		case table > 0:
			next = table
		case goesOnAfter(lines[at]):
			for next < len(lines) && breaksOff.MatchString(lines[next-1]) && goesOn(lines, next) {
				next++
			}
		}
		var words strings.Builder
		for i := at; i < next; i++ {
			words.WriteString(lines[i])
			if i < next-1 {
				words.WriteString(ends[i])
			}
		}
		out = append(out, unit{words.String(), ends[next-1]})
		at = next
	}
	return out
}

func trim(s string) string { return trimmed.ReplaceAllString(s, "") }

func kept(line string) bool {
	return keptMark.MatchString(line) || linkAlone.MatchString(line) || strings.Contains(line, "![")
}

// goesOnAfter says whether a break may carry line on into the next: a
// paragraph, a list's line, a quote.
func goesOnAfter(line string) bool {
	return strings.HasPrefix(trim(line), ">") || !kept(line) && !heading.MatchString(line)
}

// goesOn says whether the line at at can be the rest of the one before.
func goesOn(lines []string, at int) bool {
	line := lines[at]
	switch {
	case trim(line) == "", tableEnd(lines, at) > 0, strings.HasPrefix(line, "```"):
		return false
	case linkAlone.MatchString(line) && strings.Contains(line, "](node:"):
		return true
	}
	return !kept(line) && !heading.MatchString(line) && !listed.MatchString(line)
}

// tableEnd is the line after the table that begins at at, and 0 where
// none does. A row with more cells than the header ends it.
func tableEnd(lines []string, at int) int {
	head := cells(lines[at])
	if head == nil || at+1 >= len(lines) {
		return 0
	}
	under := cells(lines[at+1])
	if len(under) != len(head) {
		return 0
	}
	for _, cell := range under {
		if !dashes.MatchString(cell) {
			return 0
		}
	}
	next := at + 2
	for next < len(lines) {
		if row := cells(lines[next]); row == nil || len(row) > len(head) {
			break
		}
		next++
	}
	return next
}

// cells are the cells of one row of a table, and nil for a line that is
// none.
func cells(line string) []string {
	row, ok := strings.CutPrefix(trim(line), "|")
	if !ok {
		return nil
	}
	out := []string{}
	from := 0
	for i := range len(row) {
		if row[i] == '|' && (i == 0 || row[i-1] != '\\') {
			out, from = append(out, trim(row[from:i])), i+1
		}
	}
	if last := row[from:]; last != "" || len(out) == 0 {
		out = append(out, trim(last))
	}
	return out
}
