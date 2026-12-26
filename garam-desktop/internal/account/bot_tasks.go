package account

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/cowork"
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
	api, a, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	return taskQuestions(ctx, api, a.Organization, id)
}

// Found implements bottool.Tasks.
func (b BotTasks) Found(ctx context.Context, bot, id string) (bottool.Found, error) {
	api, a, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return bottool.Found{}, err
	}
	org := a.Organization
	page, err := api.GetCoworkPageWithResponse(ctx, org, id)
	if err != nil {
		return bottool.Found{}, errorx.Wrap(err, "read the task's page", errorx.KindUnavailable)
	}
	if page.JSON200 == nil {
		return bottool.Found{}, taskRefusal(page.HTTPResponse, page.Body)
	}
	out := bottool.Found{Seen: seen(*page.JSON200)}
	t, err := readTask(ctx, api, org, id)
	if errors.Is(err, cowork.ErrTask) {
		// The page is no task now, and a move that made it none is its last.
		moves, err := taskMoves(ctx, api, org, id, 1)
		if err != nil {
			return bottool.Found{}, err
		}
		if len(moves.Moves) > 0 {
			out.Over = moves.Moves[0].Id
		}
		return out, nil
	}
	if err != nil {
		return bottool.Found{}, err
	}
	out.Over, out.Parties = t.Last.ID, bottool.Parties(t)
	return out, nil
}

func seen(p platformsdk.CoworkPage) document.TaskSeen {
	return document.TaskSeen{Version: p.Version, Title: p.Title, Body: text(p.Body)}
}

// GiveApproved implements bottool.Tasks. The platform keeps no key, so
// one whose answer was lost is bottool.ErrUnsure.
func (b BotTasks) GiveApproved(ctx context.Context, bot, _ string, d tasktool.Draft) error {
	_, err := b.As(bot, "").Give(ctx, d)
	return err
}

// MoveApproved implements bottool.Tasks. A move carries no version of
// its page to the platform, so the page is read right before it and an
// edit of its body between the two is not seen. The task itself is
// moved only over the move d names.
func (b BotTasks) MoveApproved(
	ctx context.Context, bot, _, id string, was document.TaskSeen, d tasktool.MoveDraft,
) error {
	api, a, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return err
	}
	page, err := api.GetCoworkPageWithResponse(ctx, a.Organization, id)
	switch {
	case err != nil:
		return errorx.Wrap(err, "read the task's page", errorx.KindUnavailable)
	case page.JSON200 == nil:
		return taskRefusal(page.HTTPResponse, page.Body)
	case page.JSON200.TrashedAt != nil:
		return document.ErrTrashed
	case seen(*page.JSON200) != was:
		return tasktool.ErrMoved
	}
	_, err = b.As(bot, "").Move(ctx, id, d)
	return err
}

// unsure is err of a write that was sent and may have been done, which
// reads as err does and is bottool.ErrUnsure.
type unsure struct{ error }

func (u unsure) Unwrap() error { return u.error }

func (u unsure) Is(target error) bool { return target == bottool.ErrUnsure }

// lost is err, of a write the platform gave no answer to. One whose
// connection was never made reached nobody.
func lost(err error) error {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return err
	}
	return unsure{err}
}

// unwritten is why the platform's answer to a write says nothing was
// written: a refusal. Any other answer leaves it open.
func unwritten(resp *http.Response, body []byte) error {
	err := taskRefusal(resp, body)
	if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError {
		return err
	}
	return unsure{err}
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

// taskRefusals are the refusals of a task, a node or a comment the
// platform answers with a code of theirs, whose own words a bot is told
// in place of the platform's.
var taskRefusals = []error{
	cowork.ErrTask, cowork.ErrTaskMove, cowork.ErrTaskParty, cowork.ErrTaskTo, cowork.ErrTaskNote, cowork.ErrOrigin,
	cowork.ErrQuestion, cowork.ErrAnswer, cowork.ErrTitle, cowork.ErrPageKind,
	document.ErrServerProperty, document.ErrAnswered, document.ErrQuestionWithdrawn, document.ErrTrashed,
	cowork.ErrComment, cowork.ErrPlace, cowork.ErrPlaceRepeated, document.ErrPlaceGone, document.ErrUnknownComment,
	document.ErrThreadResolved, document.ErrThread, document.ErrThreads,
	document.ErrUnknownNode, document.ErrUnknownPath, document.ErrTaken, document.ErrNotDrawer, document.ErrPath, document.ErrNodeBody,
}

// worded is a refusal in the words every place tells a bot.
type worded struct {
	error
	said string
}

func (w worded) Error() string { return w.said }

func (w worded) Unwrap() error { return w.error }

// taskRefused is err as a bot is told it: a stale move as tasktool has
// it, a refusal whose code is known in this app's words, and any other
// by its status, with the platform's words on one quoted line as
// material. An error that is no refusal of the platform's stays as it
// is.
func taskRefused(err error) error {
	var r refused
	if !errors.As(err, &r) {
		return err
	}
	moved, _, _ := errorx.CodeOf(document.ErrTaskMoved)
	if r.code == moved {
		return errorx.Wrap(tasktool.ErrMoved, "write the task", errorx.KindFailedPrecondition)
	}
	for _, known := range taskRefusals {
		if code, _, ok := errorx.CodeOf(known); ok && code == r.code {
			said, _ := hubtool.Worded(code)
			return worded{known, said}
		}
	}
	if known := errandRefusals[r.code]; known != nil {
		return known
	}
	return errorx.New(r.Kind(), hubtool.Quoted("the organization's Cowork", r.status, r.detail))
}

// taskRefusal is why the platform refused a call on a task.
func taskRefusal(resp *http.Response, body []byte) error { return taskRefused(refusal(resp, body)) }

// as is BotBoard.as, a refused token told as any refusal of a task is.
func (b BotTasks) as(ctx context.Context, bot string, scope ...string) (*platformsdk.ClientWithResponses, registeredbot.Acting, error) {
	api, a, _, err := BotBoard(b).as(ctx, bot, scope...)
	return api, a, taskRefused(err)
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

// taskMoves reads the latest moves of a task, size of them, the latest
// first.
func taskMoves(
	ctx context.Context, api *platformsdk.ClientWithResponses, org, id string, size platformsdk.PageSize,
) (platformsdk.CoworkTaskMoveList, error) {
	resp, err := api.ListCoworkTaskMovesWithResponse(ctx, org, id, &platformsdk.ListCoworkTaskMovesParams{PageSize: &size})
	if err != nil {
		return platformsdk.CoworkTaskMoveList{}, errorx.Wrap(err, "read what happened to the task", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return platformsdk.CoworkTaskMoveList{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return *resp.JSON200, nil
}

func readTask(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string) (tasktool.Task, error) {
	t, err := getTask(ctx, api, org, id)
	if err != nil {
		return tasktool.Task{}, err
	}
	return orgTask(t), nil
}

func getTask(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string) (platformsdk.CoworkTask, error) {
	resp, err := api.GetCoworkTaskWithResponse(ctx, org, id)
	if err != nil {
		return platformsdk.CoworkTask{}, errorx.Wrap(err, "read the task", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return platformsdk.CoworkTask{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return *resp.JSON200, nil
}

// giving answers the scope of a write that reaches to: a task given to
// another, or a question to someone the task does not name, reaches them
// as a message does.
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
	api, a, err := b.as(ctx, b.bot, actionDocumentRead)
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

// Read implements tasktool.Tasks.
func (b botTasks) Read(ctx context.Context, id string) (tasktool.Page, error) {
	api, a, err := b.as(ctx, b.bot, actionDocumentRead)
	if err != nil {
		return tasktool.Page{}, err
	}
	p, _, err := taskPage(ctx, api, a.Organization, id)
	return p, err
}

// taskPage reads the task id with its page and what happened to it. The
// task is read before what happened to it, so a move made between the
// two leaves the bot an over that is refused.
func taskPage(
	ctx context.Context, api *platformsdk.ClientWithResponses, org, id string,
) (tasktool.Page, platformsdk.CoworkTask, error) {
	t, err := getTask(ctx, api, org, id)
	if err != nil {
		return tasktool.Page{}, t, err
	}
	page, err := api.GetCoworkPageWithResponse(ctx, org, id)
	if err != nil {
		return tasktool.Page{}, t, errorx.Wrap(err, "read the task's page", errorx.KindUnavailable)
	}
	if page.JSON200 == nil {
		return tasktool.Page{}, t, taskRefusal(page.HTTPResponse, page.Body)
	}
	moves, err := taskMoves(ctx, api, org, id, movesRead)
	if err != nil {
		return tasktool.Page{}, t, err
	}
	questions, err := taskQuestions(ctx, api, org, id)
	if err != nil {
		return tasktool.Page{}, t, err
	}
	editor := page.JSON200.Editor
	out := tasktool.Page{
		Task: orgTask(t), Body: text(page.JSON200.Body), Questions: questions, More: moves.NextPageToken != nil,
		Editor: tasktool.Person{ID: editor, Bot: strings.Contains(editor, "/bot/"), Standing: tasktool.StandingInOrg},
	}
	for _, m := range moves.Moves {
		out.Moves = append(out.Moves, orgMove(m))
	}
	// The platform answers the latest first.
	slices.Reverse(out.Moves)
	return out, t, nil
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
	api, a, err := b.as(ctx, b.bot, scope...)
	if err != nil {
		return tasktool.Task{}, err
	}
	resp, err := api.CreateCoworkTaskWithResponse(ctx, a.Organization, draft)
	if err != nil {
		return tasktool.Task{}, lost(errorx.Wrap(err, "give the task", errorx.KindUnavailable))
	}
	if resp.JSON201 == nil {
		return tasktool.Task{}, unwritten(resp.HTTPResponse, resp.Body)
	}
	return orgTask(*resp.JSON201), nil
}

// asking answers the scope of a question to d.To, whom the task is read
// for: one it names already is asked with the write alone.
func (b botTasks) asking(ctx context.Context, id string, d tasktool.MoveDraft) ([]string, error) {
	api, a, err := b.as(ctx, b.bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	t, err := readTask(ctx, api, a.Organization, id)
	if err != nil {
		return nil, err
	}
	if t.Last.ID != d.Over {
		return nil, errorx.Wrap(tasktool.ErrMoved, "ask about the task", errorx.KindFailedPrecondition)
	}
	if slices.Contains(bottool.Parties(t), d.To) {
		return []string{actionDocumentWrite}, nil
	}
	return b.giving(ctx, d.To)
}

// Move implements tasktool.Tasks.
func (b botTasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	scope := []string{actionDocumentWrite}
	var err error
	switch {
	case d.Move == tasktool.MoveAssign:
		scope, err = b.giving(ctx, d.To)
	case d.Move == tasktool.MoveAsk && d.To != "":
		scope, err = b.asking(ctx, id, d)
	}
	if err != nil {
		return tasktool.Task{}, err
	}
	api, a, err := b.as(ctx, b.bot, scope...)
	if err != nil {
		return tasktool.Task{}, err
	}
	return moveTask(ctx, api, a.Organization, id, d)
}

func moveTask(
	ctx context.Context, api *platformsdk.ClientWithResponses, org, id string, d tasktool.MoveDraft,
) (tasktool.Task, error) {
	resp, err := api.MoveCoworkTaskWithResponse(ctx, org, id, platformsdk.CoworkTaskMoveDraft{
		Move: platformsdk.CoworkTaskMoveKind(d.Move), Over: d.Over, To: optional(d.To), Note: optional(d.Note), Ask: orgAsk(d.Ask),
	})
	if err != nil {
		return tasktool.Task{}, lost(errorx.Wrap(err, "move the task", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		return tasktool.Task{}, unwritten(resp.HTTPResponse, resp.Body)
	}
	return orgTask(*resp.JSON200), nil
}

// Answer implements tasktool.Tasks. The platform's route takes no move
// to answer over, so the task is read first and an answer to one that
// moved is not sent.
func (b botTasks) Answer(ctx context.Context, id, question string, d tasktool.AnswerDraft) (tasktool.Task, error) {
	api, a, err := b.as(ctx, b.bot, actionDocumentRead)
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
