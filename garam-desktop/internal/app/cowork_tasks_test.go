package app_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

type ownerAndBots struct{}

func (ownerAndBots) Resolve(_ context.Context, id string) (participant.Participant, error) {
	kind := participant.KindBot
	if id == participant.OwnerID {
		kind = participant.KindPerson
	}
	return participant.Participant{ID: id, Kind: kind, Name: id}, nil
}

type everyChat struct{}

func (everyChat) ReadsChat(context.Context, string, string) (bool, error) { return true, nil }

// orgTasks answers the organizations' lists with what it holds, or with
// err, and notes the notices read. A call on one task is not expected.
type orgTasks struct {
	app.OrgTasks
	list    document.TaskList
	orgs    []document.OrgRead
	notices []document.TaskNotice
	err     error
	read    []string
	mu      sync.Mutex
	only    []string
}

// asked notes the organization a list was read for.
func (o *orgTasks) asked(only string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.only = append(o.only, only)
}

func (o *orgTasks) MyOrgTasks(_ context.Context, only string) (document.TaskList, error) {
	o.asked(only)
	return o.list, o.err
}

func (o *orgTasks) MyOrgDoneTasks(_ context.Context, only string) (document.TaskList, error) {
	o.asked(only)
	return o.list, o.err
}

func (o *orgTasks) MyOrgNotices(_ context.Context, only string) (document.TaskNoticeList, error) {
	o.asked(only)
	return document.TaskNoticeList{Notices: o.notices, Orgs: o.orgs}, o.err
}

func (o *orgTasks) ReadOrgNotice(_ context.Context, id string) error {
	o.read = append(o.read, id)
	return nil
}

func ownTasks(t *testing.T) *document.TaskService {
	t.Helper()
	at := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	now := func() time.Time { at = at.Add(time.Second); return at }
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, now)
	require.NoError(t, err)
	return document.NewTaskService(store, ownerAndBots{}, nil, now)
}

// askedOfOwner is a task a bot gave the owner with one question.
func askedOfOwner(t *testing.T, own *document.TaskService) (document.Task, string) {
	t.Helper()
	task, err := own.Give(t.Context(), "bot", document.TaskDraft{
		Title: "pick", Assignee: participant.OwnerID,
		Ask: &document.TaskQuestionDraft{Text: "which?", Buttons: []document.TaskButton{{Label: "a", Kind: cowork.ButtonDefault}}},
	})
	require.NoError(t, err)
	questions, err := own.Questions(t.Context(), participant.OwnerID, task.Page)
	require.NoError(t, err)
	require.Len(t, questions, 1)
	return task, questions[0].ID
}

func TestCoworkTaskService_AQuestionTakesOneAnswerAndTheSecondIsToldTheFirst(t *testing.T) {
	own := ownTasks(t)
	task, question := askedOfOwner(t, own)
	s := app.NewCoworkTaskService(own, &orgTasks{})

	first, err := s.Answer(t.Context(), "", task.Page, question, document.TaskAnswerDraft{Words: "a"})
	require.NoError(t, err)
	second, err := s.Answer(t.Context(), "", task.Page, question, document.TaskAnswerDraft{Words: "b"})
	require.NoError(t, err)

	require.NotNil(t, first.Task)
	require.NotNil(t, second.Settled)
	require.NotNil(t, second.Settled.Answer)
	assert.Equal(t, "a", second.Settled.Answer.Words)
}

func TestCoworkTaskService_ARefusalOfThePersonsOwnCarriesTheStatusTheAPIWouldAnswer(t *testing.T) {
	s := app.NewCoworkTaskService(ownTasks(t), &orgTasks{})

	_, err := s.Task(t.Context(), "", "gone")

	var refused *document.Refused
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, http.StatusNotFound, refused.Status)
}

func TestCoworkTaskService_InboxListsBothSpacesByStageAndSumsTheCounts(t *testing.T) {
	own := ownTasks(t)
	task, _ := askedOfOwner(t, own)
	orgs := &orgTasks{list: document.TaskList{
		Tasks:  []document.Task{{Org: "acme", Page: "w", Stage: cowork.StageWaiting}},
		Counts: document.TaskCounts{Yours: 2, Waiting: 1},
	}}

	got, err := app.NewCoworkTaskService(own, orgs).Inbox(t.Context())

	require.NoError(t, err)
	require.Len(t, got.Tasks, 2)
	assert.Equal(t, []string{task.Page, "w"}, []string{got.Tasks[0].Page, got.Tasks[1].Page})
	assert.Equal(t, 3, got.Counts.Yours)
	assert.False(t, got.OrgsUnread)
}

func TestCoworkTaskService_InboxShowsThePersonalPartWhenTheOrganizationsCannotBeRead(t *testing.T) {
	cases := map[string]struct {
		err    error
		unread bool
	}{
		"offline":    {errorx.New(errorx.KindUnavailable, "no network"), true},
		"no routes":  {&document.Refused{Status: http.StatusNotFound, Err: errorx.New(errorx.KindNotFound, "no route")}, true},
		"signed out": {errorx.New(errorx.KindUnauthenticated, "signed out"), false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			own := ownTasks(t)
			askedOfOwner(t, own)

			got, err := app.NewCoworkTaskService(own, &orgTasks{err: c.err}).Inbox(t.Context())

			require.NoError(t, err)
			assert.Len(t, got.Tasks, 1)
			assert.Equal(t, c.unread, got.OrgsUnread)
		})
	}
}

func TestCoworkTaskService_ANoticeIsReadWhereItIsKept(t *testing.T) {
	own := ownTasks(t)
	orgs := &orgTasks{notices: []document.TaskNotice{{ID: "n1", At: time.Now()}}}
	s := app.NewCoworkTaskService(own, orgs)

	got, err := s.Notices(t.Context())
	require.NoError(t, err)
	require.Len(t, got.Notices, 1)
	require.NoError(t, s.ReadNotice(t.Context(), got.Notices[0].FromServer, "n1"))

	assert.Equal(t, []string{"n1"}, orgs.read)
}

func TestCoworkTaskService_APCThatKeepsNoCoworkRefusesAPersonalTask(t *testing.T) {
	s := app.NewCoworkTaskService(nil, &orgTasks{})

	_, err := s.Create(t.Context(), "", document.TaskDraft{Title: "x"})

	assert.Equal(t, errorx.KindUnimplemented, errorx.KindOf(err))
}

func TestCoworkUnsentService_RefusesADraftThatNamesNoPage(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := app.NewCoworkUnsentService(store.Unsent())

	err = s.KeepDraft("", []byte(`{"id":"d"}`))

	assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err))
}

func TestCoworkTaskService_FromChatAnswersTheTasksMadeFromAMessage(t *testing.T) {
	at := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	own := document.NewTaskService(store, ownerAndBots{}, everyChat{}, func() time.Time { return at })
	made, err := own.Give(t.Context(), participant.OwnerID, document.TaskDraft{Title: "a", Origin: "chat/m1"})
	require.NoError(t, err)
	_, err = own.Give(t.Context(), participant.OwnerID, document.TaskDraft{Title: "b"})
	require.NoError(t, err)
	_, err = own.Give(t.Context(), participant.OwnerID, document.TaskDraft{Title: "c", Origin: "page/" + made.Page})
	require.NoError(t, err)

	got, err := app.NewCoworkTaskService(own, &orgTasks{}).FromChat(t.Context())

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, made.Page, got[0].Page)
	assert.Equal(t, "chat/m1", got[0].Origin)
}

// A locked personal Cowork takes nothing from the organizations' lists
// and refuses a task made in it with its code.
func TestCoworkTaskService_ALockedCoworkLeavesTheOrganizationsListed(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{Shut: true}, time.Now)
	require.NoError(t, err)
	orgs := &orgTasks{
		list:    document.TaskList{Tasks: []document.Task{{Page: "org-page"}}},
		notices: []document.TaskNotice{{ID: "org-notice"}},
	}
	s := app.NewCoworkTaskService(document.NewTaskService(store, ownerAndBots{}, everyChat{}, time.Now), orgs)

	inbox, err := s.Inbox(t.Context())
	require.NoError(t, err)
	require.Len(t, inbox.Tasks, 1)
	assert.Equal(t, "org-page", inbox.Tasks[0].Page)
	notices, err := s.Notices(t.Context())
	require.NoError(t, err)
	require.Len(t, notices.Notices, 1)
	fromChat, err := s.FromChat(t.Context())
	require.NoError(t, err)
	assert.Empty(t, fromChat)

	_, err = s.Create(t.Context(), "", document.TaskDraft{Title: "x", Assignee: participant.OwnerID})
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, page.CodeLocked, code)

	held := app.WithHeldTasks(app.NewMessageService(nil), bottool.NewHeldTasks(store, bottool.Coworks{}, nil, nil, time.Now))
	heldTasks, err := held.HeldTasks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, heldTasks)
	heldComments, err := held.HeldComments(t.Context())
	require.NoError(t, err)
	assert.Empty(t, heldComments)
}

func TestCoworkTaskService_ReadsOneOrganizationAlone(t *testing.T) {
	orgs := &orgTasks{
		list:    document.TaskList{Tasks: []document.Task{{Page: "a", Org: "acme"}}, Counts: document.TaskCounts{Yours: 1}},
		notices: []document.TaskNotice{{ID: "n1", Org: "acme"}},
	}
	s := app.NewCoworkTaskService(ownTasks(t), orgs)

	got, err := s.OfOrg(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []string{"acme", "acme", "acme"}, orgs.only)
	require.Len(t, got.Tasks.Tasks, 1)
	assert.Equal(t, 1, got.Tasks.Counts.Yours)
	require.Len(t, got.Notices.Notices, 1)
	assert.True(t, got.Notices.Notices[0].FromServer)
}

func TestCoworkTaskService_AnOrganizationReadAloneThatFailsSaysSo(t *testing.T) {
	s := app.NewCoworkTaskService(nil, &orgTasks{err: errors.New("down")})

	_, err := s.OfOrg(t.Context(), "acme")

	assert.Error(t, err)
}

func TestCoworkTaskService_SaysHowEachOrganizationWent(t *testing.T) {
	reads := []document.OrgRead{{Org: "acme", Name: "Acme", State: "slow"}}
	s := app.NewCoworkTaskService(nil, &orgTasks{list: document.TaskList{Orgs: reads}, orgs: reads})

	inbox, err := s.Inbox(t.Context())
	require.NoError(t, err)
	done, err := s.Done(t.Context())
	require.NoError(t, err)
	notices, err := s.Notices(t.Context())
	require.NoError(t, err)

	assert.Equal(t, reads, inbox.Orgs)
	assert.Equal(t, reads, done.Orgs)
	assert.Equal(t, reads, notices.Orgs)
}
