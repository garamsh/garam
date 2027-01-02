package account

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// Errands is the errand.Garam over the client: as the signed-in person,
// and in a run as the bot with that run's own token, never the bot's
// others (garam-server ADR-0395).
type Errands struct{ bots RegisteredBots }

var _ errand.Garam = Errands{}

// Errands is the errands of the person's bots on this PC.
func (p RegisteredBots) Errands() Errands { return Errands{bots: p} }

// errandRefusals are what garam's codes of an errand mean for a run.
var errandRefusals = map[string]error{
	"cowork.errand_over":      errand.ErrOver,
	"cowork.errand_state":     errand.ErrOver,
	"cowork.errand_off":       errand.ErrOver,
	"cowork.errand_forbidden": errand.ErrOver,
	"cowork.errand_bot_off":   errand.ErrOver,
	"bot.other_pc":            errand.ErrOver,
	"cowork.errand_readers":   errand.ErrAsked,
}

func errandRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var r refused
	if errors.As(err, &r) {
		if known := errandRefusals[r.code]; known != nil {
			return known
		}
		switch {
		case r.code == codeUnsupported:
			return errand.ErrUnserved
		case r.status == http.StatusNotFound:
			return errand.ErrUnknown
		}
	}
	return err
}

func errandID(id string) (uuid.UUID, error) {
	out, err := uuid.Parse(id)
	if err != nil {
		return out, errorx.Wrap(err, "read the errand's id", errorx.KindInvalidArgument)
	}
	return out, nil
}

// List implements errand.Garam.
func (e Errands) List(ctx context.Context) ([]errand.Errand, error) {
	api, err := e.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMyErrandsWithResponse(ctx, &platformsdk.ListMyErrandsParams{Pc: e.bots.PC})
	if err != nil {
		return nil, errorx.Wrap(err, "list the errands", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, errandRefusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]errand.Errand, 0, len(resp.JSON200.Errands))
	for _, one := range resp.JSON200.Errands {
		out = append(out, errand.Errand{
			ID: one.Id, Org: one.Org, Page: one.Page, Bot: one.Bot, Run: one.Run, State: errand.State(one.State),
			// garam names the task of a task's errand alone.
			OfTask: text(one.Task) != "",
		})
	}
	return out, nil
}

// ClosedAt implements errand.Garam.
func (e Errands) ClosedAt(ctx context.Context, id string) (time.Time, error) {
	parsed, err := errandID(id)
	if err != nil {
		return time.Time{}, err
	}
	api, err := e.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return time.Time{}, err
	}
	resp, err := api.GetMyErrandWithResponse(ctx, parsed)
	if err != nil {
		return time.Time{}, errorx.Wrap(err, "read the errand", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return time.Time{}, errandRefusal(resp.HTTPResponse, resp.Body)
	}
	if resp.JSON200.Closed == nil {
		return time.Time{}, nil
	}
	return resp.JSON200.Closed.At, nil
}

// Take implements errand.Garam. The run's key is made here and lives in
// what Take answers alone, so a run whose answer is lost is nobody's.
func (e Errands) Take(ctx context.Context, one errand.Errand, clean bool) (errand.Taken, error) {
	id, err := errandID(one.ID)
	if err != nil {
		return errand.Taken{}, err
	}
	key, err := session.NewRunKey()
	if err != nil {
		return errand.Taken{}, err
	}
	thumbprint, err := key.Thumbprint()
	if err != nil {
		return errand.Taken{}, err
	}
	api, err := e.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return errand.Taken{}, err
	}
	take := platformsdk.ErrandTake{Key: thumbprint, Pc: e.bots.PC}
	if clean {
		take.Outside = new(bool)
	}
	resp, err := api.TakeMyErrandWithResponse(ctx, id, take)
	if err != nil {
		return errand.Taken{}, errorx.Wrap(err, "take the errand", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return errand.Taken{}, errandRefusal(resp.HTTPResponse, resp.Body)
	}
	return errand.Taken{
		Run: resp.JSON200.Run, Conversation: resp.JSON200.Conversation, Fresh: resp.JSON200.Fresh,
		Cowork: errandRun{client: e.bots.Client, key: key, id: id, errand: one},
	}, nil
}

// End implements errand.Garam.
func (e Errands) End(ctx context.Context, id string, run int, why errand.Why) error {
	parsed, err := errandID(id)
	if err != nil {
		return err
	}
	api, err := e.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.EndMyErrandRunWithResponse(ctx, parsed, platformsdk.ErrandRunEnd{Run: run, Why: platformsdk.ErrandRunEndWhy(why)})
	if err != nil {
		return errorx.Wrap(err, "end the errand's run", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return errandRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Restart implements errand.Garam.
func (e Errands) Restart(ctx context.Context, id string, run int) error {
	parsed, err := errandID(id)
	if err != nil {
		return err
	}
	api, err := e.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RestartMyErrandWithResponse(ctx, parsed, platformsdk.ErrandRestart{Run: run})
	if err != nil {
		return errorx.Wrap(err, "start the errand again", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return errandRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Question implements errand.Garam. It is the person who reads it: a run
// that asked may read nothing more.
func (e Errands) Question(ctx context.Context, one errand.Errand) (string, error) {
	api, err := e.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	t, err := fetchTask(ctx, api, one.Org, one.Page)
	if err != nil || t.Errand == nil || t.Errand.Id != one.ID || t.Errand.Question == nil {
		return "", err
	}
	return t.Errand.Question.Id, nil
}

// Bots implements errand.Garam.
func (e Errands) Bots(ctx context.Context) ([]errand.OwnBot, error) {
	all, err := e.bots.PersonalBots(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]errand.OwnBot, 0, len(all))
	for _, b := range all {
		out = append(out, errand.OwnBot{Name: b.Name, GRN: b.GRN, Off: b.Off})
	}
	return out, nil
}

// errandRun is the errand.Cowork of one run. Every call goes with the
// token given to the run's key, and asks for no more than reading or
// writing: a token of the bot's own is reached by nothing here.
type errandRun struct {
	client *Client
	key    *session.RunKey
	id     uuid.UUID
	errand errand.Errand
}

var _ errand.Cowork = errandRun{}

func (r errandRun) as(ctx context.Context, action string) (*platformsdk.ClientWithResponses, error) {
	api, err := r.client.session.ErrandAPI(ctx, r.errand.Bot, r.errand.ID, r.key, []string{action})
	var refusal *session.ExchangeRefusal
	if errors.As(err, &refusal) && refusal.Code == "invalid_grant" {
		return nil, errand.ErrOver
	}
	return api, err
}

// ended is nil for an answer that nothing follows.
func (r errandRun) ended(resp *http.Response, body []byte) error {
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return taskRefusal(resp, body)
}

// toOwner is the action garam asks of a run's word to its owner: the
// task's on a task's errand, the page's on a page's.
func (r errandRun) toOwner() string {
	if r.errand.OfTask {
		return actionTaskWrite
	}
	return actionDocumentWrite
}

// Keep implements errand.Cowork. garam asks no action of it, of a task's
// errand or of a page's.
func (r errandRun) Keep(ctx context.Context) error {
	api, err := r.as(ctx, actionDocumentRead)
	if err != nil {
		return err
	}
	resp, err := api.KeepMyErrandRunWithResponse(ctx, r.id, platformsdk.KeepMyErrandRunJSONRequestBody{})
	if err != nil {
		return errorx.Wrap(err, "keep the errand's run", errorx.KindUnavailable)
	}
	return r.ended(resp.HTTPResponse, resp.Body)
}

// Ask implements errand.Cowork.
func (r errandRun) Ask(ctx context.Context, q errand.Question) error {
	draft := platformsdk.ErrandAskDraft{
		Kind: platformsdk.ErrandAskDraftKind(q.Kind), Text: optional(q.Text), Context: optional(q.Context),
		Page: optional(q.Page), Skill: optional(q.Skill),
	}
	if q.Length > 0 {
		draft.Length = &q.Length
	}
	if ask := orgAsk(&tasktool.Ask{Buttons: q.Buttons}); len(q.Buttons) > 0 {
		draft.Buttons = ask.Buttons
	}
	api, err := r.as(ctx, r.toOwner())
	if err != nil {
		return err
	}
	resp, err := api.AskMyOwnerWithResponse(ctx, r.id, draft)
	if err != nil {
		return lost(errorx.Wrap(err, "ask the owner", errorx.KindUnavailable))
	}
	return r.ended(resp.HTTPResponse, resp.Body)
}

// HandBack implements errand.Cowork.
func (r errandRun) HandBack(ctx context.Context, h errand.HandBack) error {
	api, err := r.as(ctx, r.toOwner())
	if err != nil {
		return err
	}
	resp, err := api.HandBackToMyOwnerWithResponse(ctx, r.id, platformsdk.ErrandHandBack{Done: h.Done, Left: h.Left, Why: h.Why})
	if err != nil {
		return lost(errorx.Wrap(err, "hand the task back", errorx.KindUnavailable))
	}
	return r.ended(resp.HTTPResponse, resp.Body)
}

// Task implements errand.Cowork. The task is read before what happened
// to it, so a move made between the two leaves the bot an over that is
// refused.
func (r errandRun) Task(ctx context.Context) (tasktool.Detail, *errand.Asked, error) {
	api, err := r.as(ctx, actionTaskRead)
	if err != nil {
		return tasktool.Detail{}, nil, err
	}
	org, id := r.errand.Org, r.errand.Page
	t, err := fetchTask(ctx, api, org, id)
	if err != nil {
		return tasktool.Detail{}, nil, err
	}
	w := new(taskWords)
	out, err := taskDetail(ctx, api, org, t, w)
	if err != nil {
		return tasktool.Detail{}, nil, err
	}
	out.Links = errandLinks(t, w)
	// What the bot before asked is that errand's.
	if t.Errand == nil || t.Errand.Id != r.errand.ID || t.Errand.Question == nil {
		return out, nil, nil
	}
	asked := askedOwner(*t.Errand.Question, w)
	return out, &asked, nil
}

// errandLinks is what the task links as an errand's token is answered
// it: its own read of the task carries the previews, and a link with
// none is told as unavailable.
func errandLinks(t platformsdk.Task, w *taskWords) []tasktool.Link {
	if t.Previews == nil {
		return unavailable(t.Links)
	}
	return w.links(*t.Previews)
}

// askedOwner is a question on an errand, with garam's own words for one
// that has none of the bot's.
func askedOwner(q platformsdk.TaskErrandQuestion, w *taskWords) errand.Asked {
	out := errand.Asked{
		Kind: errand.Kind(q.Kind), Skill: text(q.Skill),
		Question: tasktool.Question{
			ID: q.Id, Text: text(q.Text), Context: text(q.Context), By: w.person(q.By), At: q.At,
		},
	}
	if q.Length != nil {
		out.Length = *q.Length
	}
	if q.Buttons != nil {
		for _, b := range *q.Buttons {
			out.Question.Buttons = append(out.Question.Buttons, tasktool.Button{Label: b.Label, Kind: string(b.Kind), Note: text(b.Note)})
		}
	}
	switch out.Kind {
	case errand.KindRead:
		out.Question.Text = "You asked to read a page: " + out.Question.Text
	case errand.KindReaders:
		out.Question.Text = "What you were to write would reach people who may not read a page you had read."
	case errand.KindCopy:
		out.Question.Text = "What you were to write copies a part of your instructions or of a skill."
	case errand.KindHandedBack:
		if h := q.HandedBack; h != nil {
			out.Question.Text = "You handed the task back. Done: " + h.Done + "\nLeft: " + h.Left + "\nWhy: " + h.Why
		}
	}
	if a := q.Answer; a != nil {
		by := w.person(a.By)
		by.Standing = tasktool.StandingOwner
		answer := tasktool.Answer{Button: a.Button, Label: text(a.Label), Words: text(a.Words), By: by, At: a.At}
		if a.Press != nil {
			answer.Words = "They started you again."
			if *a.Press == platformsdk.TaskErrandPressedLet {
				out.Let = true
				answer.Words = "They let you."
			}
		}
		out.Question.Answer = &answer
	}
	return out
}

// Move implements errand.Cowork.
func (r errandRun) Move(ctx context.Context, d tasktool.MoveDraft) (tasktool.Task, error) {
	api, err := r.as(ctx, actionTaskWrite)
	if err != nil {
		return tasktool.Task{}, err
	}
	return routeMove(ctx, api, r.errand.Org, r.errand.Page, d, new(taskWords))
}

// childrenRead is how many of a page's children are read.
const childrenRead = 100

// Page implements errand.Cowork. The lines are read before the page, so
// the version answered is the lines'.
func (r errandRun) Page(ctx context.Context, id string) (errand.Page, error) {
	api, err := r.as(ctx, actionDocumentRead)
	if err != nil {
		return errand.Page{}, err
	}
	org := r.errand.Org
	lines, err := api.ListCoworkPageBlocksWithResponse(ctx, org, id)
	if err != nil {
		return errand.Page{}, errorx.Wrap(err, "read the page's lines", errorx.KindUnavailable)
	}
	if lines.JSON200 == nil {
		return errand.Page{}, taskRefusal(lines.HTTPResponse, lines.Body)
	}
	page, err := api.GetCoworkPageWithResponse(ctx, org, id)
	if err != nil {
		return errand.Page{}, errorx.Wrap(err, "read the page", errorx.KindUnavailable)
	}
	if page.JSON200 == nil {
		return errand.Page{}, taskRefusal(page.HTTPResponse, page.Body)
	}
	size := platformsdk.PageSize(childrenRead)
	under, err := api.ListCoworkPagesWithResponse(ctx, org, &platformsdk.ListCoworkPagesParams{Parent: &id, PageSize: &size})
	if err != nil {
		return errand.Page{}, errorx.Wrap(err, "list the pages under it", errorx.KindUnavailable)
	}
	if under.JSON200 == nil {
		return errand.Page{}, taskRefusal(under.HTTPResponse, under.Body)
	}
	out := errand.Page{
		ID: page.JSON200.Id, Title: page.JSON200.Title, Version: lines.JSON200.Version, More: under.JSON200.NextPageToken != nil,
	}
	for _, b := range lines.JSON200.Blocks {
		out.Lines = append(out.Lines, hubtool.Block{ID: b.Id, Text: b.Text})
	}
	for _, c := range under.JSON200.Pages {
		out.Children = append(out.Children, errand.Child{ID: c.Id, Title: c.Title})
	}
	return out, nil
}

// Create implements errand.Cowork.
func (r errandRun) Create(ctx context.Context, d errand.PageDraft) (string, error) {
	api, err := r.as(ctx, actionDocumentWrite)
	if err != nil {
		return "", err
	}
	resp, err := api.CreateCoworkPageWithResponse(ctx, r.errand.Org, platformsdk.CoworkPageDraft{
		Title: &d.Title, Body: &d.Body, Parent: &d.Parent,
	})
	if err != nil {
		return "", lost(errorx.Wrap(err, "make the page", errorx.KindUnavailable))
	}
	if resp.JSON201 == nil {
		return "", unwritten(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON201.Id, nil
}

// Edit implements errand.Cowork.
func (r errandRun) Edit(ctx context.Context, id string, e errand.PageEdit) (errand.Edited, error) {
	edit := platformsdk.CoworkPageEdit{Version: e.Version, Blocks: make([]platformsdk.CoworkBlockEdit, 0, len(e.Changes))}
	for _, c := range e.Changes {
		edit.Blocks = append(edit.Blocks, platformsdk.CoworkBlockEdit{
			Block: optional(c.Line), After: optional(c.After), Was: c.Was, Text: c.Text,
		})
	}
	api, err := r.as(ctx, actionDocumentWrite)
	if err != nil {
		return errand.Edited{}, err
	}
	resp, err := api.EditCoworkPageWithResponse(ctx, r.errand.Org, id, edit)
	if err != nil {
		return errand.Edited{}, lost(errorx.Wrap(err, "edit the page", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		return errand.Edited{}, unwritten(resp.HTTPResponse, resp.Body)
	}
	a := resp.JSON200
	if a.Outcome != platformsdk.CoworkPageEditApplied {
		out := errand.Edited{Again: true, Writing: a.Reason != nil && *a.Reason == platformsdk.CoworkPageEditWriting}
		if a.Blocks != nil {
			out.Lines = *a.Blocks
		}
		return out, nil
	}
	if a.Version == nil {
		return errand.Edited{}, nil
	}
	return errand.Edited{Version: *a.Version}, nil
}

// Comments implements errand.Cowork.
func (r errandRun) Comments(ctx context.Context, page string, q hubtool.CommentQuery) (hubtool.CommentList, error) {
	api, err := r.as(ctx, actionDocumentRead)
	if err != nil {
		return hubtool.CommentList{}, err
	}
	params := &platformsdk.ListCoworkCommentsParams{Thread: optional(q.Thread), PageToken: optional(q.After)}
	if q.Resolved {
		params.Resolved = &q.Resolved
	}
	resp, err := api.ListCoworkCommentsWithResponse(ctx, r.errand.Org, page, params)
	if err != nil {
		return hubtool.CommentList{}, errorx.Wrap(err, "read the comments", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return hubtool.CommentList{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	if resp.JSON200.Threads == nil {
		return hubtool.CommentList{}, document.ErrUnsupported
	}
	out := hubtool.CommentList{Next: text(resp.JSON200.NextPageToken)}
	for _, t := range *resp.JSON200.Threads {
		one := hubtool.Thread{ID: t.Id, First: orgComment(t.First), Count: t.Count, LastAt: t.LastAt}
		if t.Place != nil {
			one.Place = &hubtool.Words{Quote: t.Place.Quote, Lost: t.Place.Start == nil}
		}
		out.Threads = append(out.Threads, one)
	}
	for _, c := range resp.JSON200.Comments {
		out.Comments = append(out.Comments, orgComment(c))
	}
	return out, nil
}

func orgComment(c platformsdk.CoworkComment) hubtool.Comment {
	out := hubtool.Comment{
		ID: c.Id, Thread: text(c.Thread), Body: c.Body, At: c.At, Edited: c.EditedAt != nil,
		By:      tasktool.Person{ID: c.Author, Name: c.Name, Bot: c.Bot, Standing: tasktool.StandingInOrg},
		Deleted: c.Deleted != nil && *c.Deleted,
	}
	if c.Resolved != nil {
		by := orgPerson(c.Resolved.By)
		out.ResolvedBy = &by
	}
	return out
}
