package document

import (
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/sergi/go-diff/diffmatchpatch"

	"github.com/garamsh/garam/lib/cowork"
)

// differ diffs text by characters, and by lines for a reader.
var differ = diffmatchpatch.New()

// rebase carries what changed made of base onto current: a change
// written over an earlier version, merged into what others wrote since
// (ADR-0228). Each stretch changed alters in base moves to where it
// now stands in current; it answers false where others changed any of
// that stretch, or a character either side of it, since the change has
// then no place but a guess.
func rebase(base, changed, current string) (string, bool) {
	if base == current {
		return changed, true
	}
	kept := equalRuns(base, current)
	var out strings.Builder
	at := 0
	for _, e := range edits(base, changed) {
		start, ok := moved(kept, len(base), e.start, e.end)
		if !ok {
			return "", false
		}
		out.WriteString(current[at:start])
		out.WriteString(e.insert)
		at = start + e.end - e.start
	}
	out.WriteString(current[at:])
	return out.String(), true
}

// moved is where the bytes start to end of a text n bytes long stand in
// a later text that keeps the runs kept of it. They move only when they
// lie, with a byte either side, in one run the later text kept.
func moved(kept []run, n, start, end int) (int, bool) {
	lo, hi := max(start-1, 0), min(end+1, n)
	i := slices.IndexFunc(kept, func(r run) bool { return r.from <= lo && hi <= r.from+r.length })
	if i < 0 {
		return 0, false
	}
	return kept[i].to + start - kept[i].from, true
}

// run is a stretch of text two versions share: length bytes at from in
// one and at to in the other.
type run struct{ from, to, length int }

// equalRuns are the stretches of a that b keeps, in order.
func equalRuns(a, b string) []run {
	var all []run
	from, to := 0, 0
	for _, d := range diffs(a, b) {
		n := len(d.Text)
		switch d.Type {
		case diffmatchpatch.DiffEqual:
			all = append(all, run{from: from, to: to, length: n})
			from, to = from+n, to+n
		case diffmatchpatch.DiffDelete:
			from += n
		case diffmatchpatch.DiffInsert:
			to += n
		}
	}
	return all
}

// edit replaces the bytes start to end of a text with insert.
type edit struct {
	start, end int
	insert     string
}

// edits are what makes a into b, in order.
func edits(a, b string) []edit {
	var all []edit
	at := 0
	for _, d := range diffs(a, b) {
		switch d.Type {
		case diffmatchpatch.DiffEqual:
			at += len(d.Text)
			continue
		case diffmatchpatch.DiffDelete:
			if n := len(all); n > 0 && all[n-1].end == at {
				all[n-1].end += len(d.Text)
			} else {
				all = append(all, edit{start: at, end: at + len(d.Text)})
			}
			at += len(d.Text)
		case diffmatchpatch.DiffInsert:
			if n := len(all); n > 0 && all[n-1].end == at {
				all[n-1].insert += d.Text
			} else {
				all = append(all, edit{start: at, end: at, insert: d.Text})
			}
		}
	}
	return all
}

// deltaOf is the delta that makes from into to, in Yjs's units.
func deltaOf(from, to string) []Op {
	delta := []Op{}
	for _, d := range diffs(from, to) {
		switch d.Type {
		case diffmatchpatch.DiffEqual:
			delta = append(delta, Op{Retain: units(d.Text)})
		case diffmatchpatch.DiffDelete:
			delta = append(delta, Op{Delete: units(d.Text)})
		case diffmatchpatch.DiffInsert:
			delta = append(delta, Op{Insert: d.Text})
		}
	}
	if n := len(delta); n > 0 && delta[n-1].Retain > 0 {
		delta = delta[:n-1]
	}
	return delta
}

// hunks is the difference between from and to by lines, as a reader
// takes it.
func hunks(from, to string) []Hunk {
	all := []Hunk{}
	a, b, lines := differ.DiffLinesToChars(from, to)
	for _, d := range differ.DiffCharsToLines(differ.DiffMain(a, b, false), lines) {
		op := "equal"
		switch d.Type {
		case diffmatchpatch.DiffDelete:
			op = "delete"
		case diffmatchpatch.DiffInsert:
			op = "insert"
		}
		all = append(all, Hunk{Op: op, Text: d.Text})
	}
	return all
}

func diffs(from, to string) []diffmatchpatch.Diff {
	return differ.DiffCleanupSemantic(differ.DiffMain(from, to, false))
}

// Runs are the stretches of from that to keeps, in order and in UTF-16
// code units, as cowork.Carry takes them.
func Runs(from, to string) []cowork.Run {
	var all []cowork.Run
	a, b := 0, 0
	for _, d := range diffs(from, to) {
		n := units(d.Text)
		switch d.Type {
		case diffmatchpatch.DiffEqual:
			all = append(all, cowork.Run{From: a, To: b, Len: n})
			a, b = a+n, b+n
		case diffmatchpatch.DiffDelete:
			a += n
		case diffmatchpatch.DiffInsert:
			b += n
		}
	}
	return all
}

// units is how many UTF-16 code units s takes, as Yjs counts.
func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// cut answers s's part in the span r of UTF-16 units, and whether r
// lies inside s on whole characters.
func cut(s string, r Range) (before, inside, after string, ok bool) {
	if r.Start < 0 || r.End < r.Start {
		return "", "", "", false
	}
	start, end, at := -1, -1, 0
	for i, c := range s {
		if at == r.Start {
			start = i
		}
		if at == r.End {
			end = i
		}
		at += utf16.RuneLen(c)
	}
	if at == r.Start {
		start = len(s)
	}
	if at == r.End {
		end = len(s)
	}
	if start < 0 || end < 0 {
		return "", "", "", false
	}
	return s[:start], s[start:end], s[end:], true
}
