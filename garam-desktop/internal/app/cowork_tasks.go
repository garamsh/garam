package app

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// OrgTasks is the organizations' tasks as the signed-in person reads
// and moves them.
type OrgTasks interface {
	OrgPageTasks(ctx context.Context, org, page string) ([]document.Task, error)
	OrgTask(ctx context.Context, org, page string) (document.Task, error)
	OrgAssignErrand(ctx context.Context, org, page string, d document.TaskErrandDraft) (document.Task, error)
	OrgReleaseErrand(ctx context.Context, org, page string) error
	ErrandBots(ctx context.Context) ([]document.ErrandBot, error)
	OrgAnswerErrand(ctx context.Context, errand, question string, d document.ErrandAnswerDraft) (document.Task, error)
	OrgRestartErrand(ctx context.Context, errand string, run int) (document.Task, error)
	OrgQuestions(ctx context.Context, org, page string) ([]document.TaskQuestion, error)
	OrgCreateTask(ctx context.Context, org string, d document.TaskDraft) (document.Task, error)
	OrgMoveTask(ctx context.Context, org, page string, d document.TaskMoveDraft) (document.Task, error)
	OrgDeferTask(ctx context.Context, org, page string, until time.Time) error
	OrgResumeTask(ctx context.Context, org, page string) error
	OrgAnswer(ctx context.Context, org, page, question string, d document.TaskAnswerDraft) (document.TaskAnswered, error)
	OrgWithdraw(ctx context.Context, org, page, question string) (document.Task, error)
	MyOrgTasks(ctx context.Context, only string) (document.TaskList, error)
	MyOrgDoneTasks(ctx context.Context, only string) (document.TaskList, error)
	MyOrgNotices(ctx context.Context, only string) (document.TaskNoticeList, error)
	ReadOrgNotice(ctx context.Context, id string) error
}

// orgListWait bounds how long a list waits for the organizations before
// it answers the personal part alone.
const orgListWait = 10 * time.Second

// errNoCowork refuses a task of the personal Cowork on a PC that keeps
// none.
var errNoCowork = errorx.New(errorx.KindUnimplemented, "this PC keeps no Cowork")

// CoworkTaskService is what the page's task port and Inbox call: the
// tasks of the person's own space, whose ID is empty, or of an
// organization. The person is the owner in their own space.
type CoworkTaskService struct {
	own  *document.TaskService
	orgs OrgTasks
	// errands runs the errands of this PC, whose ID is pc, nil where it
	// runs none.
	errands Errands
	pc      string
	// moved says the personal tasks have left the pages, which are then
	// written no more.
	moved func() bool
}

// Errands is what the page asks of the errands this PC runs.
// errand.Service is it.
type Errands interface {
	Unable(ctx context.Context, bot string) (errand.Reason, error)
	Passage(ctx context.Context, org, page, bot, question string) (errand.Passage, bool, error)
	Stopped(ctx context.Context, id string, run int) (errand.Reason, error)
	Touch()
}

// CoworkTaskOption sets what NewCoworkTaskService is not given
// positionally. It is no method: the page can call every one of those.
type CoworkTaskOption func(*CoworkTaskService)

// WithErrands has the bots of the PC pc say why they can do no errand,
// and what waits for one taken at once.
func WithErrands(errands Errands, pc string) CoworkTaskOption {
	return func(s *CoworkTaskService) { s.errands, s.pc = errands, pc }
}

// WithMoved refuses every write of a personal task once moved says they
// have left the pages: WorkTaskService writes them from then on.
func WithMoved(moved func() bool) CoworkTaskOption {
	return func(s *CoworkTaskService) { s.moved = moved }
}

// waits has an errand that the page has just made wait taken now, where
// it is this PC's, rather than at garam's next answer.
func (s *CoworkTaskService) waits(err error) {
	if err == nil && s.errands != nil {
		s.errands.Touch()
	}
}

// NewCoworkTaskService returns the service over both spaces' tasks. own
// is nil on a PC that keeps no Cowork.
func NewCoworkTaskService(own *document.TaskService, orgs OrgTasks, opts ...CoworkTaskOption) *CoworkTaskService {
	s := &CoworkTaskService{own: own, orgs: orgs}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// TaskInbox is the tasks that name the person, of every space, in the
// order they are listed (ADR-0377 decision 18).
type TaskInbox struct {
	Tasks  []document.Task     `json:"tasks"`
	Counts document.TaskCounts `json:"counts"`
	// OrgsUnread says the organizations' part could not be read, so the
	// list holds the personal tasks alone.
	OrgsUnread bool `json:"orgsUnread"`
	// Orgs is how each organization went, where garam says.
	Orgs []document.OrgRead `json:"orgs,omitempty"`
}

// TaskNoticeInbox is what changes tell the person, of every space.
type TaskNoticeInbox struct {
	Notices    []document.TaskNotice `json:"notices"`
	OrgsUnread bool                  `json:"orgsUnread"`
	Orgs       []document.OrgRead    `json:"orgs,omitempty"`
}

// refusedOwn gives a refusal of the personal Cowork the status the
// platform answers it with.
func refusedOwn(err error) error {
	var status int
	switch errorx.KindOf(err) {
	case errorx.KindInvalidArgument:
		status = http.StatusBadRequest
	case errorx.KindPermissionDenied:
		status = http.StatusForbidden
	case errorx.KindNotFound:
		status = http.StatusNotFound
	case errorx.KindAlreadyExists, errorx.KindFailedPrecondition:
		status = http.StatusConflict
	default:
		return err
	}
	return &document.Refused{Status: status, Err: err}
}

// mine runs a call on the personal Cowork's tasks.
func mine[T any](s *CoworkTaskService, call func(*document.TaskService) (T, error)) (T, error) {
	if s.own == nil {
		var none T
		return none, errNoCowork
	}
	out, err := call(s.own)
	if err != nil {
		return out, refusedOwn(err)
	}
	return out, nil
}

// errUpdateNeeded refuses, in garam's own words and status, a write of
// a task this PC no longer keeps as a page.
var errUpdateNeeded = errorx.NewWithCode(errorx.KindFailedPrecondition, "app.update_needed",
	"this task has moved: reload the app", nil)

// write runs a call that writes the personal Cowork's tasks.
func write[T any](s *CoworkTaskService, call func(*document.TaskService) (T, error)) (T, error) {
	if s.moved != nil && s.moved() {
		var none T
		return none, &document.Refused{Status: http.StatusGone, Err: errUpdateNeeded}
	}
	return mine(s, call)
}

// PageTasks answers the tasks the body of the page draws a line for.
func (s *CoworkTaskService) PageTasks(ctx context.Context, space, page string) ([]document.Task, error) {
	if space != "" {
		return s.orgs.OrgPageTasks(ctx, space, page)
	}
	return mine(s, func(own *document.TaskService) ([]document.Task, error) {
		return own.PageTasks(ctx, participant.OwnerID, page)
	})
}

// Task answers the task at page.
func (s *CoworkTaskService) Task(ctx context.Context, space, page string) (document.Task, error) {
	if space != "" {
		return s.orgs.OrgTask(ctx, space, page)
	}
	return mine(s, func(own *document.TaskService) (document.Task, error) {
		return own.Task(ctx, participant.OwnerID, page)
	})
}

// Questions answers every question of the page.
func (s *CoworkTaskService) Questions(ctx context.Context, space, page string) ([]document.TaskQuestion, error) {
	if space != "" {
		return s.orgs.OrgQuestions(ctx, space, page)
	}
	return mine(s, func(own *document.TaskService) ([]document.TaskQuestion, error) {
		return own.Questions(ctx, participant.OwnerID, page)
	})
}

// Create makes a task.
func (s *CoworkTaskService) Create(ctx context.Context, space string, d document.TaskDraft) (document.Task, error) {
	if space != "" {
		return s.orgs.OrgCreateTask(ctx, space, d)
	}
	return write(s, func(own *document.TaskService) (document.Task, error) {
		return own.Give(ctx, participant.OwnerID, d)
	})
}

// Move makes one move on the task at page.
func (s *CoworkTaskService) Move(ctx context.Context, space, page string, d document.TaskMoveDraft) (document.Task, error) {
	if space != "" {
		return s.orgs.OrgMoveTask(ctx, space, page, d)
	}
	return write(s, func(own *document.TaskService) (document.Task, error) {
		return own.Move(ctx, participant.OwnerID, page, d)
	})
}

// Defer puts the task at page off for the person until until.
func (s *CoworkTaskService) Defer(ctx context.Context, space, page string, until time.Time) error {
	if space != "" {
		return s.orgs.OrgDeferTask(ctx, space, page, until)
	}
	_, err := write(s, func(own *document.TaskService) (document.Task, error) {
		return own.Defer(ctx, participant.OwnerID, page, until)
	})
	return err
}

// Resume takes back the person's "later" on the task at page.
func (s *CoworkTaskService) Resume(ctx context.Context, space, page string) error {
	if space != "" {
		return s.orgs.OrgResumeTask(ctx, space, page)
	}
	_, err := write(s, func(own *document.TaskService) (document.Task, error) {
		return own.Resume(ctx, participant.OwnerID, page)
	})
	return err
}

// AssignErrand has a bot of the person's do an organization's task.
func (s *CoworkTaskService) AssignErrand(ctx context.Context, space, page string, d document.TaskErrandDraft) (document.Task, error) {
	t, err := s.orgs.OrgAssignErrand(ctx, space, page, d)
	s.waits(err)
	return t, err
}

// ReleaseErrand takes an organization's task back from the person's bot.
func (s *CoworkTaskService) ReleaseErrand(ctx context.Context, space, page string) error {
	return s.orgs.OrgReleaseErrand(ctx, space, page)
}

// AnswerErrand keeps the person's answer to what their bot asked.
func (s *CoworkTaskService) AnswerErrand(ctx context.Context, errand, question string, d document.ErrandAnswerDraft) (document.Task, error) {
	t, err := s.orgs.OrgAnswerErrand(ctx, errand, question, d)
	s.waits(err)
	return t, err
}

// RestartErrand has the person's bot start again on a stopped errand.
func (s *CoworkTaskService) RestartErrand(ctx context.Context, errand string, run int) (document.Task, error) {
	t, err := s.orgs.OrgRestartErrand(ctx, errand, run)
	s.waits(err)
	return t, err
}

// ErrandBots answers the person's personal bots, to give a task to. One
// of this PC says why it can do none now, where the PC's daemon tells.
func (s *CoworkTaskService) ErrandBots(ctx context.Context) ([]document.ErrandBot, error) {
	bots, err := s.orgs.ErrandBots(ctx)
	if err != nil || s.errands == nil {
		return bots, err
	}
	for i, b := range bots {
		if b.PCID != s.pc {
			continue
		}
		reason, err := s.errands.Unable(ctx, b.Name)
		if err != nil {
			slog.WarnContext(ctx, "whether a bot can do an errand was not read", "error", err)
			continue
		}
		bots[i].Unable = string(reason)
	}
	return bots, nil
}

// ErrandStopped answers why the errand's last run ended without a word
// of its bot's, empty where this PC does not know it.
func (s *CoworkTaskService) ErrandStopped(ctx context.Context, id string, run int) (string, error) {
	if s.errands == nil {
		return "", nil
	}
	reason, err := s.errands.Stopped(ctx, id, run)
	return string(reason), err
}

// ErrandPassage answers what question asks the person to let the bot, a
// GRN, write on the task at page: their own words, which this PC alone
// keeps. It is nil where this PC does not know them.
func (s *CoworkTaskService) ErrandPassage(ctx context.Context, space, page, bot, question string) (*errand.Passage, error) {
	if s.errands == nil {
		return nil, nil
	}
	p, found, err := s.errands.Passage(ctx, space, page, bot, question)
	if err != nil || !found {
		return nil, err
	}
	return &p, nil
}

// Answer answers a question. One that takes no answer any more is
// answered as it stands. It runs nothing and wakes no bot.
func (s *CoworkTaskService) Answer(ctx context.Context, space, page, question string, d document.TaskAnswerDraft) (document.TaskAnswered, error) {
	if space != "" {
		return s.orgs.OrgAnswer(ctx, space, page, question, d)
	}
	return write(s, func(own *document.TaskService) (document.TaskAnswered, error) {
		standing, err := own.Answer(ctx, participant.OwnerID, page, question, d)
		if errors.Is(err, document.ErrAnswered) || errors.Is(err, document.ErrQuestionWithdrawn) {
			return document.TaskAnswered{Settled: &standing}, nil
		}
		if err != nil {
			return document.TaskAnswered{}, err
		}
		task, err := own.Task(ctx, participant.OwnerID, page)
		return document.TaskAnswered{Task: &task}, err
	})
}

// Withdraw takes back a question the person asked.
func (s *CoworkTaskService) Withdraw(ctx context.Context, space, page, question string) (document.Task, error) {
	if space != "" {
		return s.orgs.OrgWithdraw(ctx, space, page, question)
	}
	return write(s, func(own *document.TaskService) (document.Task, error) {
		return own.Withdraw(ctx, participant.OwnerID, page, question)
	})
}

// orgsUnread says whether a failed read of the organizations leaves
// their part unread. Signed out, there is no organization to read.
func orgsUnread(err error) bool {
	return err != nil && errorx.KindOf(err) != errorx.KindUnauthenticated
}

// Inbox answers the open tasks that name the person. A locked personal
// Cowork adds none, so that the organizations' are still listed.
func (s *CoworkTaskService) Inbox(ctx context.Context) (TaskInbox, error) {
	own := document.TaskList{}
	if s.own != nil {
		var err error
		if own, err = s.own.Tasks(ctx, participant.OwnerID); err != nil && !page.IsLocked(err) {
			return TaskInbox{}, refusedOwn(err)
		}
	}
	waiting, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	orgs, err := s.orgs.MyOrgTasks(waiting, "")
	if err != nil {
		orgs = document.TaskList{}
	}
	out := TaskInbox{
		Tasks:      append(append([]document.Task{}, own.Tasks...), orgs.Tasks...),
		OrgsUnread: orgsUnread(err),
		Orgs:       orgs.Orgs,
		Counts: document.TaskCounts{
			Yours:     own.Counts.Yours + orgs.Counts.Yours,
			Delivered: own.Counts.Delivered + orgs.Counts.Delivered,
			Doing:     own.Counts.Doing + orgs.Counts.Doing,
			Waiting:   own.Counts.Waiting + orgs.Counts.Waiting,
			Done:      own.Counts.Done + orgs.Counts.Done,
		},
	}
	slices.SortStableFunc(out.Tasks, func(a, b document.Task) int {
		return cmp.Or(
			cmp.Compare(slices.Index(cowork.Stages, a.Stage), slices.Index(cowork.Stages, b.Stage)),
			b.Last.At.Compare(a.Last.At), strings.Compare(a.Page, b.Page))
	})
	return out, nil
}

// Done answers the done tasks that name the person, the latest done
// first.
func (s *CoworkTaskService) Done(ctx context.Context) (TaskInbox, error) {
	var own []document.Task
	if s.own != nil {
		var err error
		if own, err = s.own.DoneTasks(ctx, participant.OwnerID); err != nil && !page.IsLocked(err) {
			return TaskInbox{}, refusedOwn(err)
		}
	}
	waiting, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	orgs, err := s.orgs.MyOrgDoneTasks(waiting, "")
	if err != nil {
		orgs = document.TaskList{}
	}
	out := TaskInbox{
		Tasks:      append(append([]document.Task{}, own...), orgs.Tasks...),
		OrgsUnread: orgsUnread(err),
		Orgs:       orgs.Orgs,
	}
	at := func(t document.Task) time.Time {
		if t.DoneAt == nil {
			return time.Time{}
		}
		return *t.DoneAt
	}
	slices.SortStableFunc(out.Tasks, func(a, b document.Task) int {
		return cmp.Or(at(b).Compare(at(a)), strings.Compare(a.Page, b.Page))
	})
	return out, nil
}

// FromChat answers the personal tasks made from a message of a chat. An
// organization's task names no message this PC alone keeps.
func (s *CoworkTaskService) FromChat(ctx context.Context) ([]document.Task, error) {
	if s.own == nil {
		return []document.Task{}, nil
	}
	tasks, err := mine(s, func(own *document.TaskService) ([]document.Task, error) {
		return own.FromChat(ctx, participant.OwnerID)
	})
	if page.IsLocked(err) {
		return []document.Task{}, nil
	}
	return tasks, err
}

// Notices answers what changes tell the person, the latest first.
func (s *CoworkTaskService) Notices(ctx context.Context) (TaskNoticeInbox, error) {
	var own []document.TaskNotice
	if s.own != nil {
		var err error
		if own, err = s.own.Notices(ctx, participant.OwnerID); err != nil && !page.IsLocked(err) {
			return TaskNoticeInbox{}, refusedOwn(err)
		}
	}
	waiting, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	orgs, err := s.orgs.MyOrgNotices(waiting, "")
	if err != nil {
		orgs = document.TaskNoticeList{}
	}
	for i := range orgs.Notices {
		orgs.Notices[i].FromServer = true
	}
	out := TaskNoticeInbox{
		Notices:    append(append([]document.TaskNotice{}, own...), orgs.Notices...),
		OrgsUnread: orgsUnread(err),
		Orgs:       orgs.Orgs,
	}
	slices.SortStableFunc(out.Notices, func(a, b document.TaskNotice) int {
		return cmp.Or(b.At.Compare(a.At), strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

// OrgInbox is one organization's part of the lists of the Inbox.
type OrgInbox struct {
	Tasks   TaskInbox       `json:"tasks"`
	Done    TaskInbox       `json:"done"`
	Notices TaskNoticeInbox `json:"notices"`
}

// OfOrg reads one organization's tasks and notices alone, which "Try
// again" reads where the lists of every organization lack it
// (ADR-0398 decision 7). The personal Cowork adds nothing.
func (s *CoworkTaskService) OfOrg(ctx context.Context, org string) (OrgInbox, error) {
	waiting, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	var (
		open, done       document.TaskList
		notices          document.TaskNoticeList
		openErr, doneErr error
		noticesErr       error
		reads            sync.WaitGroup
	)
	reads.Go(func() { open, openErr = s.orgs.MyOrgTasks(waiting, org) })
	reads.Go(func() { done, doneErr = s.orgs.MyOrgDoneTasks(waiting, org) })
	reads.Go(func() { notices, noticesErr = s.orgs.MyOrgNotices(waiting, org) })
	reads.Wait()
	if err := errors.Join(openErr, doneErr, noticesErr); err != nil {
		return OrgInbox{}, err
	}
	for i := range notices.Notices {
		notices.Notices[i].FromServer = true
	}
	return OrgInbox{
		Tasks:   TaskInbox{Tasks: append([]document.Task{}, open.Tasks...), Counts: open.Counts, Orgs: open.Orgs},
		Done:    TaskInbox{Tasks: append([]document.Task{}, done.Tasks...), Orgs: done.Orgs},
		Notices: TaskNoticeInbox{Notices: append([]document.TaskNotice{}, notices.Notices...), Orgs: notices.Orgs},
	}, nil
}

// ReadNotice marks a notice read, where it is kept: on the platform, or
// with the personal Cowork.
func (s *CoworkTaskService) ReadNotice(ctx context.Context, fromServer bool, id string) error {
	if fromServer {
		return s.orgs.ReadOrgNotice(ctx, id)
	}
	_, err := write(s, func(own *document.TaskService) (struct{}, error) {
		return struct{}{}, own.ReadNotices(ctx, participant.OwnerID, []string{id}, "")
	})
	return err
}
