package app

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"sync"

	"github.com/garamsh/garam/lib/errorx"
)

// UnfinishedSignOut remembers, across a restart, that something a
// sign-out was to delete is still on the PC.
type UnfinishedSignOut struct {
	path string
	mu   sync.Mutex
	// held is the same where path could not be written.
	held bool
}

// OpenUnfinishedSignOut remembers in the file at path.
func OpenUnfinishedSignOut(path string) *UnfinishedSignOut { return &UnfinishedSignOut{path: path} }

func (u *UnfinishedSignOut) owed() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.held || u.path == "" {
		return u.held
	}
	_, err := os.Stat(u.path)
	return !errors.Is(err, fs.ErrNotExist)
}

func (u *UnfinishedSignOut) set(owed bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.held = owed
	if u.path == "" {
		return nil
	}
	if owed {
		return errorx.Wrap(os.WriteFile(u.path, nil, 0o600), "remember an unfinished sign-out")
	}
	if err := os.Remove(u.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errorx.Wrap(err, "forget an unfinished sign-out")
	}
	return nil
}

// FinishSignOut deletes what an earlier sign-out left, as the app does
// at its start. It does nothing while somebody is signed in, whose
// things these are not.
func FinishSignOut(ctx context.Context, s *AccountService) {
	if !s.unfinished.owed() || !s.ended(ctx) {
		return
	}
	if err := s.clear(ctx); err != nil {
		slog.WarnContext(ctx, "what a sign-out left is not deleted yet", "err", err)
	}
}

// clear deletes what the PC holds for the account that signed out, and
// remembers it as owed until all of it went. It fails only where what is
// kept for that account could not be deleted, which the next person is
// not to be signed in beside.
func (s *AccountService) clear(ctx context.Context) error {
	if err := s.unfinished.set(true); err != nil {
		slog.WarnContext(ctx, "an unfinished sign-out is remembered until the app ends alone", "err", err)
	}
	var unbound error
	if s.hooks.Unbind != nil {
		if unbound = s.hooks.Unbind(ctx); unbound != nil {
			slog.WarnContext(ctx, "the bots' connections are not dropped yet", "err", unbound)
		}
	}
	if err := s.left(ctx); err != nil {
		return errorx.Wrap(err, "delete what is kept for the account that signed out")
	}
	if unbound != nil {
		return nil
	}
	return s.unfinished.set(false)
}

// beforeSignIn finishes an earlier sign-out before another person can
// sign in. What was only to be unbound does not hold the sign-in up: the
// sign-in binds anew.
func (s *AccountService) beforeSignIn(ctx context.Context) error {
	if !s.unfinished.owed() || !s.ended(ctx) {
		return nil
	}
	if err := s.clear(ctx); err != nil {
		return err
	}
	return s.unfinished.set(false)
}
