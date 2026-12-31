package bottasks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

const (
	// tasksListed is how many tasks list_tasks asks for, and movesRead how many of a task's latest moves are
	// read, as the desktop's.
	tasksListed = 100
	movesRead   = 50
)

// tasks is the organization's tasks as one bot (tasktool.Tasks).
type tasks struct {
	service *Service
	// grn names the bot, and org and slug are its parts.
	grn, org, slug string
	// tokens are the call's.
	tokens tokens
}

// as is the tasks of the bot grn names, for one tool call of run.
func (s *Service) as(grn, run string, way bool) (tasks, error) {
	org, slug, ok := strings.Cut(strings.TrimPrefix(grn, "grn:"), "/iam/bot/")
	if !ok || org == "" || slug == "" || strings.Contains(slug, "/") {
		return tasks{}, fmt.Errorf("the bot's name at garam %q is no bot's", grn)
	}
	return tasks{service: s, grn: grn, org: url.PathEscape(org), slug: url.PathEscape(slug), tokens: tokens{run: run, way: way, of: map[string]string{}}}, nil
}

// send makes c as the bot.
func (t tasks) send(ctx context.Context, c call, out any) error {
	err := t.service.send(ctx, t.grn, t.tokens, c, out)
	if !t.tokens.way && errors.Is(err, hubtool.ErrNoRun) {
		return hubtool.ErrNoWay
	}
	return err
}

// person, move, task and the answers below are what garam's task routes answer.
type person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bot  bool   `json:"bot"`
}

type move struct {
	ID       string    `json:"id"`
	Move     string    `json:"move"`
	By       person    `json:"by"`
	At       time.Time `json:"at"`
	Status   string    `json:"status"`
	To       *person   `json:"to"`
	Note     string    `json:"note"`
	Question string    `json:"question"`
}

type task struct {
	Page        string  `json:"page"`
	Title       string  `json:"title"`
	Status      string  `json:"status"`
	Stage       string  `json:"stage"`
	Assignee    person  `json:"assignee"`
	RequestedBy person  `json:"requestedBy"`
	Accountable *person `json:"accountable"`
	Next        *person `json:"next"`
	Due         *struct {
		Start string `json:"start"`
	} `json:"due"`
	Last      move     `json:"last"`
	Questions int      `json:"questions"`
	Moves     []string `json:"moves"`
}

type button struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Note  string `json:"note,omitempty"`
}

type question struct {
	ID          string     `json:"id"`
	Text        string     `json:"text"`
	Buttons     []button   `json:"buttons"`
	By          person     `json:"by"`
	At          time.Time  `json:"at"`
	Yours       bool       `json:"yours"`
	WithdrawnAt *time.Time `json:"withdrawnAt"`
	Answer      *struct {
		Button *int      `json:"button"`
		Label  string    `json:"label"`
		Words  string    `json:"words"`
		By     person    `json:"by"`
		At     time.Time `json:"at"`
	} `json:"answer"`
}

type questionDraft struct {
	Text    string   `json:"text"`
	Buttons []button `json:"buttons"`
}

type taskDraft struct {
	Title    string         `json:"title"`
	Body     string         `json:"body,omitempty"`
	Assignee string         `json:"assignee,omitempty"`
	Due      string         `json:"due,omitempty"`
	Parent   string         `json:"parent,omitempty"`
	Ask      *questionDraft `json:"ask,omitempty"`
}

type moveDraft struct {
	Move string         `json:"move"`
	Over string         `json:"over"`
	To   string         `json:"to,omitempty"`
	Note string         `json:"note,omitempty"`
	Ask  *questionDraft `json:"ask,omitempty"`
}

type answerDraft struct {
	Button *int   `json:"button,omitempty"`
	Words  string `json:"words,omitempty"`
}

// orgPerson is a member or a bot of the organization the task is in.
func orgPerson(p person) tasktool.Person {
	return tasktool.Person{ID: p.ID, Name: p.Name, Bot: p.Bot, Standing: tasktool.StandingInOrg}
}

func orgOptional(p *person) *tasktool.Person {
	if p == nil {
		return nil
	}
	out := orgPerson(*p)
	return &out
}

func orgMove(m move) tasktool.Move {
	return tasktool.Move{
		ID: m.ID, Move: m.Move, By: orgPerson(m.By), At: m.At, Status: m.Status,
		To: orgOptional(m.To), Note: m.Note, Question: m.Question,
	}
}

func orgTask(t task) tasktool.Task {
	out := tasktool.Task{
		ID: t.Page, Title: t.Title, Status: t.Status, Stage: t.Stage,
		Assignee: orgPerson(t.Assignee), RequestedBy: orgPerson(t.RequestedBy),
		Accountable: orgOptional(t.Accountable), Next: orgOptional(t.Next),
		Last: orgMove(t.Last), OpenQuestions: t.Questions, Moves: t.Moves,
	}
	if t.Due != nil {
		out.Due = t.Due.Start
	}
	return out
}

func orgQuestion(q question) tasktool.Question {
	out := tasktool.Question{
		ID: q.ID, Text: q.Text, By: orgPerson(q.By), At: q.At, Yours: q.Yours, Withdrawn: q.WithdrawnAt != nil,
	}
	for _, b := range q.Buttons {
		out.Buttons = append(out.Buttons, tasktool.Button{Label: b.Label, Kind: b.Kind, Note: b.Note})
	}
	if a := q.Answer; a != nil {
		out.Answer = &tasktool.Answer{Button: a.Button, Label: a.Label, Words: a.Words, By: orgPerson(a.By), At: a.At}
	}
	return out
}

func orgAsk(a *tasktool.Ask) *questionDraft {
	if a == nil {
		return nil
	}
	buttons := make([]button, 0, len(a.Buttons))
	for _, b := range a.Buttons {
		buttons = append(buttons, button{Label: b.Label, Kind: b.Kind, Note: b.Note})
	}
	return &questionDraft{Text: a.Text, Buttons: buttons}
}

// pagePath is the route of the page id, with rest below it.
func (t tasks) pagePath(id, rest string) (string, error) {
	at, err := segment(id)
	if err != nil {
		return "", err
	}
	return "/v1/orgs/" + t.org + "/cowork/pages/" + at + rest, nil
}

// get reads the route of the page id with rest below it.
func (t tasks) get(ctx context.Context, id, rest string, query url.Values, out any) error {
	path, err := t.pagePath(id, rest)
	if err != nil {
		return err
	}
	return t.send(ctx, call{method: http.MethodGet, path: path, query: query, scope: []string{scopeRead}}, out)
}

// Self implements tasktool.Tasks.
func (t tasks) Self(context.Context) (string, error) { return t.grn, nil }

// List implements tasktool.Tasks.
func (t tasks) List(ctx context.Context, done bool) (tasktool.List, error) {
	query := url.Values{pageSize: {strconv.Itoa(tasksListed)}}
	if done {
		query.Set("done", "true")
	}
	var listed struct {
		Tasks         []task  `json:"tasks"`
		NextPageToken *string `json:"nextPageToken"`
	}
	err := t.send(ctx, call{
		method: http.MethodGet, path: "/v1/orgs/" + t.org + "/registered-bots/" + t.slug + "/cowork/tasks",
		query: query, scope: []string{scopeRead},
	}, &listed)
	if err != nil {
		return tasktool.List{}, err
	}
	out := tasktool.List{More: listed.NextPageToken != nil}
	for _, one := range listed.Tasks {
		out.Tasks = append(out.Tasks, orgTask(one))
	}
	return out, nil
}

func (t tasks) read(ctx context.Context, id string) (tasktool.Task, error) {
	var read task
	if err := t.get(ctx, id, "/task", nil, &read); err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(read), nil
}

// Read implements tasktool.Tasks. The task is read before what happened to it, so a move made between the
// two leaves the bot an over that is refused.
func (t tasks) Read(ctx context.Context, id string) (tasktool.Page, error) {
	read, err := t.read(ctx, id)
	if err != nil {
		return tasktool.Page{}, err
	}
	var page struct {
		Body   string `json:"body"`
		Editor string `json:"editor"`
	}
	if err := t.get(ctx, id, "", nil, &page); err != nil {
		return tasktool.Page{}, err
	}
	var moves struct {
		Moves         []move  `json:"moves"`
		NextPageToken *string `json:"nextPageToken"`
	}
	if err := t.get(ctx, id, "/task/moves", url.Values{pageSize: {strconv.Itoa(movesRead)}}, &moves); err != nil {
		return tasktool.Page{}, err
	}
	var questions struct {
		Questions []question `json:"questions"`
	}
	if err := t.get(ctx, id, "/questions", nil, &questions); err != nil {
		return tasktool.Page{}, err
	}
	out := tasktool.Page{
		Task: read, Body: page.Body, More: moves.NextPageToken != nil,
		Editor: tasktool.Person{ID: page.Editor, Bot: strings.Contains(page.Editor, "/bot/"), Standing: tasktool.StandingInOrg},
	}
	for _, q := range questions.Questions {
		out.Questions = append(out.Questions, orgQuestion(q))
	}
	for _, m := range moves.Moves {
		out.Moves = append(out.Moves, orgMove(m))
	}
	// garam answers the latest first.
	slices.Reverse(out.Moves)
	return out, nil
}

// reaching counts a write that reaches to, and answers the scope it needs: a task given to another, or a
// question to someone the task does not name, reaches them as a message does. A bot of an organization has
// no owner's chat to hold it for approval in, so what it may send is what the organization granted it, and
// how often is the hour's limit.
func (t tasks) reaching(to string) ([]string, error) {
	if to == "" || to == t.grn {
		return []string{scopeWrite}, nil
	}
	if err := t.service.reach(t.grn); err != nil {
		return nil, err
	}
	return []string{scopeWrite, scopeSend}, nil
}

// Give implements tasktool.Tasks.
func (t tasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	if d.Due != "" {
		if _, err := time.Parse(time.DateOnly, d.Due); err != nil {
			return tasktool.Task{}, errors.New("due is a day, as 2026-01-31")
		}
	}
	scope, err := t.reaching(d.Assignee)
	if err != nil {
		return tasktool.Task{}, err
	}
	var given task
	err = t.send(ctx, call{
		method: http.MethodPost, unsure: errUnsure, path: "/v1/orgs/" + t.org + "/cowork/tasks", scope: scope,
		body: taskDraft{Title: d.Title, Body: d.Body, Assignee: d.Assignee, Due: d.Due, Parent: d.Parent, Ask: orgAsk(d.Ask)},
	}, &given)
	if err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(given), nil
}

// parties are whom a task names already.
func parties(t tasktool.Task) []string {
	out := []string{t.Assignee.ID, t.RequestedBy.ID}
	for _, p := range []*tasktool.Person{t.Accountable, t.Next} {
		if p != nil {
			out = append(out, p.ID)
		}
	}
	return out
}

// Move implements tasktool.Tasks. Only a task given to someone else and a question to someone the task does
// not name reach anyone new: every other move answers whom the task names already.
func (t tasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	path, err := t.pagePath(id, "/task/moves")
	if err != nil {
		return tasktool.Task{}, err
	}
	scope := []string{scopeWrite}
	switch {
	case d.Move == tasktool.MoveAssign:
		if scope, err = t.reaching(d.To); err != nil {
			return tasktool.Task{}, err
		}
	case d.Move == tasktool.MoveAsk && d.To != "":
		read, err := t.read(ctx, id)
		if err != nil {
			return tasktool.Task{}, err
		}
		if read.Last.ID != d.Over {
			return tasktool.Task{}, tasktool.ErrMoved
		}
		if !slices.Contains(parties(read), d.To) {
			if scope, err = t.reaching(d.To); err != nil {
				return tasktool.Task{}, err
			}
		}
	}
	var moved task
	err = t.send(ctx, call{
		method: http.MethodPost, unsure: errUnsure, path: path, scope: scope,
		body: moveDraft{Move: d.Move, Over: d.Over, To: d.To, Note: d.Note, Ask: orgAsk(d.Ask)},
	}, &moved)
	if err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(moved), nil
}

// Answer implements tasktool.Tasks. garam's route takes no move to answer over, so the task is read first
// and an answer to one that moved is not sent.
func (t tasks) Answer(ctx context.Context, id, questionID string, d tasktool.AnswerDraft) (tasktool.Task, error) {
	asked, err := segment(questionID)
	if err != nil {
		return tasktool.Task{}, err
	}
	path, err := t.pagePath(id, "/questions/"+asked+"/answer")
	if err != nil {
		return tasktool.Task{}, err
	}
	read, err := t.read(ctx, id)
	if err != nil {
		return tasktool.Task{}, err
	}
	if read.Last.ID != d.Over {
		return tasktool.Task{}, tasktool.ErrMoved
	}
	var answered task
	err = t.send(ctx, call{
		method: http.MethodPost, unsure: errUnsure, path: path, scope: []string{scopeRead}, body: answerDraft{Button: d.Button, Words: d.Words},
	}, &answered)
	if err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(answered), nil
}
