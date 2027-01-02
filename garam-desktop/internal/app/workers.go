package app

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	workerdaemon "github.com/garamsh/garam/garam-desktop/internal/worker/daemon"
	workersqlite "github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
	"github.com/garamsh/garam/lib/errorx"
)

// WorkersChanged is the event that says to read the workers again.
const WorkersChanged = "workers-changed"

// Workers reads the workers, as worker.Reader does.
type Workers interface {
	Read(ctx context.Context, id string) (worker.Detail, error)
	List(ctx context.Context, bot, chat string) ([]worker.Worker, error)
	Turns(ctx context.Context, id string) ([]worker.Turn, error)
	Kept(ctx context.Context, bot string) ([]worker.Worker, error)
	Working(ctx context.Context) (map[string]int, error)
}

// WorkerActs is what the owner does about workers.
type WorkerActs interface {
	// Stop ends the turns of the worker id for the owner, and StopAll
	// those of every worker of the bot's chat. Their files stay, and
	// the lead is not stopped.
	Stop(ctx context.Context, id string) error
	StopAll(ctx context.Context, bot, chat string) error
	// SendAbout sends the owner's words about the worker id to its
	// lead's chat.
	SendAbout(ctx context.Context, id, body, repliedTo string) (message.Message, error)
	// OpenFolder opens the folder kept of the dismissed worker id.
	OpenFolder(ctx context.Context, id string) error
	// Left answers what the dismissed worker id left.
	Left(ctx context.Context, id string) (WorkerLeft, error)
	// Steps answers the steps of the worker id's turns, in the order
	// they ran.
	Steps(ctx context.Context, id string) ([]message.Step, error)
	// DeleteFiles removes the files kept of the worker id as Left
	// answered them under checked, which is empty for a folder whose
	// contents could not be checked.
	DeleteFiles(ctx context.Context, id, checked string) error
}

// workerSteps reads the steps of a side Bot's message. The messages'
// daemon is it.
type workerSteps interface {
	Steps(ctx context.Context, bot, id string, after int64) (message.StepChanges, error)
}

// WorkerRuns is what WorkerActs does through, as worker.Service does.
type WorkerRuns interface {
	Read(ctx context.Context, id string) (worker.Detail, error)
	Stop(ctx context.Context, id string, by worker.Why) (worker.Worker, error)
	StopAll(ctx context.Context, bot, chat string, by worker.Why) error
	Left(ctx context.Context, id string) (worker.Unsaved, error)
	DeleteFiles(ctx context.Context, id, checked string) error
	DeleteUnread(ctx context.Context, id string) error
}

// ErrFilesChanged is a folder that is no longer as the owner saw it. The
// page reads what is left again and asks anew.
var ErrFilesChanged = errorx.NewWithCode(errorx.KindFailedPrecondition, "worker.files_changed",
	"the worker's files are not as they were looked at", nil)

// WorkerLeft is what a dismissed worker's folder holds that is nowhere
// else.
type WorkerLeft struct {
	// Unknown says that not all of it could be looked at, so that Bytes
	// and the names may fall short.
	Unknown   bool              `json:"unknown"`
	Bytes     int64             `json:"bytes"`
	Files     []string          `json:"files"`
	MoreFiles bool              `json:"moreFiles"`
	Clones    []WorkerLeftClone `json:"clones"`
	// Checked is given back to delete the folder, and empty where its
	// contents could not be checked.
	Checked string `json:"checked"`
}

// WorkerLeftClone is one repository of the folder, and why it is not
// proved to be saved.
type WorkerLeftClone struct {
	Path       string   `json:"path"`
	Reasons    []string `json:"reasons"`
	Unreadable bool     `json:"unreadable"`
}

// NewWorkerRuns returns the workers' service over what db keeps, their
// side Bots and folders in daemon, with what secrets gives them, what
// messages says of their leads, and their turns told to garam by runs.
// now is the clock messages keeps time by: a chat's deletion dismisses
// the workers started by when it was asked for. narrow takes from a side Bot, once declared, what its lead's
// organization refuses; nil narrows none.
// The app holds one, since its Run and a stop share one lock.
func NewWorkerRuns(
	db *sql.DB, daemon *place.Client, secrets secret.Service, messages message.Service, runs worker.Runs,
	errands func() int, changed func(), narrow func(ctx context.Context, bot, side string) error, now func() time.Time,
) *worker.Service {
	leads := workerLeads{bots: daemon.Bots, isolation: daemon.Isolation, switched: messages.StopSwitch, spent: secrets.Spent, now: now}
	var kept worker.Repository = workersqlite.New(db)
	if changed != nil {
		kept = changingWorkers{Repository: kept, changed: changed}
	}
	var sides worker.Daemon = workerdaemon.New(daemon, "")
	if narrow != nil {
		sides = narrowedWorkers{Daemon: sides, narrow: narrow}
	}
	return worker.NewService(kept, sides, errandKeys{secrets: secrets},
		workerBusy{messages: messages, errands: errands}, leads, workerdaemon.NewFolders(daemon), workerChats{messages: messages}, now, worker.WithRuns(runs))
}

// narrowedWorkers narrows each side Bot as it is declared. One that
// cannot be narrowed is given no turn.
type narrowedWorkers struct {
	worker.Daemon
	narrow func(ctx context.Context, bot, side string) error
}

// Declare implements worker.Daemon.
func (n narrowedWorkers) Declare(ctx context.Context, w worker.Worker) error {
	if err := n.Daemon.Declare(ctx, w); err != nil {
		return err
	}
	return errorx.Wrap(n.narrow(ctx, w.Bot, w.SideBot), "narrow a worker's egress")
}

// NewWorkerActs returns the WorkerActs over runs, sending by chats, and
// calling changed after each change. Steps are read of steps, and open
// opens the folders of the Bot named.
func NewWorkerActs(
	runs WorkerRuns, chats *MessageService, steps workerSteps, changed func(),
	open func(ctx context.Context, bot string) error,
) WorkerActs {
	return workerActs{runs: runs, chats: chats, steps: steps, changed: changed, open: open}
}

type workerActs struct {
	runs    WorkerRuns
	chats   *MessageService
	steps   workerSteps
	changed func()
	open    func(ctx context.Context, bot string) error
}

// OpenFolder implements WorkerActs. Only a dismissed worker's folder is
// kept, and the page names no folder.
func (a workerActs) OpenFolder(ctx context.Context, id string) error {
	d, err := a.runs.Read(ctx, id)
	if err != nil {
		return err
	}
	if d.Kept == nil {
		return errorx.Wrap(worker.ErrState, "no files are kept of the worker")
	}
	return a.open(ctx, d.SideBot)
}

// Steps implements WorkerActs. The daemon holds them while it holds the
// worker's Bot: one deleted since has none. As a chat's, they are read
// for an open conversation alone.
func (a workerActs) Steps(ctx context.Context, id string) ([]message.Step, error) {
	d, err := a.runs.Read(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := a.chats.open(d.Bot); err != nil {
		return nil, err
	}
	out := []message.Step{}
	for _, t := range d.Turns {
		if t.Began.IsZero() {
			continue
		}
		changes, err := a.steps.Steps(ctx, d.SideBot, t.ID, 0)
		if errors.Is(err, message.ErrGone) {
			break
		}
		if err != nil {
			return nil, err
		}
		// A step's ID is its message's own, and a worker has a message
		// per turn.
		for _, step := range changes.Steps {
			step.ID = t.ID + "/" + step.ID
			if step.Parent != "" {
				step.Parent = t.ID + "/" + step.Parent
			}
			out = append(out, step)
		}
	}
	return out, nil
}

// Stop implements WorkerActs.
func (a workerActs) Stop(ctx context.Context, id string) error {
	defer a.changed()
	_, err := a.runs.Stop(ctx, id, worker.WhyByPerson)
	return err
}

// StopAll implements WorkerActs.
func (a workerActs) StopAll(ctx context.Context, bot, chat string) error {
	// Some may have stopped where others failed.
	defer a.changed()
	return a.runs.StopAll(ctx, bot, chat, worker.WhyByPerson)
}

// SendAbout implements WorkerActs.
func (a workerActs) SendAbout(ctx context.Context, id, body, repliedTo string) (message.Message, error) {
	d, err := a.runs.Read(ctx, id)
	if err != nil {
		return message.Message{}, err
	}
	return a.chats.chat(ctx, message.Draft{
		Recipient: d.Bot, Body: body, RepliedTo: repliedTo, AboutWorker: id, Here: true,
	})
}

// Left implements WorkerActs. A folder that cannot be checked is
// unknown, not an error, so that the owner can still delete it.
func (a workerActs) Left(ctx context.Context, id string) (WorkerLeft, error) {
	u, err := a.runs.Left(ctx, id)
	if errors.Is(err, worker.ErrState) {
		return WorkerLeft{}, err
	}
	out := WorkerLeft{Unknown: true, Files: []string{}, Clones: []WorkerLeftClone{}}
	if err != nil {
		slog.WarnContext(ctx, "what a worker left was not checked", "worker", id, "error", err)
		return out, nil
	}
	out.Unknown, out.Bytes, out.MoreFiles, out.Checked = u.Unreadable, u.Bytes, u.More, u.Checked
	out.Files = append(out.Files, u.Files...)
	for _, c := range u.Clones {
		out.Unknown = out.Unknown || c.Unreadable
		out.Clones = append(out.Clones, WorkerLeftClone{
			Path: c.Path, Reasons: append([]string{}, c.Reasons...), Unreadable: c.Unreadable,
		})
	}
	return out, nil
}

// DeleteFiles implements WorkerActs.
func (a workerActs) DeleteFiles(ctx context.Context, id, checked string) error {
	defer a.changed()
	var err error
	if checked == "" {
		err = a.runs.DeleteUnread(ctx, id)
	} else {
		err = a.runs.DeleteFiles(ctx, id, checked)
	}
	// The folder changed, or can be read after all.
	if errors.Is(err, worker.ErrState) || errors.Is(err, place.ErrFolderChanged) {
		return errors.Join(ErrFilesChanged, err)
	}
	return err
}

// WorkerView is one worker of a chat.
type WorkerView struct {
	// WorkID is the message of the lead's turn that started it, which
	// message.Work names that turn's work by.
	WorkID string `json:"workId"`
	ID     string `json:"id"`
	Bot    string `json:"bot"`
	Chat   string `json:"chat"`
	Name   string `json:"name"`
	// Work is the work as it was given.
	Work  string       `json:"work"`
	Model string       `json:"model,omitempty"`
	State worker.State `json:"state"`
	// Why is what a waiting worker waits for, why it failed, or who
	// stopped or dismissed it. A failure may say it in words of its own.
	Why worker.Why `json:"why,omitempty"`
	// Until is when a usage limit ends, absent where that is not known.
	Until *time.Time `json:"until,omitempty"`
	// Since is when it came to stand so.
	Since   time.Time `json:"since"`
	Created time.Time `json:"created"`
	// Given is what it was handed, by name.
	Given []WorkerGiven `json:"given"`
	// KeptBytes is the size of the files its dismissal left, absent where
	// it left none.
	KeptBytes *int64 `json:"keptBytes,omitempty"`
	// Unread says that KeptBytes is not the size of anything: no check of
	// the files has answered.
	Unread bool `json:"unread,omitempty"`
	// WorkedMS is how long its turns ran that run no more, and
	// RunningSince when the one that runs began.
	WorkedMS     int64      `json:"workedMs"`
	RunningSince *time.Time `json:"runningSince,omitempty"`
	// Removes is when a kept folder that holds only files outside its
	// repositories is removed, absent where no such file was found.
	Removes *time.Time `json:"removes,omitempty"`
}

// WorkerGiven is a secret, a connector or a connection a worker was
// handed.
type WorkerGiven struct {
	Kind worker.ItemKind `json:"kind"`
	Name string          `json:"name"`
}

// WorkerDetail is a worker with what it asked and answered.
type WorkerDetail struct {
	WorkerView
	// Result is what its last ended turn said.
	Result    string           `json:"result,omitempty"`
	Questions []WorkerQuestion `json:"questions"`
}

// WorkerQuestion is what a worker asked its lead, with the answer once
// there is one.
type WorkerQuestion struct {
	Text     string     `json:"text"`
	Asked    time.Time  `json:"asked"`
	Answer   string     `json:"answer,omitempty"`
	Answered *time.Time `json:"answered,omitempty"`
}

// WorkerService is the workers of the owner's bots, as the page shows
// them (ADR-0505 decision 23). No value of a secret is in any of it.
type WorkerService struct {
	workers Workers
	acts    WorkerActs
	on      bool
}

// NewWorkerService returns the service over workers and what is done
// about them. on says that this app lets bots start workers.
func NewWorkerService(workers Workers, acts WorkerActs, on bool) *WorkerService {
	return &WorkerService{workers: workers, acts: acts, on: on}
}

// WorkersOn says whether this app lets bots start workers, which the
// page shows nothing of workers without.
func (s *WorkerService) WorkersOn() bool { return s.on }

// Workers answers the workers of the bot's chat, the oldest first. The
// first chat's ID is the bot's.
func (s *WorkerService) Workers(ctx context.Context, bot, chat string) ([]WorkerView, error) {
	held, err := s.workers.List(ctx, bot, chat)
	if err != nil {
		return nil, err
	}
	return s.views(ctx, held)
}

// KeptWorkers answers the bot's workers whose files are still kept, of
// every chat, the oldest first.
func (s *WorkerService) KeptWorkers(ctx context.Context, bot string) ([]WorkerView, error) {
	held, err := s.workers.Kept(ctx, bot)
	if err != nil {
		return nil, err
	}
	return s.views(ctx, held)
}

// Worker answers the worker id.
func (s *WorkerService) Worker(ctx context.Context, id string) (WorkerDetail, error) {
	d, err := s.workers.Read(ctx, id)
	if err != nil {
		return WorkerDetail{}, err
	}
	out := WorkerDetail{WorkerView: workerView(d.Worker, d.Turns), Questions: make([]WorkerQuestion, 0, len(d.Questions))}
	// The turns are the first queued first, so the last result stays.
	for _, t := range d.Turns {
		if t.State == worker.TurnEnded {
			out.Result = t.Result
		}
	}
	for _, q := range d.Questions {
		view := WorkerQuestion{Text: q.Text, Asked: q.Asked, Answer: q.Answer}
		if !q.Answered.IsZero() {
			view.Answered = &q.Answered
		}
		out.Questions = append(out.Questions, view)
	}
	return out, nil
}

// WorkerSteps answers the steps of the worker's turns, as WorkSteps does
// of a chat's work.
func (s *WorkerService) WorkerSteps(ctx context.Context, id string) ([]message.Step, error) {
	return s.acts.Steps(ctx, id)
}

// WorkingWorkers answers how many workers of each bot are at work. A
// bot whose workers alone work is not itself working.
func (s *WorkerService) WorkingWorkers(ctx context.Context) (map[string]int, error) {
	return s.workers.Working(ctx)
}

// StopWorker ends the worker's turns. Its files stay.
func (s *WorkerService) StopWorker(ctx context.Context, id string) error {
	return s.acts.Stop(ctx, id)
}

// StopWorkers ends the turns of every worker of the bot's chat. The
// lead is not stopped.
func (s *WorkerService) StopWorkers(ctx context.Context, bot, chat string) error {
	return s.acts.StopAll(ctx, bot, chat)
}

// SendAboutWorker sends the owner's words about the worker to its
// lead's chat, answering the message as MessageService.SendMessage
// does.
func (s *WorkerService) SendAboutWorker(ctx context.Context, id, body, repliedTo string) (message.Message, error) {
	return s.acts.SendAbout(ctx, id, body, repliedTo)
}

// WorkerLeft answers what the dismissed worker's folder holds, which
// the owner is shown before deleting it.
func (s *WorkerService) WorkerLeft(ctx context.Context, id string) (WorkerLeft, error) {
	return s.acts.Left(ctx, id)
}

// OpenWorkerFolder opens the folder kept of the dismissed worker.
func (s *WorkerService) OpenWorkerFolder(ctx context.Context, id string) error {
	return s.acts.OpenFolder(ctx, id)
}

// DeleteWorkerFiles removes the files kept of the worker, as WorkerLeft
// answered them under checked. It fails with worker.files_changed where
// they are not so any longer.
func (s *WorkerService) DeleteWorkerFiles(ctx context.Context, id, checked string) error {
	return s.acts.DeleteFiles(ctx, id, checked)
}

func (s *WorkerService) views(ctx context.Context, held []worker.Worker) ([]WorkerView, error) {
	views := make([]WorkerView, 0, len(held))
	for _, w := range held {
		turns, err := s.workers.Turns(ctx, w.ID)
		if err != nil {
			return nil, err
		}
		views = append(views, workerView(w, turns))
	}
	return views, nil
}

func workerView(w worker.Worker, turns []worker.Turn) WorkerView {
	v := WorkerView{
		ID: w.ID, Bot: w.Bot, Chat: w.Chat, Name: w.Name, Work: w.Work, Model: w.Model, WorkID: w.StartedBy,
		State: w.State, Why: w.Why, Since: w.Since, Created: w.Created,
		Given: make([]WorkerGiven, 0, len(w.Given)), KeptBytes: w.Kept, Unread: w.Unread,
	}
	if !w.Until.IsZero() {
		v.Until = &w.Until
	}
	if until := w.LooseUntil(); !until.IsZero() {
		v.Removes = &until
	}
	for _, i := range w.Given {
		v.Given = append(v.Given, WorkerGiven{Kind: i.Kind, Name: i.Name})
	}
	var worked time.Duration
	for _, t := range turns {
		worked += t.Ran
		switch {
		case t.State == worker.TurnGiven && !t.Began.IsZero():
			v.RunningSince = &t.Began
		case t.State == worker.TurnEnded && !t.Began.IsZero():
			worked += t.Ended.Sub(t.Began)
		}
	}
	v.WorkedMS = worked.Milliseconds()
	return v
}
