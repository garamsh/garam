package hubtool

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/garamsh/garam/bot/api/tasktool"
)

var (
	errNoMessages = errors.New("the hub reaches no messages for you")
	// ErrNoCowork is a Cowork the place does not reach.
	ErrNoCowork = errors.New("the hub reaches no Cowork for you")
	// ErrUnsure is a write that was sent and may have been done or not: no answer said which.
	ErrUnsure = errors.New("it is not known whether it was done")
	// ErrDenied is a message that never goes.
	ErrDenied = errors.New("denied: over the mail limit or the wake chain's, or a chat to a bot from a bot, which mails it instead")
	// ErrOnCopy is a bot's words for the shared copy of its owner's page, which holds the owner's alone.
	ErrOnCopy = errors.New("only your owner writes in this conversation: it is on the shared copy of their page. " +
		"Tell your owner what you would say there, or begin a conversation of your own on the page, which stays on this PC")
	errWhichSide = errors.New("give the conversation's unshared as " + ListComments + " answered it")
	// ErrComment, ErrUnknownComment, ErrThreadResolved and ErrRepeated are garam's refusals of their codes, which this
	// package also finds itself.
	ErrComment        = errors.New(words["cowork.comment"])
	ErrUnknownComment = errors.New(words["cowork.unknown_comment"])
	ErrThreadResolved = errors.New(words["cowork.thread_resolved"])
	ErrRepeated       = errors.New(words[codeRepeated])
	// ErrRunOver and ErrNoRun are garam's refusals of a call for the run it is of. ErrNoWay is a bot's words
	// for ErrNoRun where nothing in its place ever names one, so that no later message mends it.
	ErrRunOver = errors.New("nothing was done: the work this belongs to has ended. You are not refused the right to do it")
	ErrNoRun   = errors.New("nothing was done: garam cannot tell which message this belongs to. You are not refused " +
		"the right to do it, and it works again from the next message")
	ErrNoWay = errors.New("nothing was done: garam cannot tell which message your work here belongs to, and trying " +
		"again does not help. You are not refused the right to do it. Tell whoever runs this cluster that its garam " +
		"tools need an update")
)

const (
	// codeMoved is garam's refusal of a write over a move that is no longer the task's last.
	codeMoved     = "cowork.task_moved"
	codeTaskMoved = "task.moved"
	codeRepeated  = "cowork.place_repeated"
	// codeRunOver and codeNoRun are garam's refusals of the run a call is of.
	codeRunOver = "bot.run_over"
	codeNoRun   = "bot.no_run"
)

// words are what a bot is told of each refusal garam codes.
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
	"cowork.comment":            "a comment is 1 byte to 8 KiB of text",
	"cowork.place":              "a place is 1 to 2000 characters of the page's body, not all of them blank",
	codeRepeated:                "the page holds those words more than once: name the block, or quote more of the text around them",
	"cowork.place_gone":         "the page does not hold those words there: read it again",
	"cowork.unknown_comment":    "there is no such comment on this page",
	"cowork.thread_resolved":    "the conversation is resolved: reopen it first",
	"cowork.thread":             "this comment began no conversation",
	"cowork.threads":            "the page holds as many comments as it can",
	"cowork.unknown":            "no such node",
	"cowork.unknown_parent":     "no folder at this path",
	"cowork.taken":              "the folder holds a node of this name",
	"cowork.not_drawer":         "only a folder holds other nodes",
	"cowork.path":               "a path is names joined by \"/\"",
	"cowork.body":               "this type of node keeps no body",
	// The refusals of a task's operations (garam root ADR-0475).
	"task.no_assignee": "a task has an assignee",
	"task.move":        "the task's status does not take that move",
	"task.party":       "the move is another party's of the task",
	"task.to":          "the move names who the task goes to, and that is not whoever makes it",
	"task.note":        "the move says why in a note, and only an assign and an ask carry a question",
	"task.title":       "a title is 1 to 100 characters on one line",
	"task.text":        "a task's text is Markdown with no file in it",
	"task.text_long":   "a task's text is at most 8000 characters: put the rest in a page and link it",
	"task.due":         "a due date is a day as YYYY-MM-DD or a time in RFC 3339",
	"task.links":       "a task holds at most 20 links, each once",
	"task.changed":     "the task changed since it was read: read it again",
	"task.question": "a question has 1 to 200 characters and at most 6 buttons, each a label of its own of " +
		"1 to 40 characters, a kind, at most one of them primary, and a note of at most 100",
	"task.owner_question":     "a task you give for your owner to someone else carries no question: give it without one",
	"task.answer":             "an answer is one of the question's buttons or 1 to 2000 characters, and not both",
	"task.answered":           "the question has its answer",
	"task.question_withdrawn": "the question was taken back",
	"task.origin":             "an origin names a message, a mail, a comment or a page",
	"task.comment":            "a comment is 1 byte to 8 KiB of text",
	"task.comments":           "the task has as many comments as it holds",
	"task.mention":            "a comment mentions only somebody in the task",
	"task.id":                 "that is no task's id",
	"task.unknown":            "there is no such task",
	"task.org":                "that one is not in the organization",
	"task.no_person":          "nobody in the task would be a person, so give it to one or for one",
}

// mailWords are what a bot is told of each refusal of mail garam codes.
var mailWords = map[string]string{
	"mail.held":           "another has taken this mail and answers it, so nothing was sent: pass it by",
	"mail.answered":       "this mail has its answer already, so nothing was sent",
	"mail.writer_refused": "you may not see the bot that wrote this mail, so nothing was sent: leave it to another who receives for the team",
	"mail.team_full":      "as much mail waits for that team as it holds, so nothing was sent: tell whoever gave you the work",
	"mail.sender_full":    "as much mail of yours waits for teams as garam holds, so nothing was sent: wait for answers",
	"message.self":        "nobody but you would receive it, so nothing was sent",
}

// cardWords are what a bot is told of each refusal of a chat card garam codes. A cluster's bot alone meets
// them: a bot of a person's PC has its cards there.
var cardWords = map[string]string{
	"chat.no_turn": "You are not in a chat now, so nobody was asked. Say it in the task or the mail you are " +
		"working on.",
	"chat.asked": "You have asked with a card in this turn already, so this was not asked. End your turn: " +
		"the answer comes to you as a new message.",
}

// pageWords are what a bot is told of each refusal over who manages or may open a page. A cluster's bot with
// no person as its owner meets them; a PC's bot is told garam's own words.
var pageWords = map[string]string{
	"cowork.no_manager": "nothing was done: a page only listed people may open needs a person who manages it, and " +
		"you have none. Ask a person to do this",
}

// NotSent is ErrDenied of a message of kind to to.
func NotSent(kind Kind, to string) error {
	return fmt.Errorf("send the %s to %q: %w", kind, to, ErrDenied)
}

// refusedRunes is how much of a refusal's own words a bot is shown.
const refusedRunes = 200

// Worded answers what a bot is told of the refusal garam codes code, and false for a code with no words
// here.
func Worded(code string) (string, bool) {
	said, ok := words[code]
	return said, ok
}

// Codes answers the codes Worded has words for.
func Codes() []string {
	out := make([]string, 0, len(words))
	for code := range words {
		out = append(out, code)
	}
	return out
}

// Refused is why garam's answer of status, with the problem's reason and detail, refuses a call. what is
// who refused it, as the organization's Cowork.
func Refused(what string, status int, reason, detail string) error {
	switch reason {
	case codeRunOver:
		return ErrRunOver
	case codeNoRun:
		return ErrNoRun
	case codeMoved, codeTaskMoved:
		return tasktool.ErrMoved
	case codeRepeated:
		return ErrRepeated
	}
	if said, ok := words[reason]; ok {
		return errors.New(said)
	}
	if said, ok := mailWords[reason]; ok {
		return errors.New(said)
	}
	if said, ok := cardWords[reason]; ok {
		return errors.New(said)
	}
	if said, ok := pageWords[reason]; ok {
		return errors.New(said)
	}
	if said, ok := connectionWords[reason]; ok {
		return errors.New(said)
	}
	if said, ok := emailWords[reason]; ok {
		return errors.New(said)
	}
	return errors.New(Quoted(what, status, detail))
}

// Quoted is a refusal this package has no words for: its status, and its own words on one quoted line as
// material.
func Quoted(what string, status int, detail string) string {
	said := fmt.Sprintf("%s refused it: %d %s", what, status, http.StatusText(status))
	if line := []rune(strings.Join(strings.Fields(detail), " ")); len(line) > 0 {
		if len(line) > refusedRunes {
			line = append(line[:refusedRunes], '…')
		}
		said += "\n\nmaterial: what it said\n" + tasktool.Quote(string(line)) + "\n\n" + tasktool.Note
	}
	return said
}

// unsettled is err of a write as a bot is told it: where nothing settles whether it was done, what to look
// at before it is sent again.
func unsettled(err error, look string) error {
	if errors.Is(err, ErrUnsure) {
		return fmt.Errorf("%w; it may have been, so %s before you send it again", ErrUnsure, look)
	}
	return err
}
