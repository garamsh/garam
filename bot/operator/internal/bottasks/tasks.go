package bottasks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

const (
	// tasksListed is how many tasks list_tasks asks for, movesRead how many of a task's latest moves are read,
	// recordsRead how many questions or comments a page of them holds and commentPages how many pages of
	// comments are read, as the desktop's.
	tasksListed  = 100
	movesRead    = 50
	recordsRead  = 100
	commentPages = 10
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

// person, move, task and the answers below are what garam's routes answer.
type person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bot  bool   `json:"bot"`
}

type move struct {
	ID   string `json:"id"`
	Move string `json:"move"`
	// By is absent where garam made the move.
	By       *person   `json:"by"`
	At       time.Time `json:"at"`
	Status   string    `json:"status"`
	To       *person   `json:"to"`
	Note     string    `json:"note"`
	Question string    `json:"question"`
}

type task struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Text        string   `json:"text"`
	Unreadable  bool     `json:"unreadable"`
	Status      string   `json:"status"`
	Stage       string   `json:"stage"`
	Assignee    person   `json:"assignee"`
	RequestedBy person   `json:"requestedBy"`
	Accountable *person  `json:"accountable"`
	Next        *person  `json:"next"`
	Helpers     []person `json:"helpers"`
	// Version is what a change of the helpers is made over.
	Version  int      `json:"version"`
	Due      string   `json:"due"`
	Links    []string `json:"links"`
	Unshared []struct {
		Link string `json:"link"`
	} `json:"unshared"`
	Last      move     `json:"last"`
	Questions int      `json:"questions"`
	Comments  int      `json:"comments"`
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

type taskComment struct {
	ID       string     `json:"id"`
	By       person     `json:"by"`
	Body     string     `json:"body"`
	At       time.Time  `json:"at"`
	EditedAt *time.Time `json:"editedAt"`
}

type preview struct {
	Link  string `json:"link"`
	State string `json:"state"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
}

type questionDraft struct {
	Text    string   `json:"text"`
	Buttons []button `json:"buttons"`
}

type taskDraft struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Text     string         `json:"text,omitempty"`
	Assignee string         `json:"assignee,omitempty"`
	Due      string         `json:"due,omitempty"`
	Helpers  []string       `json:"helpers,omitempty"`
	Links    []string       `json:"links,omitempty"`
	Ask      *questionDraft `json:"ask,omitempty"`
}

type commentDraft struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

type moveDraft struct {
	Move string         `json:"move"`
	Over string         `json:"over"`
	To   string         `json:"to,omitempty"`
	Note string         `json:"note,omitempty"`
	Ask  *questionDraft `json:"ask,omitempty"`
}

type helpersDraft struct {
	Helpers []string `json:"helpers"`
	Version int      `json:"version"`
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
	out := tasktool.Move{
		ID: m.ID, Move: m.Move, At: m.At, Status: m.Status, To: orgOptional(m.To), Note: m.Note, Question: m.Question,
	}
	if m.By != nil {
		out.By = orgPerson(*m.By)
	}
	return out
}

func orgTask(self string, t task) tasktool.Task {
	out := tasktool.Task{
		ID: t.ID, Title: t.Title, Status: t.Status, Stage: t.Stage,
		Assignee: orgPerson(t.Assignee), RequestedBy: orgPerson(t.RequestedBy),
		Accountable: orgOptional(t.Accountable), Next: orgOptional(t.Next), Due: t.Due,
		Last: orgMove(t.Last), OpenQuestions: t.Questions, Comments: t.Comments, Moves: t.Moves,
	}
	for _, u := range t.Unshared {
		out.Unshared = append(out.Unshared, u.Link)
	}
	for _, h := range t.Helpers {
		out.Helpers = append(out.Helpers, orgPerson(h))
		out.Helping = out.Helping || h.ID == self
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

// taskPath is the route of the task id, with rest below it.
func (t tasks) taskPath(id, rest string) (string, error) {
	at, err := segment(id)
	if err != nil {
		return "", err
	}
	return "/v1/orgs/" + t.org + "/tasks/" + at + rest, nil
}

// getTask reads the route of the task id with rest below it.
func (t tasks) getTask(ctx context.Context, id, rest string, query url.Values, out any) error {
	path, err := t.taskPath(id, rest)
	if err != nil {
		return err
	}
	return t.send(ctx, call{method: http.MethodGet, path: path, query: query, scope: []string{scopeTaskRead}, by: garamItself}, out)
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
		method: http.MethodGet, path: "/v1/orgs/" + t.org + "/bots/" + t.slug + "/tasks",
		query: query, scope: []string{scopeTaskRead}, by: garamItself,
	}, &listed)
	if err != nil {
		return tasktool.List{}, err
	}
	out := tasktool.List{More: listed.NextPageToken != nil}
	for _, one := range listed.Tasks {
		out.Tasks = append(out.Tasks, orgTask(t.grn, one))
	}
	return out, nil
}

func (t tasks) read(ctx context.Context, id string) (task, error) {
	var read task
	err := t.getTask(ctx, id, "", nil, &read)
	return read, err
}

// Read implements tasktool.Tasks. The task is read before what happened to it, so a move made between the
// two leaves the bot an over that is refused.
func (t tasks) Read(ctx context.Context, id string) (tasktool.Detail, error) {
	read, err := t.read(ctx, id)
	if err != nil {
		return tasktool.Detail{}, err
	}
	var moves struct {
		Moves         []move  `json:"moves"`
		NextPageToken *string `json:"nextPageToken"`
	}
	if err := t.getTask(ctx, id, "/moves", url.Values{pageSize: {strconv.Itoa(movesRead)}}, &moves); err != nil {
		return tasktool.Detail{}, err
	}
	questions, err := t.questions(ctx, id)
	if err != nil {
		return tasktool.Detail{}, err
	}
	out := tasktool.Detail{
		Task: orgTask(t.grn, read), Text: read.Text, Unreadable: read.Unreadable, More: moves.NextPageToken != nil,
	}
	out.Questions = questions
	for _, m := range moves.Moves {
		out.Moves = append(out.Moves, orgMove(m))
	}
	// garam answers the latest first.
	slices.Reverse(out.Moves)
	if out.Comments, out.MoreComments, err = t.comments(ctx, id); err != nil {
		return tasktool.Detail{}, err
	}
	out.Links = t.previews(ctx, read.Links)
	return out, nil
}

// questions reads every question of the task, the first asked first: the
// open one is often the latest.
func (t tasks) questions(ctx context.Context, id string) ([]tasktool.Question, error) {
	var out []tasktool.Question
	query := url.Values{pageSize: {strconv.Itoa(recordsRead)}}
	for {
		var listed struct {
			Questions     []question `json:"questions"`
			NextPageToken *string    `json:"nextPageToken"`
		}
		if err := t.getTask(ctx, id, "/questions", query, &listed); err != nil {
			return nil, err
		}
		for _, q := range listed.Questions {
			out = append(out, orgQuestion(q))
		}
		if listed.NextPageToken == nil {
			return out, nil
		}
		query.Set("pageToken", *listed.NextPageToken)
	}
}

// comments reads the task's comments, the first first, and says whether it left later ones unread.
func (t tasks) comments(ctx context.Context, id string) ([]tasktool.Comment, bool, error) {
	var out []tasktool.Comment
	query := url.Values{pageSize: {strconv.Itoa(recordsRead)}}
	for range commentPages {
		var listed struct {
			Comments      []taskComment `json:"comments"`
			NextPageToken *string       `json:"nextPageToken"`
		}
		if err := t.getTask(ctx, id, "/comments", query, &listed); err != nil {
			return nil, false, err
		}
		for _, c := range listed.Comments {
			out = append(out, tasktool.Comment{ID: c.ID, By: orgPerson(c.By), Body: c.Body, At: c.At, Edited: c.EditedAt != nil})
		}
		if listed.NextPageToken == nil {
			return out, false, nil
		}
		query.Set("pageToken", *listed.NextPageToken)
	}
	return out, true, nil
}

// previews is what links lead to as the bot may read it. A page's title is answered to a token that reads
// pages too; where the previews cannot be had the links are answered as unavailable, as a task reads
// without them.
func (t tasks) previews(ctx context.Context, links []string) []tasktool.Link {
	if len(links) == 0 {
		return nil
	}
	var answered struct {
		Previews []preview `json:"previews"`
	}
	err := t.send(ctx, call{
		method: http.MethodPost, path: "/v1/orgs/" + t.org + "/links/preview", scope: []string{scopeTaskRead, scopeRead},
		body: map[string][]string{"links": links}, by: garamItself,
	}, &answered)
	out := make([]tasktool.Link, 0, len(links))
	if err != nil {
		t.service.cfg.Log.Warn("a task's links were not previewed", "bot", t.grn, "error", err)
		for _, l := range links {
			out = append(out, tasktool.Link{ID: l, State: "unavailable"})
		}
		return out
	}
	for _, p := range answered.Previews {
		out = append(out, tasktool.Link{ID: p.Link, State: p.State, Kind: p.Kind, Title: p.Title})
	}
	return out
}

// reaching counts a write that reaches to, and answers the scope it needs beside base: a task given to
// another, or a question or a mention to someone the task does not name, reaches them as a message does. A
// bot of an organization has no owner's chat to hold it for approval in, so what it may send is what the
// organization granted it, and how often is the hour's limit.
func (t tasks) reaching(base string, to ...string) ([]string, error) {
	if !slices.ContainsFunc(to, func(one string) bool { return one != "" && one != t.grn }) {
		return []string{base}, nil
	}
	if err := t.service.reach(t.grn); err != nil {
		return nil, err
	}
	return []string{base, scopeSend}, nil
}

// pageLinks are the pages ids as a task links them.
func (t tasks) pageLinks(ids []string) []string {
	out := slices.Clone(ids)
	for i, id := range out {
		out[i] = "grn:" + t.org + "/iam/document/" + id
	}
	return out
}

// Give implements tasktool.Tasks.
func (t tasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	if d.Due != "" {
		if _, err := time.Parse(time.DateOnly, d.Due); err != nil {
			return tasktool.Task{}, errors.New("due is a day, as 2026-01-31")
		}
	}
	scope, err := t.reaching(scopeTaskWrite, append([]string{d.Assignee}, d.Helpers...)...)
	if err != nil {
		return tasktool.Task{}, err
	}
	var given task
	err = t.send(ctx, call{
		method: http.MethodPost, unsure: errUnsure, path: "/v1/orgs/" + t.org + "/tasks", scope: scope, by: garamItself,
		body: taskDraft{
			ID: uuid.NewString(), Title: d.Title, Text: d.Text, Assignee: d.Assignee, Due: d.Due, Helpers: d.Helpers, Links: t.pageLinks(d.Links),
			Ask: orgAsk(d.Ask),
		},
	}, &given)
	if err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(t.grn, given), nil
}

// parties are whom a task names already.
func parties(t tasktool.Task) []string {
	out := []string{t.Assignee.ID, t.RequestedBy.ID}
	for _, p := range []*tasktool.Person{t.Accountable, t.Next} {
		if p != nil {
			out = append(out, p.ID)
		}
	}
	for _, p := range t.Helpers {
		out = append(out, p.ID)
	}
	return out
}

// Move implements tasktool.Tasks. Only a task given to someone else and a question to someone the task does
// not name reach anyone new: every other move answers whom the task names already.
func (t tasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	path, err := t.taskPath(id, "/moves")
	if err != nil {
		return tasktool.Task{}, err
	}
	scope := []string{scopeTaskWrite}
	switch {
	case d.Move == tasktool.MoveAssign:
		if scope, err = t.reaching(scopeTaskWrite, d.To); err != nil {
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
		if !slices.Contains(parties(orgTask(t.grn, read)), d.To) {
			if scope, err = t.reaching(scopeTaskWrite, d.To); err != nil {
				return tasktool.Task{}, err
			}
		}
	}
	var moved task
	err = t.send(ctx, call{
		method: http.MethodPost, unsure: errUnsure, path: path, scope: scope, by: garamItself,
		body: moveDraft{Move: d.Move, Over: d.Over, To: d.To, Note: d.Note, Ask: orgAsk(d.Ask)},
	}, &moved)
	if err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(t.grn, moved), nil
}

// SetHelpers implements tasktool.Tasks. garam's route takes the version read and no move, so the task is
// read first and helpers of one that moved are not sent. Naming someone the task does not name reaches them.
func (t tasks) SetHelpers(ctx context.Context, id, over string, helpers []string) (tasktool.Task, error) {
	path, err := t.taskPath(id, "/helpers")
	if err != nil {
		return tasktool.Task{}, err
	}
	read, err := t.read(ctx, id)
	if err != nil {
		return tasktool.Task{}, err
	}
	if read.Last.ID != over {
		return tasktool.Task{}, tasktool.ErrMoved
	}
	named := parties(orgTask(t.grn, read))
	unnamed := slices.DeleteFunc(slices.Clone(helpers), func(one string) bool { return slices.Contains(named, one) })
	scope, err := t.reaching(scopeTaskWrite, unnamed...)
	if err != nil {
		return tasktool.Task{}, err
	}
	var changed task
	err = t.send(ctx, call{
		method: http.MethodPut, unsure: errUnsure, path: path, scope: scope, by: garamItself,
		body: helpersDraft{Helpers: append([]string{}, helpers...), Version: read.Version},
	}, &changed)
	if err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(t.grn, changed), nil
}

// Answer implements tasktool.Tasks. garam's route takes no move to answer over, so the task is read first
// and an answer to one that moved is not sent.
func (t tasks) Answer(ctx context.Context, id, questionID string, d tasktool.AnswerDraft) (tasktool.Task, error) {
	asked, err := segment(questionID)
	if err != nil {
		return tasktool.Task{}, err
	}
	path, err := t.taskPath(id, "/questions/"+asked+"/answer")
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
		method: http.MethodPost, unsure: errUnsure, path: path, scope: []string{scopeTaskRead}, by: garamItself,
		body: answerDraft{Button: d.Button, Words: d.Words},
	}, &answered)
	if err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(t.grn, answered), nil
}

// mentionRefs finds whom a comment's Markdown mentions, as garam's lib/task writes one.
var mentionRefs = regexp.MustCompile(`\]\(person:([^)\s]+)\)`)

// Comment implements tasktool.Tasks. A mention of someone the task does not name reaches them, so the task
// is read for a comment that mentions anybody.
func (t tasks) Comment(ctx context.Context, id, body string) (tasktool.Task, error) {
	path, err := t.taskPath(id, "/comments")
	if err != nil {
		return tasktool.Task{}, err
	}
	scope := []string{scopeTaskRead}
	if found := mentionRefs.FindAllStringSubmatch(body, -1); len(found) > 0 {
		read, err := t.read(ctx, id)
		if err != nil {
			return tasktool.Task{}, err
		}
		named := parties(orgTask(t.grn, read))
		var others []string
		for _, one := range found {
			if !slices.Contains(named, one[1]) {
				others = append(others, one[1])
			}
		}
		if scope, err = t.reaching(scopeTaskRead, others...); err != nil {
			return tasktool.Task{}, err
		}
	}
	err = t.send(ctx, call{
		method: http.MethodPost, unsure: errUnsure, path: path, scope: scope, by: garamItself,
		body: commentDraft{ID: uuid.NewString(), Body: body},
	}, &taskComment{})
	if err != nil {
		return tasktool.Task{}, err
	}
	read, err := t.read(ctx, id)
	if err != nil {
		return tasktool.Task{}, fmt.Errorf("the comment was kept, but the task could not be read after it: %w", err)
	}
	return orgTask(t.grn, read), nil
}
