package bottasks

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// words are what a bot is told of each refusal garam codes, the words the desktop tells its bots for the
// same code; the shared examples hold the two to each other.
var words = map[string]string{
	"cowork.task":       "a page is a task while it has an assignee",
	"cowork.task_move":  "the task's status does not take that move",
	"cowork.task_party": "the move is another party's of the task",
	"cowork.task_to":    "the move names who the task goes to, and that is not whoever makes it",
	"cowork.task_note":  "the move says why in a note, and only an assign and an ask carry a question",
	"cowork.origin":     "an origin names a message, a comment or a page",
	"cowork.question": "a question has 1 to 200 characters and at most 6 buttons, each a label of its own of " +
		"1 to 40 characters, a kind, at most one of them primary, and a note of at most 100",
	"cowork.answer":             "an answer is one of the question's buttons or 1 to 2000 characters, and not both",
	"cowork.title":              "a title is at most 100 characters on one line",
	"cowork.page_kind":          "a page is a page, canvas, file or chat_room",
	"cowork.server_property":    "next, requested_by and origin change by a task's moves alone",
	"cowork.answered":           "the question has its answer",
	"cowork.question_withdrawn": "the question was taken back",
	"cowork.trashed":            "a page in the trash is restored before it is changed",
}

// movedCode is garam's refusal of a write over a move that is no longer the task's last.
const movedCode = "cowork.task_moved"

// refusedRunes is how much of a refusal's own words a bot is shown.
const refusedRunes = 200

// refused is why garam's answer of status, with the problem's reason and detail, refuses a call. Words that
// are not this package's are quoted on one line as material.
func refused(status int, reason, detail string) error {
	if reason == movedCode {
		return tasktool.ErrMoved
	}
	if said, ok := words[reason]; ok {
		return errors.New(said)
	}
	said := fmt.Sprintf("the organization's Cowork refused it: %d %s", status, http.StatusText(status))
	if line := []rune(strings.Join(strings.Fields(detail), " ")); len(line) > 0 {
		if len(line) > refusedRunes {
			line = append(line[:refusedRunes], '…')
		}
		said += "\n\nmaterial: what it said\n" + tasktool.Quote(string(line)) + "\n\n" + tasktool.Note
	}
	return errors.New(said)
}
