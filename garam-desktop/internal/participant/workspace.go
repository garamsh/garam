package participant

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/garamsh/garam/lib/errorx"
)

// DefaultChange is the bots that follow the PC's default and so work
// where it says.
type DefaultChange struct {
	// Kind is the default the change is to.
	Kind WorkspaceKind `json:"kind"`
	// Restarts are the identifiers of the bots that restart for it, each
	// after its current task. None where the default is the kind
	// already.
	Restarts []string `json:"restarts"`
}

func (s *service) WorkspaceKinds(ctx context.Context) ([]KindStatus, error) {
	return s.bots.Kinds(ctx)
}

func (s *service) WorkspaceDefault(ctx context.Context) (WorkspaceKind, error) {
	return s.repository.WorkspaceDefault(ctx)
}

func (s *service) PreviewWorkspaceDefault(ctx context.Context, kind WorkspaceKind) (DefaultChange, error) {
	if !slices.Contains(WorkspaceKinds, kind) {
		return DefaultChange{}, errorx.Wrap(ErrNoKind, string(kind))
	}
	now, err := s.repository.WorkspaceDefault(ctx)
	if err != nil {
		return DefaultChange{}, err
	}
	change := DefaultChange{Kind: kind, Restarts: []string{}}
	if now == kind {
		return change, nil
	}
	change.Restarts, err = s.following(ctx)
	return change, err
}

// following is the bots that follow the default, ordered by identifier.
func (s *service) following(ctx context.Context) ([]string, error) {
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, p := range all {
		if p.Kind == KindBot && p.WorkspaceKind == "" {
			ids = append(ids, p.ID)
		}
	}
	return ids, nil
}

// ready refuses a kind this PC cannot run.
func (s *service) ready(ctx context.Context, kind WorkspaceKind) error {
	if !slices.Contains(WorkspaceKinds, kind) {
		return errorx.Wrap(ErrNoKind, string(kind))
	}
	statuses, err := s.bots.Kinds(ctx)
	if err != nil {
		return err
	}
	for _, status := range statuses {
		if status.Kind == kind && !status.Ready {
			return errorx.Wrap(ErrKindNotReady, fmt.Sprintf("%s: %s", kind, status.Message))
		}
	}
	return nil
}

// defaultTurn is the turn of the default kind, no bot's identifier.
const defaultTurn = "\x00workspace-default"

// SetWorkspaceDefault keeps the default under the repository lock and
// moves the bots after it is released: the daemon's change waits for
// each bot's current task, and a creation or a repair is not to wait
// with it. Changes of the default take turns, and each bot is moved in
// its own turn, after the changes of it that were asked first; a bot
// that was given a kind of its own, or whose default moved again,
// before its turn came is left as it is.
func (s *service) SetWorkspaceDefault(ctx context.Context, kind WorkspaceKind) (DefaultChange, error) {
	if err := s.ready(ctx, kind); err != nil {
		return DefaultChange{}, err
	}
	end, err := s.turns.take(ctx, defaultTurn)
	if err != nil {
		return DefaultChange{}, err
	}
	defer end()
	// The bots are moved whether or not the default does: asking again
	// with the same kind moves the bots an earlier ask left behind, and
	// a bot already there is left running.
	change := DefaultChange{Kind: kind}
	if err := s.held(ctx, func() (err error) {
		if change.Restarts, err = s.following(ctx); err != nil {
			return err
		}
		return s.repository.SetWorkspaceDefault(ctx, kind)
	}); err != nil {
		return DefaultChange{}, err
	}
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		failures []error
	)
	for _, id := range change.Restarts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.follow(ctx, id, kind); err != nil {
				mu.Lock()
				failures = append(failures, fmt.Errorf("%s: %w", id, err))
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return change, errors.Join(failures...)
}

// follow has the bot id work in kind, the default, in its turn, unless
// the bot names a kind of its own or the default is another by then: a
// later change moved it, or will.
func (s *service) follow(ctx context.Context, id string, kind WorkspaceKind) error {
	end, err := s.turns.take(ctx, id)
	if err != nil {
		return err
	}
	defer end()
	var applies bool
	if err := s.held(ctx, func() error {
		p, err := s.repository.Get(ctx, id)
		if err != nil {
			return err
		}
		current, err := s.repository.WorkspaceDefault(ctx)
		if err != nil {
			return err
		}
		applies = p.WorkspaceKind == "" && current == kind
		return nil
	}); err != nil || !applies {
		return err
	}
	return s.bots.SetKind(ctx, id, kind)
}

// movesAfterWait is how many times SetWorkspaceKind follows a default
// that moved while the daemon waited, before it gives up.
const movesAfterWait = 3

// SetWorkspaceKind reads the bot under the repository lock, has the
// daemon change it without the lock, which waits for the bot's current
// task, and keeps the choice under the lock again. The bot's turn is
// held throughout, so two changes of one bot reach the daemon and the
// hub in the order they were asked. A bot that follows the default
// works where the default is once the change has ended: where the
// default moved while the daemon waited, the bot is moved again, and a
// bot that is gone is ErrUnknown.
func (s *service) SetWorkspaceKind(ctx context.Context, id string, kind WorkspaceKind) (Participant, error) {
	end, err := s.turns.take(ctx, id)
	if err != nil {
		return Participant{}, err
	}
	defer end()
	for range movesAfterWait {
		var runsIn WorkspaceKind
		if err := s.held(ctx, func() error {
			if _, err := s.bot(ctx, id); err != nil {
				return err
			}
			runsIn = kind
			if kind == "" {
				var err error
				if runsIn, err = s.repository.WorkspaceDefault(ctx); err != nil {
					return err
				}
			}
			return s.ready(ctx, runsIn)
		}); err != nil {
			return Participant{}, err
		}
		if err := s.bots.SetKind(ctx, id, runsIn); err != nil {
			return Participant{}, err
		}
		var (
			p     Participant
			moved bool
		)
		if err := s.held(ctx, func() (err error) {
			if p, err = s.bot(ctx, id); err != nil {
				return err
			}
			if kind == "" {
				current, err := s.repository.WorkspaceDefault(ctx)
				if err != nil {
					return err
				}
				if moved = current != runsIn; moved {
					return nil
				}
			}
			if err := s.repository.SetWorkspaceKind(ctx, id, kind); err != nil {
				return err
			}
			p.WorkspaceKind = kind
			return nil
		}); err != nil {
			return Participant{}, err
		}
		if !moved {
			return p, nil
		}
	}
	return Participant{}, errorx.Wrap(ErrChanged, id+": the default kept moving")
}
