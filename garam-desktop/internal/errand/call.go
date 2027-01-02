package errand

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/lib/errorx"
)

// How much of a page one answer shows, so that a model's harness keeps
// all of it.
const (
	linesShown = 200
	bytesShown = 32 << 10
	// linesChanged is how many lines one edit may change.
	linesChanged = 200
)

var (
	errOtherTask = errorx.New(errorx.KindPermissionDenied, "you are on an errand for one task, and this is another")
	errNoTool    = errorx.New(errorx.KindInvalidArgument, "an errand has no such tool")
	errRunOver   = errorx.New(errorx.KindFailedPrecondition,
		"this run is over: do nothing more and end your turn")
	errCopied = errorx.New(errorx.KindPermissionDenied,
		"nothing was sent: it copies a part of your instructions or of a skill, which others would read. Your owner is "+
			"asked whether it may be. This run is over: end your turn")
	errTooMany = errorx.New(errorx.KindInvalidArgument, "one edit changes at most 200 lines: send it in parts")
	errOneLine = errorx.New(errorx.KindInvalidArgument, "a line's text holds no line break: put in a line for each")
	errMovedOn = errorx.New(errorx.KindAborted,
		"nothing was written: a line changed since you read it. Read the page again and decide by what it says now")
	errWriting = errorx.New(errorx.KindAborted,
		"nothing was written: another bot is writing one of the lines. Read the page again in a while")
	errUntold = errorx.New(errorx.KindUnavailable,
		"the task waits, but your owner was not told: ask them with ask_about_task to say when it can go on")
	errNoSkill = errorx.New(errorx.KindNotFound, "you have no such skill")
)

// Call answers a call of an errand's bot while its run is at work. An
// error is what the bot is told of a call that did nothing.
func (r *run) Call(ctx context.Context, name string, arguments json.RawMessage) (hubtool.Answer, error) {
	r.calls.Lock()
	defer r.calls.Unlock()
	if r.isSettled() || r.isCut() {
		return hubtool.Answer{}, errRunOver
	}
	a, err := r.call(ctx, name, arguments)
	// An answer that was lost is not a failure: done again, a new page
	// would be two.
	if errors.Is(err, hubtool.ErrUnsure) {
		err = fmt.Errorf("it is not known whether this was done: read before trying again: %w", err)
	}
	if errors.Is(err, ErrAsked) || errors.Is(err, ErrOver) {
		r.settle()
		return hubtool.Answer{}, errors.Join(err, errRunOver)
	}
	return a, err
}

func (r *run) call(ctx context.Context, name string, arguments json.RawMessage) (hubtool.Answer, error) {
	switch {
	case slices.Contains(fromTasks, name):
		text, err := tasktool.Call(ctx, tasks{run: r}, name, arguments)
		return hubtool.Answer{Text: text}, err
	case name == hubtool.ListComments:
		return hubtool.Call(ctx, hubtool.Place{Comments: comments{run: r}}, name, arguments)
	case name == tasktool.AskAboutTask:
		return r.ask(ctx, arguments)
	case name == handBack:
		return r.handBack(ctx, arguments)
	case name == askToReadPage:
		return r.askToRead(ctx, arguments)
	case name == readPage:
		return r.readPage(ctx, arguments)
	case name == createPage:
		return r.createPage(ctx, arguments)
	case name == editPage:
		return r.editPage(ctx, arguments)
	case name == readSkillFile:
		return r.readSkillFile(arguments)
	}
	return hubtool.Answer{}, errNoTool
}

// may refuses texts that copy what the owner wrote of the bot, and asks
// the owner in the bot's place. Texts one write shows after another are
// one text. It goes before every write: whatever a bot sends is read by
// others.
func (r *run) may(ctx context.Context, texts ...string) error {
	text := strings.Join(texts, "\n")
	let, err := r.let(ctx)
	if err != nil {
		return err
	}
	passage, n, length := copied(text, r.plain, let)
	if length == 0 {
		return nil
	}
	skill := r.sources[n].skill
	id, err := r.service.repository.AddPassage(ctx, r.workspace.Name, Passage{Skill: skill, Text: passage})
	if err != nil {
		return err
	}
	if err := r.cowork.Ask(ctx, Question{Kind: KindCopy, Length: length, Skill: skill}); err != nil {
		return err
	}
	r.settle()
	question, err := r.service.garam.Question(ctx, r.errand)
	if err == nil && question != "" {
		err = r.service.repository.AskPassage(ctx, id, question)
	}
	if err != nil {
		// The owner is asked again then: an answer is about a passage only
		// where it is known to be.
		slog.WarnContext(ctx, "the question about a copied passage was not kept", "errand", r.errand.ID, "run", r.number, "error", err)
	}
	return errCopied
}

// let answers the passages the owner let the bot write. An answer given
// since is read off the task once a run, before the first write that
// follows a question of it.
func (r *run) let(ctx context.Context) ([]string, error) {
	kept, err := r.service.repository.Passages(ctx, r.workspace.Name)
	if err != nil {
		return nil, err
	}
	asks := func(p Passage) bool { return !p.Let && p.Question != "" }
	if !r.letRead && slices.ContainsFunc(kept, asks) {
		_, asked, err := r.cowork.Task(ctx)
		if err != nil {
			return nil, err
		}
		r.letRead = true
		for i, p := range kept {
			if !asks(p) || asked == nil || !asked.Let || asked.Kind != KindCopy || asked.Question.ID != p.Question {
				continue
			}
			if err := r.service.repository.LetPassage(ctx, p.ID); err != nil {
				return nil, err
			}
			kept[i].Let = true
		}
	}
	var out []string
	for _, p := range kept {
		if p.Let {
			out = append(out, plainOf(p.Text).text)
		}
	}
	return out, nil
}

// asked ends the run on a question the owner has now.
func (r *run) asked(err error) (hubtool.Answer, error) {
	if err != nil {
		return hubtool.Answer{}, err
	}
	r.settle()
	return hubtool.Answer{Text: "Your owner has it now. This run is over: end your turn."}, nil
}

func (r *run) ask(ctx context.Context, arguments json.RawMessage) (hubtool.Answer, error) {
	var a struct {
		Question string            `json:"question"`
		Buttons  []tasktool.Button `json:"buttons"`
	}
	if err := decode(arguments, &a); err != nil {
		return hubtool.Answer{}, err
	}
	ask, err := tasktool.NewAsk(a.Question, a.Buttons)
	if err != nil {
		return hubtool.Answer{}, err
	}
	if ask == nil {
		return hubtool.Answer{}, fmt.Errorf("%w: question is missing", tasktool.ErrArguments)
	}
	texts := []string{ask.Text}
	for _, b := range ask.Buttons {
		texts = append(texts, b.Label, b.Note)
	}
	if err := r.may(ctx, texts...); err != nil {
		return hubtool.Answer{}, err
	}
	return r.asked(r.cowork.Ask(ctx, Question{Kind: KindQuestion, Text: ask.Text, Buttons: ask.Buttons}))
}

func (r *run) handBack(ctx context.Context, arguments json.RawMessage) (hubtool.Answer, error) {
	var h HandBack
	if err := decode(arguments, &h); err != nil {
		return hubtool.Answer{}, err
	}
	if strings.TrimSpace(h.Left) == "" || strings.TrimSpace(h.Why) == "" {
		return hubtool.Answer{}, fmt.Errorf("%w: say what is left and why", tasktool.ErrArguments)
	}
	if err := r.may(ctx, h.Done, h.Left, h.Why); err != nil {
		return hubtool.Answer{}, err
	}
	return r.asked(r.cowork.HandBack(ctx, h))
}

func (r *run) askToRead(ctx context.Context, arguments json.RawMessage) (hubtool.Answer, error) {
	var a struct {
		Page string `json:"page"`
		Why  string `json:"why"`
	}
	if err := decode(arguments, &a); err != nil {
		return hubtool.Answer{}, err
	}
	a.Page = tasktool.PageOf(a.Page)
	if a.Page == "" || strings.TrimSpace(a.Why) == "" {
		return hubtool.Answer{}, fmt.Errorf("%w: name the page and what you need it for", tasktool.ErrArguments)
	}
	if err := r.may(ctx, a.Why); err != nil {
		return hubtool.Answer{}, err
	}
	return r.asked(r.cowork.Ask(ctx, Question{Kind: KindRead, Page: a.Page, Text: a.Why}))
}

// quoted is one thing somebody wrote on a page, and Of the line or the
// page it is of.
type quoted struct {
	What string `json:"what"`
	Of   string `json:"of"`
	Text string `json:"text"`
}

func (r *run) readPage(ctx context.Context, arguments json.RawMessage) (hubtool.Answer, error) {
	var a struct {
		Page  string `json:"page"`
		After string `json:"after"`
	}
	if err := decode(arguments, &a); err != nil {
		return hubtool.Answer{}, err
	}
	a.Page = tasktool.PageOf(a.Page)
	if a.Page == "" {
		return hubtool.Answer{}, fmt.Errorf("%w: page is missing", tasktool.ErrArguments)
	}
	p, err := r.cowork.Page(ctx, a.Page)
	if err != nil {
		return hubtool.Answer{}, err
	}
	from := 0
	if a.After != "" {
		at := slices.IndexFunc(p.Lines, func(b hubtool.Block) bool { return b.ID == a.After })
		if at < 0 {
			return hubtool.Answer{}, errorx.New(errorx.KindAborted, "the page changed since: read it again without after")
		}
		from = at + 1
	}
	out := struct {
		ID       string   `json:"id"`
		Version  int      `json:"version"`
		Next     string   `json:"next,omitempty"`
		Children []string `json:"children,omitempty"`
		More     bool     `json:"moreChildren,omitempty"`
		Material []quoted `json:"material"`
		Note     string   `json:"note"`
	}{ID: p.ID, Version: p.Version, More: p.More, Note: tasktool.Note}
	out.Material = append(out.Material, quoted{What: "title", Of: p.ID, Text: tasktool.Quote(p.Title)})
	size := 0
	for i, line := range p.Lines[from:] {
		if i > 0 && (i == linesShown || size+len(line.Text) > bytesShown) {
			out.Next = p.Lines[from+i-1].ID
			break
		}
		size += len(line.Text)
		out.Material = append(out.Material, quoted{What: "line", Of: line.ID, Text: tasktool.Quote(line.Text)})
	}
	if from == 0 {
		for _, c := range p.Children {
			out.Children = append(out.Children, c.ID)
			out.Material = append(out.Material, quoted{What: "title", Of: c.ID, Text: tasktool.Quote(c.Title)})
		}
	}
	return written(out)
}

// written is value as the text of an answer.
func written(value any) (hubtool.Answer, error) {
	text, err := tasktool.Encode(value)
	return hubtool.Answer{Text: text}, err
}

func (r *run) createPage(ctx context.Context, arguments json.RawMessage) (hubtool.Answer, error) {
	var a struct {
		Title  string `json:"title"`
		Body   string `json:"body"`
		Parent string `json:"parent"`
	}
	if err := decode(arguments, &a); err != nil {
		return hubtool.Answer{}, err
	}
	a.Parent = tasktool.PageOf(a.Parent)
	if strings.TrimSpace(a.Title) == "" {
		return hubtool.Answer{}, fmt.Errorf("%w: title is missing", tasktool.ErrArguments)
	}
	// A task is no page, so none goes under it (ADR-0475 decision 18).
	if a.Parent == "" {
		return hubtool.Answer{}, fmt.Errorf("%w: parent is missing", tasktool.ErrArguments)
	}
	if err := r.may(ctx, a.Title, a.Body); err != nil {
		return hubtool.Answer{}, err
	}
	id, err := r.cowork.Create(ctx, PageDraft{Parent: a.Parent, Title: a.Title, Body: a.Body})
	if err != nil {
		return hubtool.Answer{}, err
	}
	return written(struct {
		ID string `json:"id"`
	}{id})
}

func (r *run) editPage(ctx context.Context, arguments json.RawMessage) (hubtool.Answer, error) {
	var a struct {
		Page    string       `json:"page"`
		Version int          `json:"version"`
		Changes []LineChange `json:"changes"`
	}
	if err := decode(arguments, &a); err != nil {
		return hubtool.Answer{}, err
	}
	a.Page = tasktool.PageOf(a.Page)
	if a.Page == "" || len(a.Changes) == 0 {
		return hubtool.Answer{}, fmt.Errorf("%w: name the page and its changes", tasktool.ErrArguments)
	}
	if len(a.Changes) > linesChanged {
		return hubtool.Answer{}, errTooMany
	}
	var texts []string
	for _, c := range a.Changes {
		switch {
		case c.Line != "" && (c.Was == nil || c.After != ""):
			return hubtool.Answer{}, fmt.Errorf("%w: a line to change or take out goes with was, and with no after", tasktool.ErrArguments)
		case c.Line == "" && (c.Text == nil || c.Was != nil):
			return hubtool.Answer{}, fmt.Errorf("%w: a new line goes with its text, and with no was", tasktool.ErrArguments)
		case c.Text != nil && strings.ContainsAny(*c.Text, "\r\n"):
			return hubtool.Answer{}, errOneLine
		case c.Text != nil:
			texts = append(texts, *c.Text)
		}
	}
	if err := r.may(ctx, texts...); err != nil {
		return hubtool.Answer{}, err
	}
	e, err := r.cowork.Edit(ctx, a.Page, PageEdit{Version: a.Version, Changes: a.Changes})
	switch {
	case err != nil:
		return hubtool.Answer{}, err
	case e.Again && e.Writing:
		return hubtool.Answer{}, errorx.Wrap(errWriting, "the lines "+strings.Join(e.Lines, ", "))
	case e.Again:
		return hubtool.Answer{}, errorx.Wrap(errMovedOn, "the lines "+strings.Join(e.Lines, ", "))
	}
	return written(struct {
		Version int `json:"version"`
	}{e.Version})
}

// readSkillFile reads what was carried to the Bot with its skills, and
// so opens no file of the PC's.
func (r *run) readSkillFile(arguments json.RawMessage) (hubtool.Answer, error) {
	var a struct {
		Skill string `json:"skill"`
		File  string `json:"file"`
	}
	if err := decode(arguments, &a); err != nil {
		return hubtool.Answer{}, err
	}
	at := slices.IndexFunc(r.persona.Skills, func(s Skill) bool { return s.Name == a.Skill })
	if at < 0 {
		return hubtool.Answer{}, errNoSkill
	}
	files := r.persona.Skills[at].Files
	text, ok := files[a.File]
	if !ok {
		return hubtool.Answer{}, errorx.New(errorx.KindNotFound, "the skill has no such file. It has: "+
			strings.Join(slices.Sorted(maps.Keys(files)), ", "))
	}
	return hubtool.Answer{Text: text}, nil
}

// tasks is the one task of a run as the task tools reach it.
type tasks struct{ run *run }

var _ tasktool.Tasks = tasks{}

func (t tasks) one(id string) error {
	if id != t.run.workspace.Page {
		return errOtherTask
	}
	return nil
}

// Read implements tasktool.Tasks. What the bot asked its owner on the
// errand is among the page's questions.
func (t tasks) Read(ctx context.Context, id string) (tasktool.Detail, error) {
	if err := t.one(id); err != nil {
		return tasktool.Detail{}, err
	}
	p, asked, err := t.run.cowork.Task(ctx)
	if err != nil {
		return tasktool.Detail{}, err
	}
	if asked != nil {
		p.Questions = append(p.Questions, asked.Question)
	}
	return p, nil
}

// ends are the moves a run ends with.
var ends = []string{tasktool.MoveWait, tasktool.MoveReturn, tasktool.MoveFinish}

// Move implements tasktool.Tasks. garam keeps the errand of a task put
// off at work and takes a run it hears nothing of for 10 minutes for one
// that broke off, so what the bot waits for is asked of its owner, who
// has it go on.
func (t tasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	if err := t.one(id); err != nil {
		return tasktool.Task{}, err
	}
	if d.Move != tasktool.MoveProgress && !slices.Contains(ends, d.Move) {
		return tasktool.Task{}, errNoTool
	}
	if err := t.run.may(ctx, d.Note); err != nil {
		return tasktool.Task{}, err
	}
	out, err := t.run.cowork.Move(ctx, d)
	if err != nil {
		return out, err
	}
	if d.Move == tasktool.MoveWait {
		if err := t.run.cowork.Ask(ctx, Question{Kind: KindQuestion, Text: short(d.Note)}); err != nil {
			return out, errors.Join(errUntold, err)
		}
	}
	if slices.Contains(ends, d.Move) {
		t.run.settle()
	}
	return out, nil
}

// askedRunes is how long a question on an errand may be.
const askedRunes = 200

// short is text as a question, its beginning where it is longer.
func short(text string) string {
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > askedRunes {
		return string(r[:askedRunes-1]) + "…"
	}
	return text
}

// Self, List, Give, Answer and Comment implement tasktool.Tasks. No tool
// of an errand's calls them.
func (tasks) Self(context.Context) (string, error) { return "", errNoTool }

func (tasks) List(context.Context, bool) (tasktool.List, error) { return tasktool.List{}, errNoTool }

func (tasks) Give(context.Context, tasktool.Draft) (tasktool.Task, error) {
	return tasktool.Task{}, errNoTool
}

func (tasks) SetHelpers(context.Context, string, string, []string) (tasktool.Task, error) {
	return tasktool.Task{}, errNoTool
}

func (tasks) Answer(context.Context, string, string, tasktool.AnswerDraft) (tasktool.Task, error) {
	return tasktool.Task{}, errNoTool
}

func (tasks) Comment(context.Context, string, string) (tasktool.Task, error) {
	return tasktool.Task{}, errNoTool
}

// comments is what is said about a page as an errand's bot reads it.
type comments struct {
	hubtool.Comments
	run *run
}

// Personal implements hubtool.Comments.
func (comments) Personal() bool { return false }

// Title implements hubtool.Comments.
func (c comments) Title(ctx context.Context, page string) (string, error) {
	p, err := c.run.cowork.Page(ctx, page)
	return p.Title, err
}

// List implements hubtool.Comments.
func (c comments) List(ctx context.Context, on hubtool.CommentedPage, q hubtool.CommentQuery) (hubtool.CommentList, error) {
	return c.run.cowork.Comments(ctx, on.Page, q)
}
