package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// Turns keeps each Bot's tasks from GitHub, or keeps that they reached it (interface 12's MSG-20).
type Turns interface {
	// Begin makes the message id the turn of the Bot name in place, before the host is given what its task
	// begins with. It answers ErrMessageDone for a message it ended, which asks to be kept from GitHub where
	// the Bot's workspace cannot keep it, and any other error where the task is not to begin yet.
	Begin(ctx context.Context, place Service, name, id string) error
	// End keeps the Bot name from GitHub once the task of the message id has ended, until another begins. A
	// message that still waits for its end is left as it is.
	End(ctx context.Context, place Service, name, id string) error
	// Close ends the turns of place's Bots whose messages ended with nothing having closed them: those of
	// a daemon that ended in between.
	Close(ctx context.Context, place Service) error
	// Reached reports whether task of the Bot name reached GitHub, true where that cannot be read.
	Reached(place Service, name, task string) bool
}

// turnKeeper is a provider that holds a Bot's connections to GitHub to its turn, as the host sandbox does.
type turnKeeper interface {
	BeginTurn(ctx context.Context, botUID, task string, refuseGitHub bool) error
	EndTurn(ctx context.Context, botUID, task string) error
	ReachedGitHub(botUID, task string) (bool, error)
	TurnTask(botUID string) (string, error)
}

// Turn is what a message's task begins with.
type Turn struct {
	// UID is the Bot's identity.
	UID string
	// RefuseGitHub is set where the message's task is kept from GitHub.
	RefuseGitHub bool
	// Unsandboxed is set where the Bot's workspace has no sandbox.
	Unsandboxed bool
	// Waiting is set while the message is held and has no end.
	Waiting bool
}

type turns struct{ providers []WorkspaceProvider }

// NewTurns is the turns of the Bots whose workspaces providers hold.
func NewTurns(providers []WorkspaceProvider) Turns { return turns{providers} }

// keepersOf are those of provider that keep turns, and whether every one of them does.
func keepersOf(provider WorkspaceProvider) (keepers []turnKeeper, all bool) {
	held := []any{provider.Provider}
	if both, ok := provider.Provider.(routed); ok {
		held = []any{both.public, both.isolated}
	}
	for _, one := range held {
		if keeper, ok := one.(turnKeeper); ok {
			keepers = append(keepers, keeper)
		}
	}

	return keepers, len(keepers) == len(held)
}

func (t turns) Begin(ctx context.Context, place Service, name, id string) error {
	turn, err := place.Turn(name, id)
	if err != nil {
		return err
	}
	providerName, _, err := HomeName(place, name, false)
	if err != nil && !errors.Is(err, ErrNoHome) {
		return err
	}
	// The Bot's workspace is its provider's to keep from GitHub. Every other keeper is told of the turn too, so
	// that none of the Bot's earlier connections carries on.
	var keepers []turnKeeper
	holds := false
	for _, provider := range t.providers {
		of, all := keepersOf(provider)
		keepers = append(keepers, of...)
		if err == nil && provider.Name == providerName {
			holds = all
		}
	}
	if turn.RefuseGitHub && (!holds || turn.Unsandboxed) {
		if err := place.EndGitHubNotHeld(name, id); err != nil {
			return err
		}
		return fmt.Errorf("%w: %s", ErrMessageDone, id)
	}
	for _, keeper := range keepers {
		if err := keeper.BeginTurn(ctx, turn.UID, id, turn.RefuseGitHub); err != nil {
			return err
		}
	}

	return nil
}

func (t turns) End(ctx context.Context, place Service, name, id string) error {
	turn, err := place.Turn(name, id)
	if err != nil || turn.Waiting {
		return err
	}
	var failed []error
	for _, provider := range t.providers {
		keepers, _ := keepersOf(provider)
		for _, keeper := range keepers {
			failed = append(failed, keeper.EndTurn(ctx, turn.UID, id))
		}
	}

	return errors.Join(failed...)
}

func (t turns) Close(ctx context.Context, place Service) error {
	entries, err := place.Objects(v1alpha1.KindBot)
	if err != nil {
		return err
	}
	bots, err := entryNames(entries)
	if err != nil {
		return err
	}
	var failed []error
	for _, b := range bots {
		uid, err := place.BotIdentity(b)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		for _, provider := range t.providers {
			keepers, _ := keepersOf(provider)
			for _, keeper := range keepers {
				task, err := keeper.TurnTask(uid)
				if err == nil && task != "" {
					err = t.End(ctx, place, b, task)
				}
				failed = append(failed, err)
			}
		}
	}

	return errors.Join(failed...)
}

func (t turns) Reached(place Service, name, task string) bool {
	var keepers []turnKeeper
	for _, provider := range t.providers {
		of, _ := keepersOf(provider)
		keepers = append(keepers, of...)
	}
	if len(keepers) == 0 {
		return false
	}
	uid, err := place.BotIdentity(name)
	if errors.Is(err, ErrNotFound) {
		return false
	}
	if err != nil {
		return true
	}
	for _, keeper := range keepers {
		if reached, err := keeper.ReachedGitHub(uid, task); reached || err != nil {
			return true
		}
	}

	return false
}

// tellGitHub says of a message that its task reached GitHub.
func (h *handler) tellGitHub(name string, m *v1alpha1.Message) {
	if h.turns != nil && m.StartedAt != nil {
		m.GitHubReached = h.turns.Reached(h.svc, name, m.ID)
	}
}

func (s *service) Turn(name, id string) (Turn, error) {
	uid, err := s.BotIdentity(name)
	if err != nil {
		return Turn{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	turn := Turn{UID: uid}
	if decl, ok := s.botLocked(name); ok {
		turn.Unsandboxed = s.unsandboxedLocked(decl)
	}
	_, record, err := s.recordLocked(name, id)
	if errors.Is(err, ErrNotFound) {
		return turn, nil
	}
	if err != nil {
		return Turn{}, err
	}
	turn.RefuseGitHub, turn.Waiting = record.GitHubRefused, record.Outcome == ""

	return turn, nil
}

func (s *service) BotIdentity(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	decl, ok := s.botLocked(name)
	if !ok {
		return "", fmt.Errorf("%w: no object %s/%s", ErrNotFound, v1alpha1.KindBot, name)
	}

	return s.identifyLocked(name, decl)
}

func (s *service) EndGitHubNotHeld(name, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.recordsLocked(name)
	if err != nil {
		return err
	}
	if err := s.endLocked(records, name, id, records.FinishGitHubNotHeld(id, s.clock())); err != nil {
		return err
	}
	s.log.Info("a message to be kept from GitHub ended: the bot's workspace cannot keep it", "bot", name, "task", id)

	return nil
}
