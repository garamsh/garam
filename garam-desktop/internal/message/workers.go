package message

import (
	"cmp"
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// WorkerWakes is how many wakes of a lead by its workers a chat has since
// the owner last wrote in it (ADR-0505 decision 11).
const WorkerWakes = 200

// BeginnerKind is who began a turn (ADR-0505 decision 8).
type BeginnerKind string

// The beginners of a turn.
const (
	BeginnerOwner      BeginnerKind = "owner"
	BeginnerAutomation BeginnerKind = "automation"
	BeginnerBot        BeginnerKind = "bot"
	// BeginnerGiven is work given inside an organization.
	BeginnerGiven BeginnerKind = "given"
)

// Beginner is a beginner. ID is the automation, the bot or the given
// work's conversation, and empty for the owner. The zero Beginner is of a
// turn that no one of them began, or more than one: it starts no worker,
// and of each it sees what any turn sees and may stop it (decision 8).
type Beginner struct {
	Kind BeginnerKind
	ID   string
}

// WorkerEvent is a turn of a worker that ended, or that a person stopped.
type WorkerEvent struct {
	Bot, Worker, Turn string
}

// WorkerTurns is what the workers of a bot ask of its turns.
type WorkerTurns interface {
	// TurnStands answers bot's task in hand as its use of workers is
	// judged, and ErrNoTask where it is not the one in hand.
	TurnStands(ctx context.Context, bot, task string) (TurnStands, error)
	// WorkerEnded has e wake the worker's lead, in time. A turn told of
	// before adds nothing.
	WorkerEnded(ctx context.Context, e WorkerEvent) error
	// WorkerRead keeps that bot was given how those turns of its workers
	// ended, so that none of them is yet to wake it, also where
	// WorkerEnded comes after it.
	WorkerRead(ctx context.Context, bot string, turns []string) error
	// WorkerWakesMade answers how many of WorkerWakes bot's chat had.
	WorkerWakesMade(ctx context.Context, bot, chat string) (int, error)
}

// TurnStands is a turn in hand as its use of workers is judged (ADR-0505
// decisions 8 and 17).
type TurnStands struct {
	// Chat is the chat it is a turn of. The first chat's ID is the bot's.
	Chat     string
	Beginner Beginner
	// OnlyOwner says that garam answered that the bot's owner alone asked
	// for the given work it is of. It is false for any other turn.
	OnlyOwner bool
	// Marks are all it bears, those it began with among them.
	Marks Marks
	// Workers are the workers it is a wake by, empty for any other turn.
	Workers []string
	// WorkersMark says that the outside mark it bears is that of the one
	// worker it is a wake by, and that it took none since. Words of that
	// worker that bear no more than Marks are not to mark it again.
	WorkersMark bool
	// Restricted says it is a request from outside, which has no worker.
	Restricted bool
	// Isolation is how the bot's isolation stood as it was given, where
	// IsolationKnown says that is kept.
	Isolation      string
	IsolationKnown bool
}

// TurnStands implements Service.
func (s *service) TurnStands(ctx context.Context, bot, task string) (TurnStands, error) {
	running, err := s.inHand(ctx, bot, task, "use a worker")
	if err != nil {
		return TurnStands{}, err
	}
	m := running.Message
	stands := TurnStands{
		Chat: cmp.Or(m.Chat, bot), Beginner: m.beginner(), Marks: running.Sends(), Restricted: m.Outside != "",
		Isolation: running.Under, IsolationKnown: running.UnderKept,
	}
	if work := m.given(); work != nil {
		stands.OnlyOwner = work.OnlyOwner
	}
	if by := m.byWorkers(); by != nil {
		for _, w := range by.Ended {
			stands.Workers = append(stands.Workers, w.ID)
		}
		stands.WorkersMark = by.TheirMark && !running.Marks.Outside()
	}
	return stands, nil
}

// WorkerEnded implements Service.
func (s *service) WorkerEnded(ctx context.Context, e WorkerEvent) error {
	return s.repository.AddWorkerEvent(ctx, e)
}

// WorkerRead implements Service.
func (s *service) WorkerRead(ctx context.Context, bot string, turns []string) error {
	return s.repository.SeenWorker(ctx, bot, turns)
}

// WorkerWakesMade implements Service.
func (s *service) WorkerWakesMade(ctx context.Context, bot, chat string) (int, error) {
	return s.repository.WorkerWakes(ctx, bot, chat)
}

// WokeWorkers is what a wake by workers was for.
type WokeWorkers struct {
	Ended []WokeWorker `json:"ended"`
	// TheirMark says that its outside mark is its one worker's.
	TheirMark bool `json:"theirMark,omitempty"`
	// From is the turn whose conversation it goes on in.
	From string `json:"from"`
	// SplitFrom is the run of given work its workers' runs are split
	// from, which its own is split from too.
	SplitFrom string `json:"splitFrom,omitempty"`
}

// WokeWorker is one worker of such a wake, by its ID and its name as it
// was, with the turn of it that ended and how.
type WokeWorker struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Turn string    `json:"turn"`
	How  WorkerEnd `json:"how"`
}

// WorkerEnd is how a turn of a worker ended.
type WorkerEnd string

// How a turn of a worker ends.
const (
	WorkerDone   WorkerEnd = "done"
	WorkerAsked  WorkerEnd = "asked"
	WorkerFailed WorkerEnd = "failed"
)

// byWorkers is what the wake m is for where workers woke, nil for every
// other message.
func (m Message) byWorkers() *WokeWorkers {
	if m.Woke == nil {
		return nil
	}
	return m.Woke.Workers
}

// beginner answers who began the turn of m. A wake holds who began what
// it is for, and no message that the hub sends in the owner's name is
// theirs.
func (m Message) beginner() Beginner {
	work := m.given()
	switch {
	case m.Outside != "":
		return Beginner{}
	// An answered call is begun as the turn that asked for it was.
	case m.byWorkers() != nil, work != nil && work.Owners:
		return m.Beginner
	case m.Automation != "":
		return Beginner{Kind: BeginnerAutomation, ID: m.Automation}
	case m.givenApart():
		id := work.Conversation
		if id == "" {
			id = m.ID
		}
		return Beginner{Kind: BeginnerGiven, ID: id}
	case m.Wake:
		return m.Beginner
	case m.turnOfChat() && m.Own:
		return Beginner{Kind: BeginnerOwner}
	}
	return Beginner{}
}

// beginner answers who began what e is, where m is the message it is of.
func (e WakeEvent) beginner() Beginner {
	switch {
	case !e.Due.IsZero():
		return e.Beginner
	case e.Sender == participant.OwnerID:
		return Beginner{Kind: BeginnerOwner}
	}
	return Beginner{Kind: BeginnerBot, ID: e.Sender}
}

// oneBeginner answers who began all of named, and the zero Beginner
// where that is more than one.
func oneBeginner(named []announced) Beginner {
	first := named[0].event.beginner()
	for _, a := range named[1:] {
		if a.event.beginner() != first {
			return Beginner{}
		}
	}
	return first
}

// SayIdle implements Service. The line is named by its worker, so that
// one said again is kept once, and it gives no task.
func (s *service) SayIdle(ctx context.Context, chat, worker, name string) error {
	m := s.message(KindChat, participant.OwnerID, chat,
		"[From garam, not the owner] Your worker "+name+" was dismissed: nobody had spoken to it for seven days.", "")
	m.ID, m.Chain = "idle-"+worker, "idle-"+worker
	if _, err := s.repository.Message(ctx, m.ID); !errors.Is(err, ErrUnknown) {
		return err
	}
	m.Wake, m.Woke = true, &Woke{Idle: name}
	return s.repository.Add(ctx, m, "")
}

// GivenTasks implements Service.
func (s *service) GivenTasks(ctx context.Context) (int, error) {
	return s.repository.GivenTasks(ctx)
}

// TaskBot implements Service.
func (s *service) TaskBot(ctx context.Context, id string) (string, string, error) {
	task, err := s.repository.Task(ctx, id)
	// The first chat's ID is the bot's, which a task in no chat counts as.
	return task.Bot, cmp.Or(task.Message.Chat, task.Bot), err
}
