package space

import (
	"encoding/json"
	"strings"
)

// The form of a canvas's body (garam-desktop/internal/document/canvas.go):
// a line of its own first, then for each page a line of "# " and an
// object, and the page's elements, one object a line.
const (
	canvasFirst = "garam-canvas 1"
	canvasPage  = "# "
)

// sheet is one page of a canvas: its own line and its elements'.
type sheet struct {
	line     string
	elements []entry
}

// canvas merges two canvases by the IDs of their pages and elements, and
// answers false where one of the bodies is none.
func (m *merging) canvas(path, base, mine, theirs string) (string, bool) {
	o, okMine := sheets(mine)
	t, okTheirs := sheets(theirs)
	b, okBase := sheets(base)
	if !okMine || !okTheirs || !okBase && base != "" {
		return "", false
	}
	var s strings.Builder
	s.WriteString(canvasFirst + "\n")
	for _, page := range ordered(b, o, t, func(id string, b, o, t any) any {
		at := path + "/" + id
		was, _ := b.(sheet)
		my, hasMine := o.(sheet)
		their, hasTheirs := t.(sheet)
		// A page one side deleted and the other changed stays.
		if b != nil && !(hasMine && hasTheirs) {
			left := my
			if hasTheirs {
				left = their
			}
			if sameSheet(was, left) {
				return nil
			}
			return left
		}
		if !hasMine {
			return their
		}
		if !hasTheirs {
			return my
		}
		return sheet{
			line: m.value(at, was.line, my.line, their.line).(string),
			elements: ordered(was.elements, my.elements, their.elements, func(id string, b, o, t any) any {
				return m.value(at+"/"+id, b, o, t)
			}),
		}
	}) {
		p := page.value.(sheet)
		s.WriteString(p.line + "\n")
		for _, e := range p.elements {
			s.WriteString(e.value.(string) + "\n")
		}
	}
	return s.String(), true
}

func sameSheet(a, b sheet) bool {
	if a.line != b.line || len(a.elements) != len(b.elements) {
		return false
	}
	for i := range a.elements {
		if a.elements[i] != b.elements[i] {
			return false
		}
	}
	return true
}

// sheets reads a canvas, and answers false for a body that is none.
func sheets(body string) ([]entry, bool) {
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	if lines[0] != canvasFirst {
		return nil, false
	}
	out := []entry{}
	for _, line := range lines[1:] {
		object, isPage := strings.CutPrefix(line, canvasPage)
		var named struct {
			ID string `json:"id"`
		}
		if json.Unmarshal([]byte(object), &named) != nil || named.ID == "" {
			return nil, false
		}
		if isPage {
			if find(out, named.ID) != nil {
				return nil, false
			}
			out = append(out, entry{named.ID, sheet{line: line}})
			continue
		}
		if len(out) == 0 {
			return nil, false
		}
		page := out[len(out)-1].value.(sheet)
		if find(page.elements, named.ID) != nil {
			return nil, false
		}
		page.elements = append(page.elements, entry{named.ID, line})
		out[len(out)-1].value = page
	}
	return out, true
}
