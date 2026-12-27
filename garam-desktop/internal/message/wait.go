package message

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of a bot's waits (ADR-0450 decision 21).
const (
	// WaitsHeld is how many waits a bot holds at once.
	WaitsHeld = 30
	// MinWait is the nearest a wait's time is ahead, MaxWait the
	// farthest.
	MinWait = time.Minute
	MaxWait = 30 * 24 * time.Hour
)

// When is the time of a wait: At, or After from now where it is set.
type When struct {
	At    time.Time
	After time.Duration
}

// Wait is one wake a bot asked for at a time of its choosing.
type Wait struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// AddWait implements Service.
func (s *service) AddWait(ctx context.Context, bot, task string, when When) (Wait, error) {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	running, err := s.inHand(ctx, bot, task, "wait")
	if err != nil {
		return Wait{}, err
	}
	// A wait that could wake nobody is refused and not kept.
	if running.Sends().Outside() {
		return Wait{}, errorx.New(errorx.KindPermissionDenied,
			"a turn that read outside content cannot make a wait")
	}
	may := false
	if s.waking != nil {
		if may, err = s.waking(ctx, bot); err != nil {
			return Wait{}, err
		}
	}
	if !may {
		return Wait{}, errorx.New(errorx.KindPermissionDenied, "garam does not wake you on this PC")
	}
	now := s.now()
	at := when.At
	if when.After != 0 {
		at = now.Add(when.After)
	}
	if ahead := at.Sub(now); ahead < MinWait || ahead > MaxWait {
		return Wait{}, errorx.New(errorx.KindInvalidArgument,
			"a wait is for a time at least 1 minute and at most 30 days ahead")
	}
	held, err := s.repository.Waits(ctx, bot)
	if err != nil {
		return Wait{}, err
	}
	if len(held) >= WaitsHeld {
		return Wait{}, errorx.New(errorx.KindInvalidArgument,
			fmt.Sprintf("you hold %d waits, the most at once: cancel one first", WaitsHeld))
	}
	// Rounded up to the second, so that it is never early.
	w := Wait{ID: rand.Text(), At: at.Add(time.Second - 1).UTC().Truncate(time.Second)}
	// One step deeper than the turn, so that a wait that makes another
	// ends at the chain's depth.
	return w, s.repository.AddWait(ctx, WakeEvent{
		Bot: bot, Sender: bot, Ref: w.ID, Due: w.At,
		// The turn's marks go on to the wake it asked for (decision 13).
		Origin: Origin{Chain: running.Message.Chain, Depth: running.Message.Depth + 1, Marks: running.Sends()},
	})
}

// Waits implements Service.
func (s *service) Waits(ctx context.Context, bot, task string) ([]Wait, error) {
	if _, err := s.inHand(ctx, bot, task, "list its waits"); err != nil {
		return nil, err
	}
	return s.repository.Waits(ctx, bot)
}

// CancelWait implements Service.
func (s *service) CancelWait(ctx context.Context, bot, task, id string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	if _, err := s.inHand(ctx, bot, task, "cancel a wait"); err != nil {
		return err
	}
	dropped, err := s.repository.CancelWait(ctx, bot, id)
	if err == nil && !dropped {
		return errorx.New(errorx.KindNotFound, "you hold no such wait")
	}
	return err
}
