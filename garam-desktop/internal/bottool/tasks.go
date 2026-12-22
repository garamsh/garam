package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// Tasks is the tasks of a Cowork as each bot works them (ADR-0377
// decision 13).
type Tasks interface {
	// As answers the tasks as bot. chat is the message of the owner's
	// own chat the call comes from, whose owner asked for the tasks it
	// gives (decision 6), and empty for a call from any other task.
	As(bot, chat string) tasktool.Tasks
	// Questions answers the questions of the page id as bot reads them.
	Questions(ctx context.Context, bot, id string) ([]tasktool.Question, error)
	// Found answers where the page id stands before a move on it, a page
	// that is no task yet included.
	Found(ctx context.Context, bot, id string) (Found, error)
	// GiveApproved and MoveApproved do as bot what it wrote and its owner
	// approved, asked for by the bot. A move is refused with
	// tasktool.ErrMoved where the page says anything but seen. key names
	// it: a Cowork that keeps keys does one key once. One that keeps none
	// answers ErrUnsure where it cannot tell whether it was done.
	GiveApproved(ctx context.Context, bot, key string, d tasktool.Draft) error
	MoveApproved(ctx context.Context, bot, key, id string, seen document.TaskSeen, d tasktool.MoveDraft) error
}

// ErrUnsure is a write that was sent and may have been done or not: no
// answer said which.
var ErrUnsure = errors.New("it is not known whether it was done")

// Found is where a page stands before a move on it: what it says, its
// last move, empty for none, and whom its task names.
type Found struct {
	Seen    document.TaskSeen
	Over    string
	Parties []string
}

// Parties are whom t names, who are in it already.
func Parties(t tasktool.Task) []string {
	out := []string{t.Assignee.ID, t.RequestedBy.ID}
	for _, p := range []*tasktool.Person{t.Accountable, t.Next} {
		if p != nil {
			out = append(out, p.ID)
		}
	}
	return out
}

// OwnersTasks is the tasks of the owner's own Cowork, where a bot asks
// its owner.
type OwnersTasks interface {
	Tasks
	// Asked answers the task in which ask of bot still waits for the
	// owner: the one at the page id, or any where id is empty.
	Asked(ctx context.Context, bot, id string, ask tasktool.Ask) (tasktool.Task, bool, error)
	// Did says whether what key names was done: a move on the page id, or
	// where id is empty a new task given.
	Did(ctx context.Context, id, key string) (bool, error)
}

// Channels answers the participant that stands on this PC for the
// members of the organization bot is registered with, whom its mail
// goes to.
type Channels func(ctx context.Context, bot string) (string, error)

// WithChannels has a registered bot's tasks to others checked as its
// mail to its organization is.
func WithChannels(c Channels) Option {
	return func(s *service) { s.channels = c }
}

// WithHeldTasks has h keep what a bot sends another in a task that
// waits for the owner.
func WithHeldTasks(h *HeldTasks) Option {
	return func(s *service) { s.held = h }
}

var (
	// errNoChannel is a registered bot whose organization no participant
	// stands for.
	errNoChannel = errorx.New(errorx.KindUnavailable, "the hub reaches nobody of your organization for you now")
	// errNotHere is a task of the owner's Cowork for a bot that would
	// never see it.
	errNotHere = errorx.New(errorx.KindInvalidArgument,
		"that bot is registered with an organization and has no part in the owner's Cowork")
)

// holding is what the hub adds to the description of a tool that may
// reach someone new, which it holds as it holds mail.
var holding = map[string]string{
	tasktool.GiveTask: " Outside your owner's own chat, one for someone else may be held until the owner approves it.",
	tasktool.AskAboutTask: " A question to whom the task already names goes at once, as an answer, a note and a return do; " +
		"outside your owner's own chat, one to anyone else may be held until the owner approves it.",
}

// taskToolList are tasktool's tools as the hub serves them.
func taskToolList() []Tool {
	var out []Tool
	for _, t := range tasktool.Tools() {
		t.Description += holding[t.Name]
		out = append(out, Tool(t))
	}
	return out
}

// callTask answers a call of one of the task tools.
func (s *service) callTask(ctx context.Context, c Call, limited bool) (any, error) {
	tasks, err := s.tasksFor(ctx, c, limited)
	if err != nil {
		return nil, err
	}
	text, err := tasktool.Call(ctx, tasks, c.Name, c.Arguments)
	if errors.Is(err, errHeld) {
		return heldAnswer, nil
	}
	if err != nil {
		return nil, err
	}
	return markdown(text), nil
}

// tasksFor answers the tasks c's bot works: its organization's where it
// is registered with one, else the owner's own.
func (s *service) tasksFor(ctx context.Context, c Call, limited bool) (checkedTasks, error) {
	all := s.coworks.tasks(limited)
	if all == nil {
		return checkedTasks{}, errNoCowork
	}
	owners, err := s.messages.OwnersChat(ctx, c.Bot, c.Task)
	if err != nil {
		return checkedTasks{}, err
	}
	chat := ""
	if owners {
		chat = c.Task
	}
	return checkedTasks{Tasks: all.As(c.Bot, chat), all: all, service: s, bot: c.Bot, limited: limited, owners: owners}, nil
}

// errHeld is a write that waits for the owner in place of being done.
var errHeld = errors.New("held for the owner's approval")

// heldAnswer is what a bot is told of one.
var heldAnswer = map[string]string{
	"state": string(message.StateHeld),
	"note": "held for the owner's approval: it is done as you wrote it when the owner approves it, " +
		"and not if they refuse it, so do not send it again",
}

// checkedTasks holds what a bot sends another in a task to the check of
// its mail, but in the owner's own chat, where the owner asked for it.
type checkedTasks struct {
	tasktool.Tasks
	all     Tasks
	service *service
	bot     string
	limited bool
	owners  bool
}

// Give implements tasktool.Tasks.
func (t checkedTasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	question := personalAsk(d.Ask)
	held, reached, err := t.reaches(ctx, d.Assignee)
	if err != nil {
		return tasktool.Task{}, err
	}
	if !held {
		return t.Tasks.Give(ctx, d)
	}
	if _, err := document.NodeName(d.Title); err != nil {
		return tasktool.Task{}, err
	}
	return t.hold(ctx, keptTask{Reached: reached, HeldTask: HeldTask{
		To: d.Assignee, Move: cowork.MoveAssign, Title: d.Title, Body: d.Body, Due: d.Due, Parent: d.Parent, Question: question,
	}})
}

// Move implements tasktool.Tasks. Only a task given to someone else and
// a question to someone the task does not name reach anyone new: every
// other move answers whom the task names already, as a reply to a mail
// does.
func (t checkedTasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	if d.To == "" {
		return t.Tasks.Move(ctx, id, d)
	}
	found, err := t.all.Found(ctx, t.bot, id)
	if err != nil {
		return tasktool.Task{}, err
	}
	if found.Over != d.Over {
		return tasktool.Task{}, tasktool.ErrMoved
	}
	if d.Move == tasktool.MoveAsk && slices.Contains(found.Parties, d.To) {
		return t.Tasks.Move(ctx, id, d)
	}
	held, reached, err := t.reaches(ctx, d.To)
	if err != nil {
		return tasktool.Task{}, err
	}
	if !held {
		return t.Tasks.Move(ctx, id, d)
	}
	return t.hold(ctx, keptTask{Over: d.Over, Version: found.Seen.Version, Reached: reached, HeldTask: HeldTask{
		To: d.To, Move: cowork.Move(d.Move), Page: id, Title: found.Seen.Title, Body: found.Seen.Body,
		Question: personalAsk(d.Ask),
	}})
}

// hold keeps k for the owner, where the Cowork would take what it says.
func (t checkedTasks) hold(ctx context.Context, k keptTask) (tasktool.Task, error) {
	if t.service.held == nil {
		return tasktool.Task{}, errNoHeld
	}
	if err := k.Move.CheckSaid("", k.Question.Question()); err != nil {
		return tasktool.Task{}, err
	}
	k.Bot, k.Organization, k.Scope = t.bot, t.limited, ScopeRecipient
	if t.limited {
		k.Scope = ScopeOrganization
	}
	if err := t.service.held.hold(ctx, k); err != nil {
		return tasktool.Task{}, err
	}
	return tasktool.Task{}, errHeld
}

// reaches says whether what a call sends to waits for the owner first,
// as the bot's mail to them would, and which participant that mail goes
// to. It refuses one that never goes.
func (t checkedTasks) reaches(ctx context.Context, to string) (held bool, reached string, err error) {
	self, err := t.Self(ctx)
	if err != nil || to == self {
		return false, "", err
	}
	if !t.limited && to != participant.OwnerID {
		registered, err := t.service.isRestricted(ctx, to)
		if err != nil {
			return false, "", err
		}
		if registered {
			return false, "", errNotHere
		}
	}
	switch {
	case t.limited:
		if t.service.channels == nil {
			return false, "", errNoChannel
		}
		if reached, err = t.service.channels(ctx, t.bot); err != nil {
			return false, "", err
		}
	default:
		reached = to
	}
	held, err = t.service.messages.ReachInTask(ctx, t.bot, reached)
	// What the owner asked for in their own chat needs no approval of
	// theirs. It counts to the hour's limit all the same.
	return held && !t.owners, reached, err
}

// questioned is n's body as a bot reads it: quoted, with each question
// asked on the page after the line that draws it (ADR-0377 decision 5).
func (a coworkCall) questioned(ctx context.Context, n document.Node) string {
	tasks := a.service.coworks.tasks(a.limited)
	if n.Body == "" || tasks == nil || !tasktool.HasQuestions(n.Body) {
		return quotedBody(n.Body, nil)
	}
	questions, err := tasks.Questions(ctx, a.call.Bot, n.ID)
	if err != nil {
		slog.WarnContext(ctx, "the questions of a page were not read", "bot", a.call.Bot, "error", err)
		return quotedBody(n.Body, nil) + "\n\n(The questions of this page could not be read now.)"
	}
	return quotedBody(n.Body, questions)
}

// quotedBody is a page's body as a bot reads it, empty for none.
func quotedBody(body string, questions []tasktool.Question) string {
	if body == "" {
		return ""
	}
	return tasktool.QuoteBody(body, questions)
}

type askOwnerArguments struct {
	Question string            `json:"question"`
	Buttons  []tasktool.Button `json:"buttons"`
	ID       string            `json:"id"`
	Over     *string           `json:"over"`
	Title    string            `json:"title"`
	Body     string            `json:"body"`
}

var askOwnerTool = Tool{
	Name: AskOwner,
	Description: "Ask the owner, when you cannot go on without them: a question, and buttons in your own words. " +
		"Name the task you are doing with its id and over, and it waits on the owner; with none, a new task of the " +
		"question is given to them. It waits in their inbox, and their answer does not wake you: you read it with " +
		tasktool.ReadTask + " when you next look.",
	Schema: json.RawMessage(`{"type":"object","properties":{` +
		`"question":{"type":"string","minLength":1,"maxLength":200,"description":"What you ask, in a sentence or two"},` +
		`"buttons":` + tasktool.Buttons + `,` +
		`"id":{"type":"string","description":"The task of yours you ask about, if you are doing one"},` +
		`"over":{"type":"string","description":"That task's over as you last read it"},` +
		`"title":{"type":"string","maxLength":100,"description":"With no task, what the question is about, in a few words"},` +
		`"body":{"type":"string","description":"With no task, what the owner should know to answer, in markdown"}},` +
		`"required":["question"],"additionalProperties":false}`),
}

// askedTitleRunes is how much of a question names the task made for it.
const askedTitleRunes = 60

// askedTitle names the task of a question that came with no title: the
// question's start, without what a page's name may not have.
func askedTitle(question string) string {
	name := []rune(strings.TrimLeft(strings.Join(strings.Fields(strings.ReplaceAll(question, "/", " ")), " "), ". "))
	if len(name) > askedTitleRunes {
		return strings.TrimSpace(string(name[:askedTitleRunes])) + "…"
	}
	if len(name) == 0 {
		return "?"
	}
	return string(name)
}

// askOwner puts the calling bot's question to the owner, in the task it
// names or in one made for it (ADR-0377 decision 15). The question it
// already waits on is answered with its task, and not asked twice.
func (s *service) askOwner(ctx context.Context, c Call) (any, error) {
	var a askOwnerArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	ask, err := tasktool.NewAsk(a.Question, a.Buttons)
	if err != nil {
		return nil, err
	}
	if ask == nil || (a.ID == "") != (a.Over == nil) || a.ID != "" && a.Title+a.Body != "" {
		return nil, fmt.Errorf("%w: ask a question, in a task with its id and over, or in a new one with its title and body", errArguments)
	}
	tasks, err := s.tasksFor(ctx, c, false)
	if err != nil {
		return nil, err
	}

	// Two calls at once would each find the question not asked yet.
	s.asking.Lock()
	defer s.asking.Unlock()
	t, asked, err := s.coworks.PersonalTasks.Asked(ctx, c.Bot, a.ID, *ask)
	switch {
	case err != nil || asked:
	case a.ID != "":
		t, err = tasks.Move(ctx, a.ID, tasktool.MoveDraft{
			Move: tasktool.MoveAsk, Over: *a.Over, To: participant.OwnerID, Ask: ask,
		})
	default:
		if a.Title == "" {
			a.Title = askedTitle(a.Question)
		}
		// The question is the bot's own, so the bot is who asked for the
		// task, in the owner's chat too: it finishes it once answered.
		tasks.Tasks = s.coworks.PersonalTasks.As(c.Bot, "")
		t, err = tasks.Give(ctx, tasktool.Draft{Title: a.Title, Body: a.Body, Assignee: participant.OwnerID, Ask: ask})
	}
	if err != nil {
		return nil, tasktool.Refused(err)
	}
	text, err := tasktool.Render(t)
	return markdown(text), err
}
