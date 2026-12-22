package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
)

// keyringAsker is embedded by a service whose steps of the person's own
// need the keyring open.
type keyringAsker struct {
	ask func(context.Context) error
}

func (k *keyringAsker) setAsk(ask func(context.Context) error) { k.ask = ask }

// askKeyring has the person unlock a locked keyring, and answers why it
// stays locked.
func (k *keyringAsker) askKeyring(ctx context.Context) error {
	if k.ask == nil {
		return nil
	}
	return k.ask(ctx)
}

// WithKeyringAsk has s ask the person to unlock the keyring, with ask,
// before a step of theirs that needs it. It is a function rather than a
// method so the page's bindings do not carry it.
func WithKeyringAsk[S interface {
	setAsk(func(context.Context) error)
}](s S, ask func(context.Context) error) S {
	s.setAsk(ask)
	return s
}

// OpenWhenUnlocked opens a locked Cowork once the keyring is unlocked,
// in the app's prompt or outside it. While the Cowork is locked it
// reads locked every interval, which shows no prompt, and it returns
// when the Cowork is open, when something but a locked keyring holds it
// shut, or when ctx ends.
func OpenWhenUnlocked(ctx context.Context, s *CoworkPageService, locked func() (bool, error),
	sleep func(context.Context, time.Duration) error, interval time.Duration) {
	// tried is one try per unlocking, so a keyring that is open and
	// still gives no key is not asked again and again.
	tried := false
	for errors.Is(s.own.Locked(), page.ErrLocked) {
		if sleep(ctx, interval) != nil {
			return
		}
		shut, err := locked()
		if err != nil || shut {
			tried = false
			continue
		}
		if tried {
			continue
		}
		tried = true
		if err := s.open(ctx); err != nil {
			slog.WarnContext(ctx, "the unlocked keyring did not open the Cowork", "error", err)
		}
	}
}
