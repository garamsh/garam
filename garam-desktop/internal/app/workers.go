package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// WorkersChanged is the event that says to read the workers again.
const WorkersChanged = "workers-changed"

// Workers reads the workers, as worker.Reader does.
type Workers interface {
	Read(ctx context.Context, id string) (worker.Detail, error)
	List(ctx context.Context, bot, chat string) ([]worker.Worker, error)
}

// WorkerService is the workers of the owner's bots, as the page shows
// them (ADR-0505 decision 23). No value of a secret is in any of it.
type WorkerService struct {
	workers Workers
	on      bool
}

// NewWorkerService returns the service over workers. on says that this
// app lets bots start workers.
func NewWorkerService(workers Workers, on bool) *WorkerService {
	return &WorkerService{workers: workers, on: on}
}

// WorkerView is one worker of a chat.
type WorkerView struct {
	ID   string `json:"id"`
	Bot  string `json:"bot"`
	Chat string `json:"chat"`
	Name string `json:"name"`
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
	// WorkedMS is how long its turns ran that run no more, and
	// RunningSince when the one that runs began.
	WorkedMS     int64      `json:"workedMs"`
	RunningSince *time.Time `json:"runningSince,omitempty"`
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
	views := make([]WorkerView, 0, len(held))
	for _, w := range held {
		views = append(views, workerView(w))
	}
	return views, nil
}

// Worker answers the worker id.
func (s *WorkerService) Worker(ctx context.Context, id string) (WorkerDetail, error) {
	d, err := s.workers.Read(ctx, id)
	if err != nil {
		return WorkerDetail{}, err
	}
	out := WorkerDetail{WorkerView: workerView(d.Worker), Questions: make([]WorkerQuestion, 0, len(d.Questions))}
	var worked time.Duration
	// The turns are the first queued first, so the last result stays.
	for _, t := range d.Turns {
		worked += t.Ran
		switch {
		case t.State == worker.TurnGiven && !t.Began.IsZero():
			out.RunningSince = &t.Began
		case t.State == worker.TurnEnded:
			if !t.Began.IsZero() {
				worked += t.Ended.Sub(t.Began)
			}
			out.Result = t.Result
		}
	}
	out.WorkedMS = worked.Milliseconds()
	for _, q := range d.Questions {
		view := WorkerQuestion{Text: q.Text, Asked: q.Asked, Answer: q.Answer}
		if !q.Answered.IsZero() {
			view.Answered = &q.Answered
		}
		out.Questions = append(out.Questions, view)
	}
	return out, nil
}

func workerView(w worker.Worker) WorkerView {
	v := WorkerView{
		ID: w.ID, Bot: w.Bot, Chat: w.Chat, Name: w.Name, Work: w.Work, Model: w.Model,
		State: w.State, Why: w.Why, Since: w.Since, Created: w.Created,
		Given: make([]WorkerGiven, 0, len(w.Given)), KeptBytes: w.Kept,
	}
	if !w.Until.IsZero() {
		v.Until = &w.Until
	}
	for _, i := range w.Given {
		v.Given = append(v.Given, WorkerGiven{Kind: i.Kind, Name: i.Name})
	}
	return v
}
