package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// A turn that a hub tool gave outside content marks all it writes from
// then on (ADR-0450 decision 13). What a tool gives is outside where it
// comes from garam-server, or bears the mark. Of an organization's
// tasks and of its bot's Inbox it is outside where garam-server says
// so, or does not say (ADR-0481 decision 17). A tool marks the turn
// before it answers with such content, and what a marked turn writes
// before it is written, so that nothing is read unmarked or left so by
// a call that was cut short; it fails where the mark cannot be kept.
//
// A list or a search of what is on this PC does not give a marked item:
// it answers its ID with what was written withheld, and marks nothing.
// Reading the one item gives it, and marks.
//
// What began on another of the owner's devices is not outside: a list
// gives it too, and marks the turn. A bot that those devices may not know
// of is given none of it.

// hidden stands where a list withholds a marked item's words.
const hidden = "[Hidden: it came from outside. Open it by its ID to read it; " +
	"in a turn garam started, ask your owner about it.]"

// hiddenAway stands there where the item began on another of the owner's
// devices and the bot is one that those may not know of (ADR-0457
// decision 22).
const hiddenAway = "[Hidden: it began on another of your owner's devices, which reaches you with nothing. " +
	"Ask your owner about it.]"

// errAway is a read of such an item.
var errAway = errorx.New(errorx.KindPermissionDenied,
	"hidden: it began on another of your owner's devices, which reaches you with nothing. Ask your owner about it.")

// errWithheld is a read that a turn garam started is not answered
// (ADR-0450 decision 14).
var errWithheld = errorx.New(errorx.KindPermissionDenied,
	"hidden: it came from outside, and a turn that garam started is not given it. Ask your owner about it.")

// hiddenGiven stands for the same in work that was given to the bot, and
// errGiven is a read there (ADR-0481 decision 9).
const hiddenGiven = "[Hidden: it came from outside, and work that was given to you is not given it. " +
	"Tell who asked you that it came from outside, and that they can ask you about it in your chat.]"

var errGiven = errorx.New(errorx.KindPermissionDenied,
	"hidden: it came from outside, and work that was given to you is not given it. "+
		"Tell who asked you that it came from outside, and that they can ask you about it in your chat.")

// withheld answers what a list of c's says in place of item's words,
// empty where it gives them: the item's marks, or its being another's
// task of a bot with no sandbox, has them withheld.
func (s *service) withheld(ctx context.Context, c Call, item string) (string, error) {
	marks, err := s.messages.ItemsMarked(ctx, []string{item})
	if err != nil {
		return "", err
	}
	instead, err := s.stands(ctx, c, marks)
	if err != nil || instead != "" {
		return instead, err
	}
	anothers, err := s.anothersTask(ctx, c, item)
	if anothers {
		return waiting, nil
	}
	return "", err
}

// stands is withheld of words that bear marks. Those that began away and
// are given mark the turn.
func (s *service) stands(ctx context.Context, c Call, marks message.Marks) (string, error) {
	if marks.Outside() {
		if open, err := s.open(ctx, c); err != nil || open {
			return waiting, err
		}
		return hidden, nil
	}
	if !marks.Away() {
		return "", nil
	}
	if err := s.mayTake(ctx, c, marks); errors.Is(err, errAway) {
		return hiddenAway, nil
	} else if err != nil {
		return "", err
	}
	return "", s.mark(ctx, c, marks&message.MarkAway)
}

// mayTake is errAway where words that bear marks may not reach c's bot.
func (s *service) mayTake(ctx context.Context, c Call, marks message.Marks) error {
	if !marks.Away() || s.keptHere == nil {
		return nil
	}
	kept, err := s.keptHere(ctx, c.Bot)
	if err != nil {
		return err
	}
	if kept {
		return errAway
	}
	return nil
}

// keyed answers the ID to make a new item under, one newID made and
// marked as c's turn is, and empty where the turn bears no mark.
func (s *service) keyed(ctx context.Context, c Call, newID func() string) (string, error) {
	marks, err := s.messages.TurnMarked(ctx, c.Bot, c.Task)
	if err != nil || marks == 0 {
		return "", err
	}
	id := newID()
	if err := s.messages.MarkItems(ctx, []string{id}, marks); err != nil {
		return "", fmt.Errorf("mark what is to be written: %w", err)
	}
	return id, nil
}

// took answers a read of c's: it gives the turn the marks of items, and
// MarkOutside where outside is set. A wake is not given outside content.
func (s *service) took(ctx context.Context, c Call, outside bool, items ...string) error {
	marks, err := s.marksOf(ctx, outside, items)
	if err != nil {
		return err
	}
	return s.tookMarked(ctx, c, marks, outside)
}

// tookMarked is took of what bears marks itself. Work that was given to
// the bot is given none that came from outside: what garam keeps for the
// organization is judged there, by the run its requests name.
func (s *service) tookMarked(ctx context.Context, c Call, marks message.Marks, fromGaram bool) error {
	if marks.Outside() {
		if open, err := s.open(ctx, c); err != nil {
			return err
		} else if open {
			return errWaiting
		}
		woken, err := s.messages.Woken(ctx, c.Bot, c.Task)
		if err != nil {
			return err
		}
		if woken {
			return errWithheld
		}
		given, err := s.messages.GivenWork(ctx, c.Bot, c.Task)
		if err != nil {
			return err
		}
		if given && !fromGaram {
			return errGiven
		}
	}
	return s.gave(ctx, c, marks)
}

// echoed is took for what a write of c's was answered with.
func (s *service) echoed(ctx context.Context, c Call, outside bool, items ...string) error {
	marks, err := s.marksOf(ctx, outside, items)
	if err != nil {
		return err
	}
	return s.gave(ctx, c, marks)
}

// gave gives c's turn the marks of what it is answered with.
func (s *service) gave(ctx context.Context, c Call, marks message.Marks) error {
	if err := s.mayTake(ctx, c, marks); err != nil {
		return err
	}
	return s.mark(ctx, c, marks)
}

func (s *service) marksOf(ctx context.Context, outside bool, items []string) (message.Marks, error) {
	marks, err := s.messages.ItemsMarked(ctx, items)
	if outside {
		marks |= message.MarkOutside
	}
	return marks, err
}

func (s *service) mark(ctx context.Context, c Call, marks message.Marks) error {
	if marks == 0 {
		return nil
	}
	if err := s.messages.MarkTurn(ctx, c.Bot, c.Task, marks); err != nil {
		return fmt.Errorf("mark the turn: %w", err)
	}
	return nil
}

// left gives items, which c's turn writes, the turn's marks. A bot that
// may not be given one of them does not write it.
func (s *service) left(ctx context.Context, c Call, items ...string) error {
	marks, err := s.messages.ItemsMarked(ctx, items)
	if err != nil {
		return err
	}
	if err := s.mayTake(ctx, c, marks); err != nil {
		return err
	}
	marks, err = s.messages.TurnMarked(ctx, c.Bot, c.Task)
	if err != nil || marks == 0 {
		return err
	}
	if err := s.messages.MarkItems(ctx, items, marks); err != nil {
		return fmt.Errorf("mark what was written: %w", err)
	}
	return nil
}

// answeredBy marks by what a call of a document's or of the board's
// tools was answered with. The board is garam-server's.
func (s *service) answeredBy(ctx context.Context, c Call, value any) error {
	var write bool
	switch c.Name {
	// The list withholds what is marked.
	case ListDocuments:
		return nil
	// A skill's words and what a site answered are another's. A woken
	// turn is given it, since the call is its own reach to that site, and
	// bears the mark from then on.
	case SendWithSecret:
		return s.echoed(ctx, c, true)
	case ReadDocument, ListSuggestions, ReadDraft, ListVersions, ReadCanvas:
	case CreateDocument, ChangeDocument, SuggestChange, DecideSuggestion, WriteDraft, DecideDraft, UndoVersion:
		write = true
	default:
		if isBoardTool(c.Name) {
			return s.took(ctx, c, true)
		}
		return nil
	}
	items, err := documentsOf(c.Arguments, value)
	if err != nil {
		return err
	}
	if !write {
		return s.took(ctx, c, false, items...)
	}
	if err := s.echoed(ctx, c, false, items...); err != nil {
		return err
	}
	return s.left(ctx, c, items...)
}

// documentsOf answers the IDs of the documents, suggestions and draft
// copies that a call named and was answered with.
func documentsOf(arguments json.RawMessage, value any) ([]string, error) {
	type named struct {
		ID       string `json:"id"`
		Document string `json:"document"`
		Draft    string `json:"draft"`
	}
	var ids []string
	add := func(n ...named) {
		for _, one := range n {
			ids = append(ids, one.ID, one.Document, one.Draft)
		}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("read the answer: %w", err)
	}
	var asked, got named

	for _, read := range []struct {
		data []byte
		into any
	}{{arguments, &asked}, {data, &got}} {
		if len(read.data) == 0 {
			continue
		}
		if err := json.Unmarshal(read.data, read.into); err != nil {
			return nil, fmt.Errorf("read the documents of a call: %w", err)
		}
	}
	add(asked, got)
	return ids, nil
}

// writesDocument says whether the call name writes a document.
func writesDocument(name string) bool {
	switch name {
	case ChangeDocument, SuggestChange, DecideSuggestion, WriteDraft, DecideDraft, UndoVersion:
		return true
	}
	return false
}

// keyedTasks is Tasks that make a new one under an ID they are given.
type keyedTasks interface {
	Keyed(id string) tasktool.Tasks
}

// OutsideWords is Tasks that say whether outside words may be in what
// they answered so far, for what comes from garam-server.
type OutsideWords interface {
	Outside() bool
	// Titled says that what a link leads to was named, whose mark
	// garam-server keeps and does not answer.
	Titled() bool
}

// markedTasks marks by what the task tools of one call read and write.
// A task is a page of the Cowork, and the mark is on the page.
type markedTasks struct {
	tasktool.Tasks
	service *service
	call    Call
	// limited says the tasks are the organization's, on garam-server.
	limited bool
}

// outside says whether what the tasks answered may hold outside words:
// of an organization's what garam says, and all where they do not say
// it. What a link leads to is named without its mark, and so may be
// outside words but where garam leaves the marked out itself.
func (t markedTasks) outside(ctx context.Context) (bool, error) {
	if !t.limited {
		return false, nil
	}
	said, ok := t.Tasks.(OutsideWords)
	if !ok || said.Outside() {
		return true, nil
	}
	if !said.Titled() {
		return false, nil
	}
	leftOut, err := t.service.leavesOut(ctx, t.call)
	return !leftOut, err
}

// leavesOut says whether garam gives c's turn nothing that bears the
// mark: one that it knows by a run of given work, which the requests of
// the call name.
func (s *service) leavesOut(ctx context.Context, c Call) (bool, error) {
	if botrun.Of(ctx) == "" {
		return false, nil
	}
	return s.messages.GivenApart(ctx, c.Task)
}

// isolated is errWaiting of a bot with no sandbox. It is given nothing
// of its organization's, whoever wrote it.
func (s *service) isolated(ctx context.Context, c Call) error {
	open, err := s.open(ctx, c)
	if err == nil && open {
		err = errWaiting
	}
	return err
}

// tookOrganizations answers a read of what the organization has: it
// gives c's turn the mark where outside says so, and the marks this PC
// keeps of items.
func (s *service) tookOrganizations(ctx context.Context, c Call, outside bool, items ...string) error {
	marks, err := s.marksOf(ctx, outside, items)
	if err != nil {
		return err
	}
	return s.tookMarked(ctx, c, marks, true)
}

// List implements tasktool.Tasks.
func (t markedTasks) List(ctx context.Context, done bool) (tasktool.List, error) {
	if t.limited {
		if err := t.service.isolated(ctx, t.call); err != nil {
			return tasktool.List{}, err
		}
	}
	l, err := t.Tasks.List(ctx, done)
	if err != nil {
		return l, err
	}
	// An organization's tasks are given as they are.
	if t.limited {
		outside, err := t.outside(ctx)
		if err != nil {
			return tasktool.List{}, err
		}
		ids := make([]string, 0, len(l.Tasks))
		for _, one := range l.Tasks {
			ids = append(ids, one.ID)
		}
		return l, t.service.tookOrganizations(ctx, t.call, outside, ids...)
	}
	if open, err := t.service.open(ctx, t.call); err != nil {
		return tasktool.List{}, err
	} else if open {
		for i, one := range l.Tasks {
			askers, err := t.service.askersOf(ctx, t.call, one.ID)
			if err != nil {
				return tasktool.List{}, err
			}
			l.Tasks[i] = askedLast(t.call, askers, one)
		}
	}
	for i, one := range l.Tasks {
		instead, err := t.service.withheld(ctx, t.call, one.ID)
		if err != nil {
			return tasktool.List{}, err
		}
		if instead != "" {
			l.Tasks[i].Title, l.Tasks[i].Last.Note = instead, ""
		}
	}
	return l, nil
}

// Read implements tasktool.Tasks.
func (t markedTasks) Read(ctx context.Context, id string) (tasktool.Detail, error) {
	if t.limited {
		if err := t.service.isolated(ctx, t.call); err != nil {
			return tasktool.Detail{}, err
		}
	}
	// Taken before the read: a change made meanwhile still wakes.
	upTo, err := t.service.messages.Changes(ctx)
	if err != nil {
		return tasktool.Detail{}, err
	}
	p, err := t.Tasks.Read(ctx, id)
	if err != nil {
		return p, err
	}
	if !t.limited {
		open, err := t.service.open(ctx, t.call)
		if err != nil {
			return tasktool.Detail{}, err
		}
		if open {
			askers, err := t.service.askersOf(ctx, t.call, id)
			if err != nil {
				return tasktool.Detail{}, err
			}
			if !asks(t.call, askers, p) {
				return tasktool.Detail{}, errWaiting
			}
			p = askedPage(t.call, askers, p)
		}
	}
	// A turn a wake started is given no words of what a task links.
	woken, err := t.service.messages.Woken(ctx, t.call.Bot, t.call.Task)
	if err != nil {
		return tasktool.Detail{}, err
	}
	if woken {
		p.Links = untitled(p.Links)
	}
	items, err := t.linked(ctx, p.Links)
	if err != nil {
		return tasktool.Detail{}, err
	}
	outside, err := t.outside(ctx)
	if err != nil {
		return tasktool.Detail{}, err
	}
	marks, err := t.service.marksOf(ctx, outside, append(items, p.Task.ID))
	if err != nil {
		return p, err
	}
	// garam judged what it gives of an organization's, whatever marks it.
	if err := t.service.tookMarked(ctx, t.call, marks, t.limited); err != nil {
		return p, err
	}
	return p, t.service.messages.Seen(ctx, t.call.Bot, id, upTo)
}

// linked takes the titles of the pages links lead to as the read of a
// page does: one the turn is not given is replaced, and the others mark
// it as their page does, which are the pages it answers.
func (t markedTasks) linked(ctx context.Context, links []tasktool.Link) ([]string, error) {
	var pages []string
	for i, l := range links {
		page := linkedPage(l.ID)
		if page == "" || l.Title == "" {
			continue
		}
		instead, err := t.service.withheld(ctx, t.call, page)
		if err != nil {
			return nil, err
		}
		if instead != "" {
			links[i].Title = instead
		} else {
			pages = append(pages, page)
		}
	}
	return pages, nil
}

// linkedPage is the page a link's ID names, and empty of one that names
// none: page/<id> of a personal task's, the GRN of an organization's.
func linkedPage(id string) string {
	id, _, _ = strings.Cut(id, "#")
	if page, ok := strings.CutPrefix(id, "page/"); ok {
		return page
	}
	_, page, _ := strings.Cut(id, "/iam/document/")
	return page
}

// Give implements tasktool.Tasks.
func (t markedTasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	tasks := t.Tasks
	if own, ok := tasks.(keyedTasks); ok {
		id, err := t.service.keyed(ctx, t.call, uuid.NewString)
		if err != nil {
			return tasktool.Task{}, err
		}
		if id != "" {
			tasks = own.Keyed(id)
		}
	}
	made, err := tasks.Give(ctx, d)
	if made, err = t.wrote(ctx, made, err); err != nil {
		return made, err
	}
	if err := t.tell(ctx, made.Assignee.ID, made.ID); err != nil {
		return made, err
	}
	return made, t.tellHelpers(ctx, made, nil)
}

// tellHelpers tells the helpers of made who are none of was.
func (t markedTasks) tellHelpers(ctx context.Context, made tasktool.Task, was []string) error {
	for _, h := range made.Helpers {
		if slices.Contains(was, h.ID) {
			continue
		}
		if err := t.tell(ctx, h.ID, made.ID); err != nil {
			return err
		}
	}
	return nil
}

// SetHelpers implements tasktool.Tasks. Who joins is told.
func (t markedTasks) SetHelpers(ctx context.Context, id, over string, helpers []string) (tasktool.Task, error) {
	if err := t.mayWrite(ctx, id); err != nil {
		return tasktool.Task{}, err
	}
	if err := t.service.left(ctx, t.call, id); err != nil {
		return tasktool.Task{}, err
	}
	// Who helped already is read before the change. An organization's
	// bots are not woken here.
	var was []string
	if !t.limited {
		before, err := t.Tasks.Read(ctx, id)
		if err != nil {
			return tasktool.Task{}, err
		}
		for _, h := range before.Task.Helpers {
			was = append(was, h.ID)
		}
	}
	changed, err := t.Tasks.SetHelpers(ctx, id, over, helpers)
	if changed, err = t.wrote(ctx, changed, err); err != nil {
		return changed, err
	}
	return changed, t.tellHelpers(ctx, changed, was)
}

// Move implements tasktool.Tasks.
func (t markedTasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	if err := t.mayWrite(ctx, id); err != nil {
		return tasktool.Task{}, err
	}
	if err := t.service.left(ctx, t.call, id); err != nil {
		return tasktool.Task{}, err
	}
	moved, err := t.Tasks.Move(ctx, id, d)
	made, err := t.wrote(ctx, moved, err)
	if err != nil {
		return made, err
	}
	var to string
	switch d.Move {
	case tasktool.MoveAsk:
		to = d.To
		// What a helper asks goes to the assignee.
		if made.Helping {
			to = made.Assignee.ID
		}
	case tasktool.MoveAssign:
		to = made.Assignee.ID
	case tasktool.MoveReturn, tasktool.MoveFinish:
		to = made.RequestedBy.ID
	}
	return made, t.tell(ctx, to, made.ID)
}

// tell keeps that the call's bot wrote to the bot to in the task of the
// page, which may wake it (ADR-0450 decision 4). An organization's bots
// are not woken.
func (t markedTasks) tell(ctx context.Context, to, page string) error {
	if t.limited || to == "" || to == t.call.Bot {
		return nil
	}
	// The write is done, so what it wakes is kept though the call, or the
	// app, is ending.
	ctx = context.WithoutCancel(ctx)
	o, err := t.service.messages.Origin(ctx, t.call.Bot, t.call.Task)
	if err != nil {
		return err
	}
	return t.service.messages.Happened(ctx, t.call.Bot, to, page, o)
}

// Answer implements tasktool.Tasks.
func (t markedTasks) Answer(
	ctx context.Context, id, question string, d tasktool.AnswerDraft,
) (tasktool.Task, error) {
	if err := t.mayWrite(ctx, id); err != nil {
		return tasktool.Task{}, err
	}
	if err := t.service.left(ctx, t.call, id); err != nil {
		return tasktool.Task{}, err
	}
	// Who asked is read while the question is still open. A task the bot
	// may not read is refused by the answer itself.
	var asker string
	if !t.limited {
		asked, err := t.service.coworks.PersonalTasks.Questions(ctx, t.call.Bot, id)
		if err == nil {
			for _, q := range asked {
				if q.ID == question {
					asker = q.By.ID
				}
			}
		}
	}
	answered, err := t.Tasks.Answer(ctx, id, question, d)
	if answered, err = t.wrote(ctx, answered, err); err != nil || t.limited {
		return answered, err
	}
	return answered, t.tell(ctx, asker, id)
}

// Comment implements tasktool.Tasks. A comment wakes whom it mentions
// and whoever has the task.
func (t markedTasks) Comment(ctx context.Context, id, body string) (tasktool.Task, error) {
	if err := t.mayWrite(ctx, id); err != nil {
		return tasktool.Task{}, err
	}
	if err := t.service.left(ctx, t.call, id); err != nil {
		return tasktool.Task{}, err
	}
	commented, err := t.Tasks.Comment(ctx, id, body)
	if commented, err = t.wrote(ctx, commented, err); err != nil {
		return commented, err
	}
	for _, to := range commentWakes(body, working(commented)...) {
		if err := t.tell(ctx, to, commented.ID); err != nil {
			return commented, err
		}
	}
	return commented, nil
}

// working are who has t and who helps with it.
func working(t tasktool.Task) []string {
	out := []string{t.Assignee.ID}
	for _, h := range t.Helpers {
		out = append(out, h.ID)
	}
	return out
}

// commentWakes are whom a comment on a task of assignee's may wake:
// those it mentions and whoever has the task, but the owner.
func commentWakes(body string, working ...string) []string {
	told := task.Mentions(body)
	for _, who := range working {
		if !slices.Contains(told, who) {
			told = append(told, who)
		}
	}
	return slices.DeleteFunc(told, func(to string) bool { return to == "" || to == participant.OwnerID })
}

// wrote marks the page of a task that was written, which the answer
// shows.
func (t markedTasks) wrote(ctx context.Context, made tasktool.Task, err error) (tasktool.Task, error) {
	if err != nil {
		return made, err
	}
	outside, err := t.outside(ctx)
	if err != nil {
		return made, err
	}
	if err := t.service.echoed(ctx, t.call, outside, made.ID); err != nil {
		return made, err
	}
	return made, t.service.left(ctx, t.call, made.ID)
}
