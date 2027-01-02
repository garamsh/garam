package account

import (
	"context"
	"errors"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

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
	return botTasks{BotTasks: b, bot: bot, forOwner: chat != "", said: &said{}}
}

// words are the words of a's organization as its bot is given them.
func (b BotTasks) words(ctx context.Context, a registeredbot.Acting) *taskWords {
	return &taskWords{organization: a.Organization, self: RegisteredBotGRN(a.Organization, a.Slug), members: func() map[string]string {
		return b.Client.memberNames(ctx, a.Organization)
	}}
}

// said keeps whether outside words may be in what the calls answered,
// and whether it named what a link leads to.
type said struct{ outside, titled bool }

// Outside implements bottool.OutsideWords.
func (b botTasks) Outside() bool { return b.said == nil || b.said.outside }

// Titled implements bottool.OutsideWords.
func (b botTasks) Titled() bool { return b.said == nil || b.said.titled }

// answered is t as the bot is given it.
func (b botTasks) answered(ctx context.Context, a registeredbot.Acting, t platformsdk.Task) tasktool.Task {
	w := b.words(ctx, a)
	out := w.task(t)
	b.keep(w)
	return out
}

func (b botTasks) keep(w *taskWords) {
	if b.said != nil {
		b.said.outside, b.said.titled = b.said.outside || w.outside, b.said.titled || w.titled
	}
}

// Questions implements bottool.Tasks.
func (b BotTasks) Questions(ctx context.Context, bot, id string) ([]tasktool.Question, error) {
	api, a, err := b.as(ctx, bot, actionTaskRead)
	if err != nil {
		return nil, err
	}
	return questionsOf(ctx, api, a.Organization, id, b.words(ctx, a))
}

// Found implements bottool.Tasks.
func (b BotTasks) Found(ctx context.Context, bot, id string) (bottool.Found, error) {
	api, a, err := b.as(ctx, bot, actionTaskRead)
	if err != nil {
		return bottool.Found{}, err
	}
	t, err := fetchTask(ctx, api, a.Organization, id)
	if err != nil {
		return bottool.Found{}, err
	}
	return bottool.Found{Seen: seen(t), Over: t.Last.Id, Parties: partiesOf(t)}, nil
}

// partiesOf are the GRNs of whom t names, which hold no words.
func partiesOf(t platformsdk.Task) []string { return bottool.Parties(new(taskWords).task(t)) }

func seen(t platformsdk.Task) document.TaskSeen {
	return document.TaskSeen{Version: t.Version, Title: t.Title, Body: text(t.Text)}
}

// GiveApproved implements bottool.Tasks. The task takes the ID it was
// held under, which garam makes once, so it may be approved again after
// an answer that was lost.
func (b BotTasks) GiveApproved(ctx context.Context, bot, key string, d tasktool.Draft) error {
	id, err := uuid.Parse(key)
	if err != nil {
		return errorx.Wrap(err, "give the held task")
	}
	_, err = botTasks{BotTasks: b, bot: bot, key: id}.Give(ctx, d)
	return resendable(err)
}

// MoveApproved implements bottool.Tasks. A move names the move it is
// made over and no words of its task, so the task is read right before
// it and an edit between the two is not seen.
func (b BotTasks) MoveApproved(
	ctx context.Context, bot, _, id string, was document.TaskSeen, d tasktool.MoveDraft,
) error {
	api, a, err := b.as(ctx, bot, actionTaskRead)
	if err != nil {
		return err
	}
	t, err := fetchTask(ctx, api, a.Organization, id)
	if err != nil {
		return err
	}
	if seen(t) != was {
		return tasktool.ErrMoved
	}
	_, err = b.As(bot, "").Move(ctx, id, d)
	return err
}

// CommentApproved implements bottool.Tasks. The comment takes the ID it
// was held under, as GiveApproved's task does, and the task is not read
// after it: what failed there would not be the comment.
func (b BotTasks) CommentApproved(ctx context.Context, bot, key, id, body string) error {
	comment, err := uuid.Parse(key)
	if err != nil {
		return errorx.Wrap(err, "make the held comment")
	}
	return resendable(botTasks{BotTasks: b, bot: bot, key: comment}.comment(ctx, id, body))
}

// resendable is err of a write that may be sent again under its ID,
// whether or not it was done.
func resendable(err error) error {
	var u unsure
	if errors.As(err, &u) {
		return u.error
	}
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
	return unsureUnlessRefused(resp, taskRefusal(resp, body))
}

// unwrittenTask is unwritten of a task route.
func unwrittenTask(resp *http.Response, body []byte) error {
	return unsureUnlessRefused(resp, taskRouteRefused(resp, body))
}

func unsureUnlessRefused(resp *http.Response, err error) error {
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
	said     *said
	// key is the ID a new task or comment takes, drawn where it is zero.
	key uuid.UUID
}

func (b botTasks) newID() uuid.UUID {
	if b.key != uuid.Nil {
		return b.key
	}
	return uuid.New()
}

// tasksListed is how many tasks list_tasks asks for.
const tasksListed = 100

// recordsRead is how many questions or comments a page of them holds,
// and commentPages how many pages of comments are read.
const (
	recordsRead  = 100
	commentPages = 10
)

// codeTaskMoved is the task routes' refusal of a move made over one
// that is no longer the last.
const codeTaskMoved = "task.moved"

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
	if r.code == moved || r.code == codeTaskMoved {
		return errorx.Wrap(tasktool.ErrMoved, "write the task", errorx.KindFailedPrecondition)
	}
	for _, known := range taskRefusals {
		if code, _, ok := errorx.CodeOf(known); ok && code == r.code {
			said, _ := hubtool.Worded(code)
			return worded{known, said}
		}
	}
	if said, ok := hubtool.Worded(r.code); ok && strings.HasPrefix(r.code, "task.") {
		return worded{r, said}
	}
	if known := errandRefusals[r.code]; known != nil {
		return known
	}
	return errorx.New(r.Kind(), hubtool.Quoted("the organization's Cowork", r.status, r.detail))
}

// taskRefusal is why the platform refused a call on a task.
func taskRefusal(resp *http.Response, body []byte) error { return taskRefused(refusal(resp, body)) }

// taskRouteRefused is why garam refused a call on a task route, where
// one it has no words for is told as garam's own.
func taskRouteRefused(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	told := taskRefused(err)
	var r refused
	if !errors.As(err, &r) || errors.Is(told, tasktool.ErrMoved) || errandRefusals[r.code] != nil {
		return told
	}
	if _, ok := hubtool.Worded(r.code); ok {
		return told
	}
	return errorx.New(r.Kind(), hubtool.Quoted("garam", r.status, r.detail))
}

// as is BotBoard.as, a refused token told as any refusal of a task is.
func (b BotTasks) as(ctx context.Context, bot string, scope ...string) (*platformsdk.ClientWithResponses, registeredbot.Acting, error) {
	api, a, _, err := BotBoard(b).as(ctx, bot, scope...)
	return api, a, taskRefused(err)
}

// taskAskOf is a question as the task routes take it.
func taskAskOf(a *tasktool.Ask) *platformsdk.TaskQuestionDraft {
	if a == nil {
		return nil
	}
	buttons := make([]platformsdk.TaskButton, 0, len(a.Buttons))
	for _, b := range a.Buttons {
		buttons = append(buttons, platformsdk.TaskButton{
			Label: b.Label, Kind: platformsdk.TaskButtonKind(b.Kind), Note: optional(b.Note),
		})
	}
	return &platformsdk.TaskQuestionDraft{Text: a.Text, Buttons: &buttons}
}

func questionsOf(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string, w *taskWords) ([]tasktool.Question, error) {
	size := platformsdk.PageSize(recordsRead)
	params := &platformsdk.ListTaskQuestionsParams{PageSize: &size}
	var out []tasktool.Question
	for {
		resp, err := api.ListTaskQuestionsWithResponse(ctx, org, id, params)
		if err != nil {
			return nil, errorx.Wrap(err, "read the task's questions", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, taskRouteRefused(resp.HTTPResponse, resp.Body)
		}
		for _, q := range resp.JSON200.Questions {
			out = append(out, w.question(q))
		}
		// Every page is read: the open question is often the latest.
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

func fetchTask(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string) (platformsdk.Task, error) {
	resp, err := api.GetTaskWithResponse(ctx, org, id)
	if err != nil {
		return platformsdk.Task{}, errorx.Wrap(err, "read the task", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return platformsdk.Task{}, taskRouteRefused(resp.HTTPResponse, resp.Body)
	}
	return *resp.JSON200, nil
}

// reaching answers the scope of a write that reaches to beside base: a
// task given to another, or a question or a mention to someone the task
// does not name, reaches them as a message does.
func (b botTasks) reaching(ctx context.Context, base string, to ...string) ([]string, error) {
	self, err := b.Self(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(to, func(one string) bool { return one != "" && one != self }) {
		return []string{base}, nil
	}
	return []string{base, actionMessageSend}, nil
}

// Self implements tasktool.Tasks.
func (b botTasks) Self(ctx context.Context) (string, error) {
	return BotCowork(b.BotTasks).Self(ctx, b.bot)
}

// List implements tasktool.Tasks.
func (b botTasks) List(ctx context.Context, done bool) (tasktool.List, error) {
	api, a, err := b.as(ctx, b.bot, actionTaskRead)
	if err != nil {
		return tasktool.List{}, err
	}
	size := platformsdk.PageSize(tasksListed)
	params := &platformsdk.ListBotTasksParams{PageSize: &size}
	if done {
		params.Done = &done
	}
	resp, err := api.ListBotTasksWithResponse(ctx, a.Organization, a.Slug, params)
	if err != nil {
		return tasktool.List{}, errorx.Wrap(err, "list the bot's tasks", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return tasktool.List{}, taskRouteRefused(resp.HTTPResponse, resp.Body)
	}
	w := b.words(ctx, a)
	out := tasktool.List{More: resp.JSON200.NextPageToken != nil}
	for _, t := range resp.JSON200.Tasks {
		out.Tasks = append(out.Tasks, w.task(t))
	}
	b.keep(w)
	return out, nil
}

// Read implements tasktool.Tasks. The task is read before what happened
// to it, so a move made between the two leaves the bot an over that is
// refused.
func (b botTasks) Read(ctx context.Context, id string) (tasktool.Detail, error) {
	api, a, err := b.as(ctx, b.bot, actionTaskRead)
	if err != nil {
		return tasktool.Detail{}, err
	}
	org := a.Organization
	t, err := fetchTask(ctx, api, org, id)
	if err != nil {
		return tasktool.Detail{}, err
	}
	w := b.words(ctx, a)
	out, err := taskDetail(ctx, api, org, t, w)
	if err != nil {
		return tasktool.Detail{}, err
	}
	out.Links = b.previews(ctx, t.Links, w)
	b.keep(w)
	return out, nil
}

// taskDetail is t with its latest moves, its questions and comments, and
// without what its links lead to.
func taskDetail(
	ctx context.Context, api *platformsdk.ClientWithResponses, org string, t platformsdk.Task, w *taskWords,
) (tasktool.Detail, error) {
	size := platformsdk.PageSize(movesRead)
	moves, err := api.ListTaskMovesWithResponse(ctx, org, t.Id, &platformsdk.ListTaskMovesParams{PageSize: &size})
	if err != nil {
		return tasktool.Detail{}, errorx.Wrap(err, "read what happened to the task", errorx.KindUnavailable)
	}
	if moves.JSON200 == nil {
		return tasktool.Detail{}, taskRouteRefused(moves.HTTPResponse, moves.Body)
	}
	out := tasktool.Detail{
		Task: w.task(t), Text: text(t.Text), Unreadable: t.Unreadable != nil && *t.Unreadable,
		Moves: w.moves(t, moves.JSON200.Moves), More: moves.JSON200.NextPageToken != nil,
	}
	if out.Questions, err = questionsOf(ctx, api, org, t.Id, w); err != nil {
		return tasktool.Detail{}, err
	}
	if out.Comments, out.MoreComments, err = commentsOf(ctx, api, org, t.Id, w); err != nil {
		return tasktool.Detail{}, err
	}
	return out, nil
}

// commentsOf reads the task's comments, the first first, and says
// whether it left later ones unread.
func commentsOf(
	ctx context.Context, api *platformsdk.ClientWithResponses, org, id string, w *taskWords,
) ([]tasktool.Comment, bool, error) {
	var out []tasktool.Comment
	size := platformsdk.PageSize(recordsRead)
	params := &platformsdk.ListTaskCommentsParams{PageSize: &size}
	for range commentPages {
		resp, err := api.ListTaskCommentsWithResponse(ctx, org, id, params)
		if err != nil {
			return nil, false, errorx.Wrap(err, "read the task's comments", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, false, taskRouteRefused(resp.HTTPResponse, resp.Body)
		}
		for _, c := range resp.JSON200.Comments {
			out = append(out, w.comment(c))
		}
		if resp.JSON200.NextPageToken == nil {
			return out, false, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	return out, true, nil
}

// previews is what links lead to as the bot may read it. A page's title
// is answered to a token that reads pages too; where the previews cannot
// be had the links are answered as unavailable, as a task reads without
// them.
func (b botTasks) previews(ctx context.Context, links []string, w *taskWords) []tasktool.Link {
	if len(links) == 0 {
		return nil
	}
	api, a, err := b.as(ctx, b.bot, actionTaskRead, actionDocumentRead)
	var resp *platformsdk.PreviewLinksResponse
	if err == nil {
		resp, err = api.PreviewLinksWithResponse(ctx, a.Organization, platformsdk.LinkPreviewRequest{Links: links})
	}
	if err != nil || resp.JSON200 == nil {
		return unavailable(links)
	}
	return w.links(resp.JSON200.Previews)
}

// unavailable is links that have no preview.
func unavailable(links []string) []tasktool.Link {
	var out []tasktool.Link
	for _, l := range links {
		out = append(out, tasktool.Link{ID: l, State: "unavailable"})
	}
	return out
}

// pageGRNs are the pages ids as a task of org links them. One held by an
// earlier build as a GRN stays as it is.
func pageGRNs(org string, ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		if !strings.HasPrefix(id, "grn:") {
			id = "grn:" + org + "/iam/document/" + id
		}
		out[i] = id
	}
	return out
}

// Give implements tasktool.Tasks. The platform keeps no message of a
// PC, so a task given in the owner's chat names no origin.
func (b botTasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	draft := platformsdk.TaskDraft{
		Id: b.newID(), Title: d.Title, Text: optional(d.Text), Assignee: optional(d.Assignee),
		Due: optional(d.Due), Ask: taskAskOf(d.Ask),
	}
	if b.forOwner {
		draft.ForOwner = &b.forOwner
	}
	if d.Due != "" {
		if _, err := time.Parse(time.DateOnly, d.Due); err != nil {
			return tasktool.Task{}, errorx.New(errorx.KindInvalidArgument, "due is a day, as 2026-01-31")
		}
	}
	if len(d.Helpers) > 0 {
		draft.Helpers = &d.Helpers
	}
	scope, err := b.reaching(ctx, actionTaskWrite, append([]string{d.Assignee}, d.Helpers...)...)
	if err != nil {
		return tasktool.Task{}, err
	}
	api, a, err := b.as(ctx, b.bot, scope...)
	if err != nil {
		return tasktool.Task{}, err
	}
	if len(d.Links) > 0 {
		links := pageGRNs(a.Organization, d.Links)
		draft.Links = &links
	}
	resp, err := api.CreateTaskWithResponse(ctx, a.Organization, draft)
	if err != nil {
		return tasktool.Task{}, lost(errorx.Wrap(err, "give the task", errorx.KindUnavailable))
	}
	if resp.JSON201 == nil {
		return tasktool.Task{}, unwrittenTask(resp.HTTPResponse, resp.Body)
	}
	return b.answered(ctx, a, *resp.JSON201), nil
}

// asking answers the scope of a question to d.To, whom the task is read
// for: one it names already is asked with the write alone.
func (b botTasks) asking(ctx context.Context, id string, d tasktool.MoveDraft) ([]string, error) {
	api, a, err := b.as(ctx, b.bot, actionTaskRead)
	if err != nil {
		return nil, err
	}
	t, err := fetchTask(ctx, api, a.Organization, id)
	if err != nil {
		return nil, err
	}
	if t.Last.Id != d.Over {
		return nil, errorx.Wrap(tasktool.ErrMoved, "ask about the task", errorx.KindFailedPrecondition)
	}
	if slices.Contains(partiesOf(t), d.To) {
		return []string{actionTaskWrite}, nil
	}
	return b.reaching(ctx, actionTaskWrite, d.To)
}

// Move implements tasktool.Tasks.
func (b botTasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	scope := []string{actionTaskWrite}
	var err error
	switch {
	case d.Move == tasktool.MoveAssign:
		scope, err = b.reaching(ctx, actionTaskWrite, d.To)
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
	w := b.words(ctx, a)
	moved, err := routeMove(ctx, api, a.Organization, id, d, w)
	b.keep(w)
	return moved, err
}

// routeMove makes the move d on a task by the task routes.
func routeMove(
	ctx context.Context, api *platformsdk.ClientWithResponses, org, id string, d tasktool.MoveDraft, w *taskWords,
) (tasktool.Task, error) {
	resp, err := api.MoveTaskWithResponse(ctx, org, id, platformsdk.TaskMoveDraft{
		Move: platformsdk.TaskMoveKind(d.Move), Over: d.Over, To: optional(d.To), Note: optional(d.Note),
		Ask: taskAskOf(d.Ask),
	})
	if err != nil {
		return tasktool.Task{}, lost(errorx.Wrap(err, "move the task", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		return tasktool.Task{}, unwrittenTask(resp.HTTPResponse, resp.Body)
	}
	return w.task(*resp.JSON200), nil
}

// Answer implements tasktool.Tasks. The platform's route takes no move
// to answer over, so the task is read first and an answer to one that
// moved is not sent.
func (b botTasks) Answer(ctx context.Context, id, question string, d tasktool.AnswerDraft) (tasktool.Task, error) {
	api, a, err := b.as(ctx, b.bot, actionTaskRead)
	if err != nil {
		return tasktool.Task{}, err
	}
	org := a.Organization
	t, err := fetchTask(ctx, api, org, id)
	if err != nil {
		return tasktool.Task{}, err
	}
	if t.Last.Id != d.Over {
		return tasktool.Task{}, errorx.Wrap(tasktool.ErrMoved, "answer the question", errorx.KindFailedPrecondition)
	}
	resp, err := api.AnswerTaskQuestionWithResponse(ctx, org, id, question,
		platformsdk.TaskAnswerDraft{Button: d.Button, Words: optional(d.Words)})
	if err != nil {
		return tasktool.Task{}, lost(errorx.Wrap(err, "answer the question", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		return tasktool.Task{}, unwrittenTask(resp.HTTPResponse, resp.Body)
	}
	return b.answered(ctx, a, *resp.JSON200), nil
}

// SetHelpers implements tasktool.Tasks. The platform's route takes the
// version read and no move, so the task is read first and helpers of one
// that moved are not sent. Naming someone the task does not name reaches
// them.
func (b botTasks) SetHelpers(ctx context.Context, id, over string, helpers []string) (tasktool.Task, error) {
	api, a, err := b.as(ctx, b.bot, actionTaskRead)
	if err != nil {
		return tasktool.Task{}, err
	}
	t, err := fetchTask(ctx, api, a.Organization, id)
	if err != nil {
		return tasktool.Task{}, err
	}
	if t.Last.Id != over {
		return tasktool.Task{}, errorx.Wrap(tasktool.ErrMoved, "set who helps", errorx.KindFailedPrecondition)
	}
	scope, err := b.reaching(ctx, actionTaskWrite, unnamed(partiesOf(t), helpers)...)
	if err != nil {
		return tasktool.Task{}, err
	}
	api, a, err = b.as(ctx, b.bot, scope...)
	if err != nil {
		return tasktool.Task{}, err
	}
	resp, err := api.SetTaskHelpersWithResponse(ctx, a.Organization, id,
		platformsdk.TaskHelpers{Helpers: append([]string{}, helpers...), Version: t.Version})
	if err != nil {
		return tasktool.Task{}, lost(errorx.Wrap(err, "set who helps", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		return tasktool.Task{}, unwrittenTask(resp.HTTPResponse, resp.Body)
	}
	return b.answered(ctx, a, *resp.JSON200), nil
}

// unnamed are those of who that named does not hold.
func unnamed(named, who []string) []string {
	return slices.DeleteFunc(slices.Clone(who), func(one string) bool { return slices.Contains(named, one) })
}

// mentionRefs finds whom a comment's Markdown mentions, as garam's
// lib/task writes one.
var mentionRefs = regexp.MustCompile(`\]\(person:([^)\s]+)\)`)

// Comment implements tasktool.Tasks. A mention of someone the task does
// not name reaches them, so the task is read for a comment that
// mentions anybody.
func (b botTasks) Comment(ctx context.Context, id, body string) (tasktool.Task, error) {
	if err := b.comment(ctx, id, body); err != nil {
		return tasktool.Task{}, err
	}
	var t platformsdk.Task
	api, a, err := b.as(ctx, b.bot, actionTaskRead)
	if err == nil {
		t, err = fetchTask(ctx, api, a.Organization, id)
	}
	if err != nil {
		return tasktool.Task{}, errorx.Wrap(err, "the comment was kept, but the task could not be read after it", errorx.KindUnavailable)
	}
	return b.answered(ctx, a, t), nil
}

// comment writes the comment.
func (b botTasks) comment(ctx context.Context, id, body string) error {
	scope := []string{actionTaskRead}
	if found := mentionRefs.FindAllStringSubmatch(body, -1); len(found) > 0 {
		api, a, err := b.as(ctx, b.bot, actionTaskRead)
		if err != nil {
			return err
		}
		t, err := fetchTask(ctx, api, a.Organization, id)
		if err != nil {
			return err
		}
		named := partiesOf(t)
		var others []string
		for _, one := range found {
			if !slices.Contains(named, one[1]) {
				others = append(others, one[1])
			}
		}
		if scope, err = b.reaching(ctx, actionTaskRead, others...); err != nil {
			return err
		}
	}
	api, a, err := b.as(ctx, b.bot, scope...)
	if err != nil {
		return err
	}
	resp, err := api.CommentTaskWithResponse(ctx, a.Organization, id,
		platformsdk.TaskCommentDraft{Id: b.newID(), Body: body})
	if err != nil {
		return lost(errorx.Wrap(err, "comment on the task", errorx.KindUnavailable))
	}
	if resp.JSON201 == nil {
		return unwrittenTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}
