package app

import (
	"context"
	"database/sql"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	workerdaemon "github.com/garamsh/garam/garam-desktop/internal/worker/daemon"
	workersqlite "github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
)

// WorkersChanged is the event that says to read the workers again.
const WorkersChanged = "workers-changed"

// Workers reads the workers, as worker.Reader does.
type Workers interface {
	Read(ctx context.Context, id string) (worker.Detail, error)
	List(ctx context.Context, bot, chat string) ([]worker.Worker, error)
	Turns(ctx context.Context, id string) ([]worker.Turn, error)
	Kept(ctx context.Context, bot string) ([]worker.Worker, error)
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
	// DeleteFiles removes the files kept of the worker id.
	DeleteFiles(ctx context.Context, id string) error
}

// WorkerRuns is what WorkerActs does through, as worker.Service does.
type WorkerRuns interface {
	Read(ctx context.Context, id string) (worker.Detail, error)
	Stop(ctx context.Context, id string, by worker.Why) (worker.Worker, error)
	StopAll(ctx context.Context, bot, chat string, by worker.Why) error
	DeleteFiles(ctx context.Context, id string) error
}

// NewWorkerRuns returns the workers' service over what db keeps, their
// side Bots in daemon with what secrets gives them. It only stops and
// deletes: it has nothing to give a turn by, and its Run is not called.
func NewWorkerRuns(db *sql.DB, daemon *place.Client, secrets secret.Service) *worker.Service {
	return worker.NewService(workersqlite.New(db), workerdaemon.New(daemon, ""), errandKeys{secrets: secrets},
		nil, nil, time.Now)
}

// NewWorkerActs returns the WorkerActs over runs, sending by chats, and
// calling changed after each change.
func NewWorkerActs(runs WorkerRuns, chats *MessageService, changed func()) WorkerActs {
	return workerActs{runs: runs, chats: chats, changed: changed}
}

type workerActs struct {
	runs    WorkerRuns
	chats   *MessageService
	changed func()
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

// DeleteFiles implements WorkerActs.
func (a workerActs) DeleteFiles(ctx context.Context, id string) error {
	defer a.changed()
	return a.runs.DeleteFiles(ctx, id)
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
	// WorkedMS is how long its turns ran that run no more, and
	// RunningSince when the one that runs began.
	WorkedMS     int64      `json:"workedMs"`
	RunningSince *time.Time `json:"runningSince,omitempty"`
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

// DeleteWorkerFiles removes the files kept of the worker.
func (s *WorkerService) DeleteWorkerFiles(ctx context.Context, id string) error {
	return s.acts.DeleteFiles(ctx, id)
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
		Given: make([]WorkerGiven, 0, len(w.Given)), KeptBytes: w.Kept,
	}
	if !w.Until.IsZero() {
		v.Until = &w.Until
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
