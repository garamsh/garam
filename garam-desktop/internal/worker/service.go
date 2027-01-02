package worker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// keepFor bounds what is kept once the daemon has done its part, which
// the caller's end does not cut short.
const keepFor = 30 * time.Second

// detached is ctx for what has to be kept after the daemon has acted.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), keepFor)
}

// Draft is a worker to be started.
type Draft struct {
	Bot       string
	Chat      string
	Name      string
	Work      string
	Model     string
	StartedBy string
	Beginner  Beginner
	Marks     message.Marks
	Isolation string
	SplitFrom string
	Given     []Item
	// Clones are the repositories of the lead's to copy, by folder,
	// name and branch.
	Clones []Clone
}

// Detail is a worker with its turns and what it asked.
type Detail struct {
	Worker
	Turns     []Turn
	Questions []Question
}

// Reader reads the workers and changes none.
type Reader struct{ repository Repository }

// NewReader returns the Reader of what repository keeps.
func NewReader(repository Repository) *Reader { return &Reader{repository: repository} }

// SideBots answers the names of the side Bots the workers' records have,
// of dismissed workers and of those still being copied into too. A
// worker's record is kept before its side Bot is made.
func (s *Reader) SideBots(ctx context.Context) ([]string, error) {
	all, err := s.repository.Workers(ctx, "")
	if err != nil {
		return nil, err
	}
	names := make([]string, len(all))
	for i, w := range all {
		names[i] = w.SideBot
	}
	return names, nil
}

// Read answers the worker with its turns and questions.
func (s *Reader) Read(ctx context.Context, id string) (Detail, error) {
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Worker: w}
	if d.Turns, err = s.repository.Turns(ctx, id); err != nil {
		return Detail{}, err
	}
	d.Questions, err = s.repository.Questions(ctx, id)
	return d, err
}

// List answers the workers of the bot's chat, the oldest first.
func (s *Reader) List(ctx context.Context, bot, chat string) ([]Worker, error) {
	all, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return nil, err
	}
	var of []Worker
	for _, w := range all {
		if w.Chat == chat {
			of = append(of, w)
		}
	}
	return of, nil
}

// Turns answers the worker's turns, the first queued first.
func (s *Reader) Turns(ctx context.Context, id string) ([]Turn, error) {
	return s.repository.Turns(ctx, id)
}

// Kept answers the bot's workers whose files are still kept, the oldest
// first.
func (s *Reader) Kept(ctx context.Context, bot string) ([]Worker, error) {
	all, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(w Worker) bool { return w.Kept == nil }), nil
}

// Working answers how many workers of each bot are at work.
func (s *Reader) Working(ctx context.Context) (map[string]int, error) {
	all, err := s.repository.Workers(ctx, "")
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	for _, w := range all {
		if w.State == StateWorking {
			at[w.Bot]++
		}
	}
	return at, nil
}

// Service starts, speaks to, stops and dismisses workers, and gives
// their turns as there is room. Who may do which is not asked here.
type Service struct {
	Reader

	daemon  Daemon
	sides   Sides
	busy    Busy
	leads   Leads
	folders Folders
	chats   Chats
	now     func() time.Time
	touch   chan struct{}
	// runs is WithRuns's, nil for none.
	runs Runs
	// ready puts the tools of a side Bot for a turn of its.
	ready func(ctx context.Context, sideBot, turn string) error

	// mu holds one change at a time, a round of the loop among them, so
	// that none gives a turn another is stopping.
	mu sync.Mutex
	// followed says that the side Bots were given what they hold since
	// the app started.
	followed bool
	// served orders the leads by the last turn each was given.
	served map[string]int
	begun  int
	// signedOut holds when a turn last found nobody signed in to garam.
	signedOut map[string]time.Time

	// taking are the workers that are being taken from, which are given no
	// turn meanwhile.
	taking map[string]bool

	// heldChats counts, by chat, the HoldChat not yet released.
	heldChats map[string]int

	// copying are the workers whose copies this process is to make. One
	// that is owed copies and is not here was left by an earlier process,
	// or failed.
	copying   map[string]*copying
	copyTouch chan struct{}
	// slots bounds the copies made at once in the whole app.
	slots chan struct{}
	// unmade holds why a stopped worker got no copies, until it is told
	// more.
	unmade map[string]string
	// cleared are the workers that got no copies whose folder is removed,
	// and retries those whose removal failed.
	cleared map[string]bool
	retries map[string]retry
	// holds counts, by lead, the HoldBots not yet released.
	holds map[string]int

	// files holds one use of each worker's folder at a time. One is
	// taken before mu and never while mu is held.
	files map[string]chan struct{}
	// due is when a kept folder is looked at again. dueMu is held for
	// due and files alone.
	due   map[string]time.Time
	dueMu sync.Mutex
}

// ReadyBy has ready put a worker's tools before each turn of its is
// given. It is called before Run: without it no worker is listed a tool,
// its ask of its lead neither.
func (s *Service) ReadyBy(ready func(ctx context.Context, sideBot, turn string) error) {
	s.ready = ready
}

// NewService returns the Service over its parts, telling time by now.
func NewService(repository Repository, daemon Daemon, sides Sides, busy Busy, leads Leads, folders Folders, chats Chats, now func() time.Time, opts ...Option) *Service {
	s := &Service{
		Reader: Reader{repository: repository}, daemon: daemon, sides: sides, busy: busy, leads: leads, folders: folders,
		chats: chats, now: now,
		touch: make(chan struct{}, 1), served: map[string]int{}, signedOut: map[string]time.Time{},
		due: map[string]time.Time{}, taking: map[string]bool{}, holds: map[string]int{}, heldChats: map[string]int{}, files: map[string]chan struct{}{},
		copying: map[string]*copying{}, copyTouch: make(chan struct{}, 1), slots: make(chan struct{}, copiesAtOnce),
		unmade: map[string]string{}, cleared: map[string]bool{}, retries: map[string]retry{},
	}
	for _, o := range opts {
		o(s)
	}
	if s.runs != nil {
		s.runs.ReadTurns(func(others message.RunTurns) message.RunTurns { return runTurns{workers: s, others: others} })
	}
	return s
}

// drawn is a random name after kind, which says nothing of the work.
func drawn(kind string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return kind + "-" + hex.EncodeToString(b)
}

func (s *Service) touched() {
	select {
	case s.touch <- struct{}{}:
	default:
	}
}

// Start keeps the worker with its work as its first turn, which waits
// for room, and for its copies, which are made after it answers.
func (s *Service) Start(ctx context.Context, d Draft) (Worker, error) {
	now := s.now()
	w := Worker{
		ID: drawn("w"), Bot: d.Bot, Chat: d.Chat, SideBot: drawn("worker"), Name: d.Name, Work: d.Work, Model: d.Model,
		Marks: d.Marks, StartedBy: d.StartedBy, Beginner: d.Beginner, Isolation: d.Isolation, SplitFrom: d.SplitFrom,
		Given: d.Given, Created: now, Clones: slices.Clone(d.Clones),
	}
	for i := range w.Clones {
		w.Clones[i].Base = ""
	}
	identities, err := s.leads.Identities(ctx)
	if err != nil {
		return Worker{}, errorx.Wrap(err, "read the bot a worker is started for")
	}
	identity, held := identities[d.Bot]
	if !held {
		return Worker{}, ErrLeadChanged
	}
	w.LeadIdentity = identity
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.heldChats[d.Chat] > 0 {
		return Worker{}, ErrHeld
	}
	if err := s.mayStartNow(ctx, d.Bot); err != nil {
		return Worker{}, err
	}
	// A call may arrive after the chat it was made in was deleted.
	said, err := s.chats.Said(ctx, d.StartedBy)
	if err != nil {
		return Worker{}, errorx.Wrap(err, "read what a worker is started from")
	}
	if !said {
		return Worker{}, errorx.Wrap(ErrState, "what the worker is started from was deleted")
	}
	// A switch or a deletion may have begun and ended since the bot was
	// read, which no hold says any more.
	if err := s.stands(ctx, w); err != nil {
		return Worker{}, err
	}
	if err := s.repository.Create(ctx, w, Turn{ID: drawn("turn"), Worker: w.ID, Words: d.Work, Queued: now}); err != nil {
		return Worker{}, err
	}
	if w.Uncopied() {
		s.copying[w.ID] = &copying{bot: w.Bot}
		s.touchCopies()
	}
	s.touched()
	return s.repository.Worker(ctx, w.ID)
}

// stands answers ErrLeadChanged unless w's lead is still the bot that
// started it, isolated as it was then.
func (s *Service) stands(ctx context.Context, w Worker) error {
	identities, err := s.leads.Identities(ctx)
	if err != nil {
		return errorx.Wrap(err, "read the bot a worker is started for")
	}
	if identity, held := identities[w.Bot]; !held || identity != w.LeadIdentity {
		return ErrLeadChanged
	}
	isolation, err := s.leads.Isolation(ctx, w.Bot)
	if err != nil {
		return errorx.Wrap(err, "read how the bot's isolation stands")
	}
	if isolation != w.Isolation {
		return ErrLeadChanged
	}
	return nil
}

func (s *Service) mayStartNow(ctx context.Context, bot string) error {
	if s.holds[bot] > 0 {
		return ErrHeld
	}
	held, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return err
	}
	return mayStart(held, s.now())
}

// Tell queues words for the worker, which answer what it asked.
func (s *Service) Tell(ctx context.Context, id, words string) (Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.repository.QueueTurn(ctx, Turn{ID: drawn("turn"), Worker: id, Words: words, Queued: s.now()})
	if err == nil && s.copying[id] != nil {
		// It waits for its copies and not for room.
		w, err = s.repository.Apply(ctx, id, Event{Kind: EventHeld, Why: WhyCopying}, s.now())
	}
	s.touched()
	return w, err
}

// Stop ends the worker's turn and what was queued for it. Its files
// stay.
func (s *Service) Stop(ctx context.Context, id string, by Why) (Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.end(ctx, id, Event{Kind: EventStopped, Why: by})
}

// StopAll stops every worker of the bot's chat.
func (s *Service) StopAll(ctx context.Context, bot, chat string, by Why) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return err
	}
	var failed []error
	for _, w := range all {
		if w.Chat != chat || w.State == StateDismissed {
			continue
		}
		if _, err := s.end(ctx, w.ID, Event{Kind: EventStopped, Why: by}); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// Dismiss ends the worker: what it holds is cut, its side Bot is
// stopped, and its folder is deleted only where that is proved to lose
// nothing.
func (s *Service) Dismiss(ctx context.Context, id string, by Why) (Worker, error) {
	return s.dismiss(ctx, id, by)
}

// dismiss answers the worker with an error where it stands dismissed and
// something after that failed.
func (s *Service) dismiss(ctx context.Context, id string, by Why) (Worker, error) {
	// Dismissed is kept before the folder is looked at: no turn of it is
	// given from here on.
	w, err := s.endDismissed(ctx, id, by)
	if w.State == StateDismissed {
		s.stopCopying(id)
	}
	if err != nil {
		return w, err
	}
	left, err := s.settle(ctx, id, true)
	if err != nil {
		return w, err
	}
	w, err = s.repository.Worker(ctx, id)
	w.Left = left
	return w, err
}

func (s *Service) endDismissed(ctx context.Context, id string, by Why) (Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Read in the same hold of mu that ends the worker: no words come
	// in between.
	if by == WhyIdle {
		w, err := s.repository.Worker(ctx, id)
		if err != nil {
			return Worker{}, err
		}
		idle, err := s.idle(ctx, w)
		if err != nil {
			return Worker{}, err
		}
		if !idle {
			return Worker{}, errNotIdle
		}
	}
	return s.end(ctx, id, Event{Kind: EventDismissed, Why: by})
}

// end has the daemon end the worker's turns before it keeps e, so that
// no worker reads as ended while a process of it runs.
func (s *Service) end(ctx context.Context, id string, e Event) (Worker, error) {
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return Worker{}, err
	}
	if _, err := Next(w.Status, e, s.now()); err != nil {
		return Worker{}, errorx.Wrap(err, "end a worker")
	}
	turns, err := s.repository.Turns(ctx, id)
	if err != nil {
		return Worker{}, err
	}
	// A queued turn may have been given before, and wait at the daemon.
	var open []string
	for _, t := range turns {
		if t.State == TurnQueued || t.State == TurnGiven {
			open = append(open, t.ID)
		}
	}
	if err := s.daemon.End(ctx, w.SideBot, open); err != nil {
		return Worker{}, errorx.Wrap(err, "stop a worker's bot")
	}
	// The bot is stopped: what it holds has to follow, whoever stops
	// waiting for this.
	ctx, cancel := detached(ctx)
	defer cancel()
	if w, err = s.repository.Apply(ctx, id, e, s.now()); err != nil {
		return Worker{}, err
	}
	s.touched()
	return w, s.refollow(ctx)
}

// Holds says whether sideBot is a worker's Bot.
func (s *Service) Holds(ctx context.Context, sideBot string) (bool, error) {
	_, found, err := s.repository.BySideBot(ctx, sideBot)
	return found, err
}

// InTurn answers the worker whose Bot sideBot is, where turn is the turn
// it has in hand, and else ErrState.
func (s *Service) InTurn(ctx context.Context, sideBot, turn string) (Worker, error) {
	w, found, err := s.repository.BySideBot(ctx, sideBot)
	if err != nil {
		return Worker{}, err
	}
	if !found {
		return Worker{}, ErrUnknown
	}
	turns, err := s.repository.Turns(ctx, w.ID)
	if err != nil {
		return Worker{}, err
	}
	for _, t := range turns {
		if t.ID == turn && t.State == TurnGiven {
			return w, nil
		}
	}
	return Worker{}, errorx.Wrap(ErrState, "the worker has no such turn in hand")
}

// Ask keeps a question of the worker's turn in hand to its lead. The
// worker stands as asking once the turn ends.
func (s *Service) Ask(ctx context.Context, sideBot, turn, question string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.InTurn(ctx, sideBot, turn)
	if err != nil {
		return err
	}
	asked, err := s.repository.Questions(ctx, w.ID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(asked, func(q Question) bool { return q.Turn == turn }) {
		return ErrAsked
	}
	return s.repository.Ask(ctx, Question{ID: drawn("q"), Worker: w.ID, Turn: turn, Text: question, Asked: s.now()})
}

// Mark adds marks of outside words to the worker's. None is taken away.
// Where it fails, the words may not come into the turn in hand: garam is
// told of them first.
func (s *Service) Mark(ctx context.Context, id string, marks message.Marks) error {
	bot, turn, err := s.mark(ctx, id, marks)
	if err != nil || turn == "" || s.runs == nil || !marks.Outside() {
		return err
	}
	// Not under mu: a run that garam stops stops the worker.
	return s.runs.Outside(ctx, bot, turn)
}

// mark keeps the marks and answers the worker's lead with the turn in
// hand, empty for none.
func (s *Service) mark(ctx context.Context, id string, marks message.Marks) (bot, turn string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.repository.Mark(ctx, id, marks); err != nil {
		return "", "", err
	}
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return "", "", err
	}
	turns, err := s.repository.Turns(ctx, id)
	for _, t := range turns {
		if t.State == TurnGiven {
			turn = t.ID
		}
	}
	return w.Bot, turn, err
}
