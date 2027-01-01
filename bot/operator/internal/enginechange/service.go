package enginechange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// ErrWait is a way not opened, since the bot's engine changes first. Its run has not begun, and garam hands its
// turn to the next process.
var ErrWait = errors.New("the bot's engine changes before its next run")

// Bot names a Bot by its namespace, its name and its UID.
type Bot struct {
	Namespace, Name, UID string
}

// Records keeps a text on each workspace.
type Records interface {
	// Record answers what is kept on the workspace, empty where nothing is, and false where there is no such
	// workspace.
	Record(ctx context.Context, workspace string) (text string, there bool, err error)
	// SetRecord keeps text on the workspace in place of was, and fails where that is not what it keeps.
	SetRecord(ctx context.Context, workspace, was, text string) error
}

// Live is a Bot as the API server holds it now.
type Live struct {
	// Engine is the one the Bot declares.
	Engine string
	// Generation is its declaration's, and Observed the generation whose Bot file its manager runs.
	Generation, Observed int64
	// Word is the engine the word is for, empty where there is none, and WordAt the generation it is of.
	Word   string
	WordAt int64
	// Version is what it was read at.
	Version string
}

// Words gives the manager the word, and takes it back.
type Words interface {
	// Live reads the Bot from the API server.
	Live(ctx context.Context, bot Bot) (Live, error)
	// SetWord writes the word for engine at the generation read, and takes it off where engine is empty. It
	// fails where the Bot is no longer as read.
	SetWord(ctx context.Context, bot Bot, read Live, engine string) error
}

// Bodies deletes what a bot's body is made of, and leaves its workspace.
type Bodies interface {
	DeleteBody(ctx context.Context, workspace string) error
}

// Config is what a Service is made from. All but Now and Log is required.
type Config struct {
	Records Records
	Words   Words
	Bodies  Bodies
	Now     func() time.Time
	Log     *slog.Logger
}

// Call is a call of a bot's process.
type Call struct {
	Workspace string
	Bot       Bot
	// Process is the process that calls, another one after each start, and Engine the one it runs on.
	Process string
	Engine  string
	// Declared is the engine the Bot declares.
	Declared string
}

// Service keeps each bot's runs, and says when its engine may change.
type Service struct {
	cfg Config

	mu sync.Mutex
	// turns let one call at a time change what is kept of a workspace, and seen is the process last kept of it.
	turns map[string]chan struct{}
	seen  map[string]process
}

type process struct{ engine, name string }

// New makes a Service.
func New(cfg Config) (*Service, error) {
	if cfg.Records == nil || cfg.Words == nil || cfg.Bodies == nil {
		return nil, errors.New("an engine's change needs the records, the word and the bodies")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}

	return &Service{cfg: cfg, turns: map[string]chan struct{}{}, seen: map[string]process{}}, nil
}

// Called takes note of the process that calls, before its call is served.
func (s *Service) Called(ctx context.Context, call Call) error {
	s.mu.Lock()
	known := s.seen[call.Workspace] == process{call.Engine, call.Process}
	s.mu.Unlock()
	if known {
		return nil
	}
	done, err := s.take(ctx, call.Workspace)
	if err != nil {
		return err
	}
	defer done()
	_, err = s.entered(ctx, call)

	return err
}

// Open takes note that the process opens way for run, garam's name of it, empty where it gave none, or keeps the
// way in hand open. ErrWait refuses one before whose run the engine changes.
func (s *Service) Open(ctx context.Context, call Call, way, run string) error {
	done, err := s.take(ctx, call.Workspace)
	if err != nil {
		return err
	}
	defer done()
	held, err := s.entered(ctx, call)
	if err != nil {
		return err
	}
	if !held.there {
		return fmt.Errorf("no workspace %s", call.Workspace)
	}
	if held.holds(way, run) {
		next := held.record
		if next.Way = way; run != "" {
			next.Run = run
		}

		return s.keep(ctx, call.Workspace, held, next)
	}
	if held.Next != "" {
		if held, err = s.follow(ctx, call, held); err != nil {
			return err
		}
		if held.Next != "" {
			return ErrWait
		}
	}
	next := held.between()
	if next.settled() && Waits(next.Engine, call.Declared) {
		if _, err := s.give(ctx, call, held, next); err != nil {
			return err
		}

		return ErrWait
	}

	return s.keep(ctx, call.Workspace, held, next.begun(way, run, s.cfg.Now()))
}

// Ended takes note that way has ended, and every way where it is empty.
func (s *Service) Ended(ctx context.Context, call Call, way string) error {
	done, err := s.take(ctx, call.Workspace)
	if err != nil {
		return err
	}
	defer done()
	held, err := s.entered(ctx, call)
	if err != nil || !held.there || way != "" && way != held.Way {
		return err
	}
	next := held.record
	next.Way = ""

	return s.keep(ctx, call.Workspace, held, next)
}

// Loose takes note that the process was given tokens of no way, by which a run may begin that opens none.
func (s *Service) Loose(ctx context.Context, call Call) error {
	done, err := s.take(ctx, call.Workspace)
	if err != nil {
		return err
	}
	defer done()
	held, err := s.entered(ctx, call)
	if err != nil || !held.there || held.Way != "" {
		return err
	}
	if held.Next != "" {
		return ErrWait
	}
	next := held.record
	next.Unused = false

	return s.keep(ctx, call.Workspace, held, next)
}

// Settle does for the workspace of bot what no call of its process waits for. declared is the engine the Bot
// declares, and word whether the word stands on it.
func (s *Service) Settle(ctx context.Context, workspace string, bot Bot, declared string, word bool) error {
	done, err := s.take(ctx, workspace)
	if err != nil {
		return err
	}
	defer done()
	held, err := s.read(ctx, workspace)
	if err != nil || held.Engine == "" {
		return err
	}
	call := Call{Workspace: workspace, Bot: bot, Engine: held.Engine, Declared: declared}
	switch {
	case held.Next != "":
		held, err = s.follow(ctx, call, held)
	case held.Unused && Waits(held.Engine, declared):
		// An engine that was given no run has no turn of its own.
		held, err = s.give(ctx, call, held, held.record)
	case word:
		err = s.takeBack(ctx, bot)
	}
	if err != nil || held.Next != "" || !held.Body || held.Engine == Body {
		return err
	}
	if err := s.cfg.Bodies.DeleteBody(ctx, workspace); err != nil {
		return err
	}
	next := held.record
	next.Body = false

	return s.keep(ctx, workspace, held, next)
}

// kept is a record as it is on its workspace.
type kept struct {
	record
	text  string
	there bool
}

func (s *Service) read(ctx context.Context, workspace string) (kept, error) {
	text, there, err := s.cfg.Records.Record(ctx, workspace)
	if err != nil || !there {
		return kept{}, err
	}
	held, err := parse(text)

	return kept{record: held, text: text, there: true}, err
}

// keep writes next over held, and nothing where they are the same.
func (s *Service) keep(ctx context.Context, workspace string, held kept, next record) error {
	_, err := s.change(ctx, workspace, held, next)

	return err
}

// change is keep, and answers the record as it is then.
func (s *Service) change(ctx context.Context, workspace string, held kept, next record) (kept, error) {
	if next == held.record {
		return held, nil
	}
	text, err := json.Marshal(next)
	if err != nil {
		return kept{}, err
	}
	if err := s.cfg.Records.SetRecord(ctx, workspace, held.text, string(text)); err != nil {
		return kept{}, err
	}

	return kept{record: next, text: string(text), there: true}, nil
}

// entered is the record once the process that calls is noted in it.
func (s *Service) entered(ctx context.Context, call Call) (kept, error) {
	held, err := s.read(ctx, call.Workspace)
	if err != nil || !held.there {
		return held, err
	}
	next := held.calledBy(call.Engine, call.Process, s.cfg.Now().UTC())
	log := s.cfg.Log.With("namespace", call.Bot.Namespace, "bot", call.Bot.Name, "engine", call.Engine)
	switch {
	case held.Engine == "":
		// A word that stands is of a record that is gone.
		if err := s.takeBack(ctx, call.Bot); err != nil {
			return kept{}, err
		}
	case next.Engine != held.Engine && held.Next != "":
		log.Info("the bot's engine has changed", "from", held.Engine)
	case next.Engine != held.Engine && Waits(held.Engine, next.Engine):
		log.Warn("the bot runs on another engine, for which no word was given", "from", held.Engine)
	}
	after, err := s.change(ctx, call.Workspace, held, next)
	if err != nil {
		return kept{}, err
	}
	s.mu.Lock()
	s.seen[call.Workspace] = process{call.Engine, call.Process}
	s.mu.Unlock()
	if held.Next != "" && after.Next == "" {
		// The word was for this one change. Where it is not taken back now, the next pass does.
		if err := s.takeBack(ctx, call.Bot); err != nil {
			log.Warn("the word for the bot's change of engine is not taken back yet", "error", err)
		}
	}

	return after, nil
}

// give gives the word for the engine the Bot declares, with next kept first, so that no way opens once it is said.
func (s *Service) give(ctx context.Context, call Call, held kept, next record) (kept, error) {
	live, err := s.cfg.Words.Live(ctx, call.Bot)
	if err != nil {
		return kept{}, err
	}
	if !Waits(next.Engine, live.Engine) {
		return held, nil
	}

	return s.say(ctx, call, held, next, live)
}

func (s *Service) say(ctx context.Context, call Call, held kept, next record, live Live) (kept, error) {
	if live.Engine == Body && next.Body {
		// What a body of before left is of another conversation.
		if err := s.cfg.Bodies.DeleteBody(ctx, call.Workspace); err != nil {
			return kept{}, err
		}
		next.Body = false
	}
	next.Next = live.Engine
	after, err := s.change(ctx, call.Workspace, held, next)
	if err != nil {
		return kept{}, err
	}
	if live.Word == live.Engine && live.WordAt == live.Generation {
		return after, nil
	}
	s.cfg.Log.Info("the bot's engine may change", "namespace", call.Bot.Namespace, "bot", call.Bot.Name,
		"from", next.Engine, "to", next.Next)

	return after, s.cfg.Words.SetWord(ctx, call.Bot, live, live.Engine)
}

// follow holds the word to the declaration as it stands while the change is not done. Where the declaration wants
// no such change any more, ways open again once the manager has read it so: until then it may act on the word.
func (s *Service) follow(ctx context.Context, call Call, held kept) (kept, error) {
	live, err := s.cfg.Words.Live(ctx, call.Bot)
	if err != nil {
		return kept{}, err
	}
	if Waits(held.Engine, live.Engine) {
		return s.say(ctx, call, held, held.record, live)
	}
	if live.Word != "" {
		if err := s.cfg.Words.SetWord(ctx, call.Bot, live, ""); err != nil {
			return kept{}, err
		}
	}
	if live.Observed < live.Generation {
		return held, nil
	}
	next := held.record
	next.Next = ""

	return s.change(ctx, call.Workspace, held, next)
}

func (s *Service) takeBack(ctx context.Context, bot Bot) error {
	live, err := s.cfg.Words.Live(ctx, bot)
	if err != nil || live.Word == "" {
		return err
	}

	return s.cfg.Words.SetWord(ctx, bot, live, "")
}

// take waits for the workspace's turn, until ctx ends, and answers what gives it back.
func (s *Service) take(ctx context.Context, workspace string) (func(), error) {
	s.mu.Lock()
	turn, ok := s.turns[workspace]
	if !ok {
		turn = make(chan struct{}, 1)
		s.turns[workspace] = turn
	}
	s.mu.Unlock()
	select {
	case turn <- struct{}{}:
		return func() { <-turn }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
