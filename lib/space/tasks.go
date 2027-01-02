package space

import (
	"cmp"
	"encoding/json"
	"maps"
	"reflect"
	"slices"

	"github.com/garamsh/garam/lib/task"
)

// standing is where the work on a task stands, which its moves alone
// change, and told what they leave behind.
var (
	standing = []string{"status", "assignee", "accountable", "next", "requestedBy", "helpers", "doneAt"}
	told     = []string{"moves", "questions", "later"}
)

// What a task's record calls the two things lib/task has no move for.
const (
	moveAnswer   = "answer"
	moveWithdraw = "withdraw"
)

// maxMoves is how many moves a task keeps, the oldest dropped first
// (ADR-0380).
const maxMoves = 200

// Refusal is a move this device made and the question it asked or
// answered, as they stood here.
type Refusal struct {
	Move     json.RawMessage `json:"move"`
	Question json.RawMessage `json:"question,omitempty"`
}

// task merges a task. Where both devices moved it, garam's moves stand
// and this device's are made again over them by lib/task's rules; one
// that can no longer be made is refused, and the owner told.
func (m *merging) task(base, mine, theirs map[string]any) map[string]any {
	out := m.fields("", base, mine, theirs, slices.Concat(standing, told))
	moved := added(list(base["moves"]), list(mine["moves"]))
	movedThere := len(added(list(base["moves"]), list(theirs["moves"]))) > 0 || !sameFields(base, theirs, standing)

	if base != nil && (len(moved) == 0 || !movedThere) {
		from := mine
		if movedThere {
			from = theirs
		}
		copyFields(out, from, standing)
		for _, name := range told {
			if v := m.value(name, base[name], mine[name], theirs[name]); v != nil {
				out[name] = v
			}
		}
		return out
	}

	copyFields(out, theirs, slices.Concat(standing, told))
	// With nothing in common no move can be told to come after another,
	// so that none is made again.
	if base == nil {
		moved = added(list(theirs["moves"]), moved)
	}
	for _, v := range moved {
		move := v.(map[string]any)
		question := byID(list(mine["questions"]), text(move["question"]))
		if base == nil || !again(out, move, question) {
			m.refused = append(m.refused, Refusal{Move: raw(move), Question: rawObject(question)})
		}
	}
	return out
}

// again makes move, which was made over another state of the task, over
// the one in t, and answers false and leaves t where the rules refuse
// it. question is the one it asked or answered.
func again(t, move, question map[string]any) bool {
	was := rules(t)
	by, next := text(move["by"]), was
	questions := slices.Clone(list(t["questions"]))
	change := func(id string, name string, v any) {
		i := slices.IndexFunc(questions, func(q any) bool { return idOf(q) == id })
		changed := maps.Clone(questions[i].(map[string]any))
		changed[name] = v
		questions[i] = changed
	}
	var asked map[string]any
	var err error
	switch kind := text(move["move"]); kind {
	case moveAnswer, moveWithdraw:
		q := byID(questions, text(move["question"]))
		if kind == moveWithdraw && q["withdrawnAt"] != nil {
			return true
		}
		if q == nil || !isOpen(q) {
			return false
		}
		if kind == moveWithdraw {
			if by != text(q["by"]) {
				return false
			}
			change(idOf(q), "withdrawnAt", move["at"])
			next = was.Withdrawn(by)
			break
		}
		if question["answer"] == nil || !was.Answers(by, text(q["by"])) {
			return false
		}
		change(idOf(q), "answer", question["answer"])
		if !slices.ContainsFunc(questions, func(v any) bool {
			q := v.(map[string]any)
			return isOpen(q) && was.Answers(by, text(q["by"]))
		}) {
			next, err = was.Answered(by, text(q["by"]))
		}
	default:
		to := text(move["to"])
		if task.Move(kind) == task.MoveReturn {
			// It is kept with whom it went to, and names nobody itself.
			to = ""
		}
		next, err = was.Apply(task.Move(kind), by, to)
		if question != nil {
			// What became of it since is in the moves after this one.
			asked = maps.Clone(question)
			delete(asked, "answer")
			delete(asked, "withdrawnAt")
		}
	}
	if err != nil {
		return false
	}

	for _, v := range questions {
		if q := v.(map[string]any); isOpen(q) && was.Withdraws(next, text(q["by"])) {
			change(idOf(q), "withdrawnAt", move["at"])
		}
	}
	if asked != nil {
		questions = append(questions, asked)
	}
	set(t, "questions", questions)
	status := cmp.Or(string(next.Status), string(task.StatusPlanned))
	for name, v := range map[string]string{
		"status": status, "assignee": next.Assignee, "accountable": next.Accountable,
		"next": next.Next, "requestedBy": next.RequestedBy,
	} {
		if delete(t, name); v != "" {
			t[name] = v
		}
	}
	switch {
	case next.Status != task.StatusDone:
		delete(t, "doneAt")
	case was.Status != task.StatusDone:
		t["doneAt"] = move["at"]
	}
	made := maps.Clone(move)
	made["status"] = status
	moves := append(slices.Clone(list(t["moves"])), made)
	set(t, "moves", moves[max(0, len(moves)-maxMoves):])
	if later, ok := t["later"].(map[string]any); ok {
		later = maps.Clone(later)
		maps.DeleteFunc(later, func(who string, _ any) bool { return who != by })
		if t["later"] = later; len(later) == 0 {
			delete(t, "later")
		}
	}
	return true
}

func rules(t map[string]any) task.Task {
	return task.Task{
		Status: task.Status(text(t["status"])), Assignee: text(t["assignee"]), Accountable: text(t["accountable"]),
		Next: text(t["next"]), RequestedBy: text(t["requestedBy"]),
	}
}

func isOpen(q map[string]any) bool { return q["answer"] == nil && q["withdrawnAt"] == nil }

// added are the things of side that before has none of, by their IDs.
func added(before, side []any) []any {
	var out []any
	for _, v := range side {
		if idOf(v) != "" && byID(before, idOf(v)) == nil {
			out = append(out, v)
		}
	}
	return out
}

func idOf(v any) string {
	o, _ := v.(map[string]any)
	return text(o["id"])
}

func byID(things []any, id string) map[string]any {
	for _, v := range things {
		if id != "" && idOf(v) == id {
			return v.(map[string]any)
		}
	}
	return nil
}

func sameFields(a, b map[string]any, names []string) bool {
	return !slices.ContainsFunc(names, func(name string) bool { return !reflect.DeepEqual(a[name], b[name]) })
}

func copyFields(to, from map[string]any, names []string) {
	for _, name := range names {
		if v := from[name]; v != nil {
			to[name] = v
		}
	}
}

func set(t map[string]any, name string, v []any) {
	if delete(t, name); len(v) > 0 {
		t[name] = v
	}
}

func rawObject(o map[string]any) json.RawMessage {
	if o == nil {
		return nil
	}
	return raw(o)
}
