package account

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// BotTasks is the bottool.Tasks of an organization over the platform:
// each call presents the registered bot's delegated token for what its
// route needs, so the platform decides what the bot may do and records
// it as who did it (ADR-0377 decision 13, garam-server ADR-0374).
type BotTasks struct {
	Client *Client
	Acting Acting
}

var _ bottool.Tasks = BotTasks{}

// Tasks is the bottool.Tasks of the bots that act through p's client,
// each as itself.
func (p RegisteredBots) Tasks(acting Acting) bottool.Tasks {
	return BotTasks{Client: p.Client, Acting: acting}
}

// As implements bottool.Tasks.
func (b BotTasks) As(bot, chat string) tasktool.Tasks {
	return botTasks{BotTasks: b, bot: bot, forOwner: chat != ""}
}

// Questions implements bottool.Tasks.
func (b BotTasks) Questions(ctx context.Context, bot, id string) ([]tasktool.Question, error) {
	api, a, _, err := BotBoard(b).as(ctx, bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	return taskQuestions(ctx, api, a.Organization, id)
}

// botTasks is BotTasks as one bot. forOwner says its owner asked for
// the tasks it gives, in their own chat.
type botTasks struct {
	BotTasks
	bot      string
	forOwner bool
}

// tasksListed is how many tasks list_tasks asks for.
const tasksListed = 100

// movesRead is how many of a task's latest moves are read.
const movesRead = 50

// reasonTaskMoved is the platform's code for a move over one that is no
// longer the task's last.
const reasonTaskMoved = "cowork.task_moved"

// taskRefusal is why the platform refused a call on a task, with a
// stale move as tasktool has it.
func taskRefusal(resp *http.Response, body []byte) error {
	var e platformsdk.Error
	if resp.StatusCode == http.StatusConflict && json.Unmarshal(body, &e) == nil &&
		e.Reason != nil && *e.Reason == reasonTaskMoved {
		return errorx.Wrap(tasktool.ErrMoved, "write the task", errorx.KindFailedPrecondition)
	}
	return refusal(resp, body)
}

// orgPerson is a member or a bot of the organization the task is in.
func orgPerson(p platformsdk.CoworkTaskPerson) tasktool.Person {
	return tasktool.Person{ID: p.Id, Name: p.Name, Bot: p.Bot, Standing: tasktool.StandingInOrg}
}

func orgOptional(p *platformsdk.CoworkTaskPerson) *tasktool.Person {
	if p == nil {
		return nil
	}
	out := orgPerson(*p)
	return &out
}

// text is what an optional field holds, empty where absent.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func orgMove(m platformsdk.CoworkTaskMove) tasktool.Move {
	return tasktool.Move{
		ID: m.Id, Move: string(m.Move), By: orgPerson(m.By), At: m.At, Status: string(m.Status),
		To: orgOptional(m.To), Note: text(m.Note), Question: text(m.Question),
	}
}

func orgTask(t platformsdk.CoworkTask) tasktool.Task {
	out := tasktool.Task{
		ID: t.Page, Title: t.Title, Status: string(t.Status), Stage: string(t.Stage),
		Assignee: orgPerson(t.Assignee), RequestedBy: orgPerson(t.RequestedBy),
		Accountable: orgOptional(t.Accountable), Next: orgOptional(t.Next),
		Last: orgMove(t.Last), OpenQuestions: t.Questions,
	}
	if t.Due != nil {
		out.Due = t.Due.Start
	}
	for _, m := range t.Moves {
		out.Moves = append(out.Moves, string(m))
	}
	return out
}

func orgQuestion(q platformsdk.CoworkQuestion) tasktool.Question {
	out := tasktool.Question{
		ID: q.Id, Text: q.Text, By: orgPerson(q.By), At: q.At, Yours: q.Yours, Withdrawn: q.WithdrawnAt != nil,
	}
	for _, b := range q.Buttons {
		out.Buttons = append(out.Buttons, tasktool.Button{Label: b.Label, Kind: string(b.Kind), Note: text(b.Note)})
	}
	if a := q.Answer; a != nil {
		out.Answer = &tasktool.Answer{Button: a.Button, Label: text(a.Label), Words: text(a.Words), By: orgPerson(a.By), At: a.At}
	}
	return out
}

// orgAsk is a question as the platform takes it.
func orgAsk(a *tasktool.Ask) *platformsdk.CoworkQuestionDraft {
	if a == nil {
		return nil
	}
	buttons := make([]platformsdk.CoworkButton, 0, len(a.Buttons))
	for _, b := range a.Buttons {
		buttons = append(buttons, platformsdk.CoworkButton{
			Label: b.Label, Kind: platformsdk.CoworkButtonKind(b.Kind), Note: optional(b.Note),
		})
	}
	return &platformsdk.CoworkQuestionDraft{Text: a.Text, Buttons: &buttons}
}

// optional is s as an optional field, absent where empty.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func taskQuestions(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string) ([]tasktool.Question, error) {
	resp, err := api.ListCoworkQuestionsWithResponse(ctx, org, id)
	if err != nil {
		return nil, errorx.Wrap(err, "read the page's questions", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]tasktool.Question, 0, len(resp.JSON200.Questions))
	for _, q := range resp.JSON200.Questions {
		out = append(out, orgQuestion(q))
	}
	return out, nil
}

func readTask(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string) (tasktool.Task, error) {
	resp, err := api.GetCoworkTaskWithResponse(ctx, org, id)
	if err != nil {
		return tasktool.Task{}, errorx.Wrap(err, "read the task", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return tasktool.Task{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return orgTask(*resp.JSON200), nil
}

// giving answers the scope of a write that gives a task to to: giving
// it to another reaches them as a message does.
func (b botTasks) giving(ctx context.Context, to string) ([]string, error) {
	self, err := b.Self(ctx)
	if err != nil {
		return nil, err
	}
	if to == "" || to == self {
		return []string{actionDocumentWrite}, nil
	}
	return []string{actionDocumentWrite, actionMessageSend}, nil
}

// Self implements tasktool.Tasks.
func (b botTasks) Self(ctx context.Context) (string, error) {
	return BotCowork(b.BotTasks).Self(ctx, b.bot)
}

// List implements tasktool.Tasks.
func (b botTasks) List(ctx context.Context, done bool) (tasktool.List, error) {
	api, a, _, err := BotBoard(b.BotTasks).as(ctx, b.bot, actionDocumentRead)
	if err != nil {
		return tasktool.List{}, err
	}
	size := platformsdk.PageSize(tasksListed)
	params := &platformsdk.ListBotCoworkTasksParams{PageSize: &size}
	if done {
		params.Done = &done
	}
	resp, err := api.ListBotCoworkTasksWithResponse(ctx, a.Organization, a.Slug, params)
	if err != nil {
		return tasktool.List{}, errorx.Wrap(err, "list the bot's tasks", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return tasktool.List{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	out := tasktool.List{More: resp.JSON200.NextPageToken != nil}
	for _, t := range resp.JSON200.Tasks {
		out.Tasks = append(out.Tasks, orgTask(t))
	}
	return out, nil
}

// Read implements tasktool.Tasks. The task is read before what happened
// to it, so a move made between the two leaves the bot an over that is
// refused.
func (b botTasks) Read(ctx context.Context, id string) (tasktool.Page, error) {
	api, a, _, err := BotBoard(b.BotTasks).as(ctx, b.bot, actionDocumentRead)
	if err != nil {
		return tasktool.Page{}, err
	}
	org := a.Organization
	t, err := readTask(ctx, api, org, id)
	if err != nil {
		return tasktool.Page{}, err
	}
	page, err := api.GetCoworkPageWithResponse(ctx, org, id)
	if err != nil {
		return tasktool.Page{}, errorx.Wrap(err, "read the task's page", errorx.KindUnavailable)
	}
	if page.JSON200 == nil {
		return tasktool.Page{}, taskRefusal(page.HTTPResponse, page.Body)
	}
	size := platformsdk.PageSize(movesRead)
	moves, err := api.ListCoworkTaskMovesWithResponse(ctx, org, id, &platformsdk.ListCoworkTaskMovesParams{PageSize: &size})
	if err != nil {
		return tasktool.Page{}, errorx.Wrap(err, "read what happened to the task", errorx.KindUnavailable)
	}
	if moves.JSON200 == nil {
		return tasktool.Page{}, taskRefusal(moves.HTTPResponse, moves.Body)
	}
	questions, err := taskQuestions(ctx, api, org, id)
	if err != nil {
		return tasktool.Page{}, err
	}
	editor := page.JSON200.Editor
	out := tasktool.Page{
		Task: t, Body: text(page.JSON200.Body), Questions: questions,
		Editor: tasktool.Person{ID: editor, Bot: strings.Contains(editor, "/bot/"), Standing: tasktool.StandingInOrg},
	}
	for _, m := range moves.JSON200.Moves {
		out.Moves = append(out.Moves, orgMove(m))
	}
	// The platform answers the latest first.
	slices.Reverse(out.Moves)
	return out, nil
}

// Give implements tasktool.Tasks. The platform keeps no message of a
// PC, so a task given in the owner's chat names no origin.
func (b botTasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	draft := platformsdk.CoworkTaskDraft{
		Title: d.Title, Body: optional(d.Body), Assignee: optional(d.Assignee), Parent: optional(d.Parent), Ask: orgAsk(d.Ask),
	}
	if b.forOwner {
		draft.ForOwner = &b.forOwner
	}
	if d.Due != "" {
		day, err := time.Parse(time.DateOnly, d.Due)
		if err != nil {
			return tasktool.Task{}, errorx.New(errorx.KindInvalidArgument, "due is a day, as 2026-01-31")
		}
		draft.Due = &openapi_types.Date{Time: day}
	}
	scope, err := b.giving(ctx, d.Assignee)
	if err != nil {
		return tasktool.Task{}, err
	}
	api, a, _, err := BotBoard(b.BotTasks).as(ctx, b.bot, scope...)
	if err != nil {
		return tasktool.Task{}, err
	}
	resp, err := api.CreateCoworkTaskWithResponse(ctx, a.Organization, draft)
	if err != nil {
		return tasktool.Task{}, errorx.Wrap(err, "give the task", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return tasktool.Task{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return orgTask(*resp.JSON201), nil
}

// Move implements tasktool.Tasks.
func (b botTasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	scope := []string{actionDocumentWrite}
	if d.Move == tasktool.MoveAssign {
		giving, err := b.giving(ctx, d.To)
		if err != nil {
			return tasktool.Task{}, err
		}
		scope = giving
	}
	api, a, _, err := BotBoard(b.BotTasks).as(ctx, b.bot, scope...)
	if err != nil {
		return tasktool.Task{}, err
	}
	resp, err := api.MoveCoworkTaskWithResponse(ctx, a.Organization, id, platformsdk.CoworkTaskMoveDraft{
		Move: platformsdk.CoworkTaskMoveKind(d.Move), Over: d.Over, To: optional(d.To), Note: optional(d.Note), Ask: orgAsk(d.Ask),
	})
	if err != nil {
		return tasktool.Task{}, errorx.Wrap(err, "move the task", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return tasktool.Task{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return orgTask(*resp.JSON200), nil
}

// Answer implements tasktool.Tasks. The platform's route takes no move
// to answer over, so the task is read first and an answer to one that
// moved is not sent.
func (b botTasks) Answer(ctx context.Context, id, question string, d tasktool.AnswerDraft) (tasktool.Task, error) {
	api, a, _, err := BotBoard(b.BotTasks).as(ctx, b.bot, actionDocumentRead)
	if err != nil {
		return tasktool.Task{}, err
	}
	org := a.Organization
	t, err := readTask(ctx, api, org, id)
	if err != nil {
		return tasktool.Task{}, err
	}
	if t.Last.ID != d.Over {
		return tasktool.Task{}, errorx.Wrap(tasktool.ErrMoved, "answer the question", errorx.KindFailedPrecondition)
	}
	resp, err := api.AnswerCoworkQuestionWithResponse(ctx, org, id, question,
		platformsdk.CoworkAnswerDraft{Button: d.Button, Words: optional(d.Words)})
	if err != nil {
		return tasktool.Task{}, errorx.Wrap(err, "answer the question", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return tasktool.Task{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return orgTask(*resp.JSON200), nil
}
