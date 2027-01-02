package message

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// ErrIsolationUnstated is WithIsolation's answer where the daemon
// answered and still does not say how one bot's isolation stands. The
// others may be asked.
var ErrIsolationUnstated = errors.New("the bot's isolation is not told")

// madeBefore is the isolation of a wait kept before waits held one
// (migration 0111).
const madeBefore = "before"

// SwitchedWait is a wait that a switch of isolation ended: what it was
// for, empty for a time alone, and its time or deadline.
type SwitchedWait struct {
	For string    `json:"for,omitempty"`
	At  time.Time `json:"at"`
}

// isolationAnswer answers how a bot's isolation stands.
type isolationAnswer func(ctx context.Context, bot string) (string, error)

type isolationRead struct {
	now string
	err error
}

// isolationsRead is what one pass read, by bot.
type isolationsRead map[string]isolationRead

// of answers what was read of bot, ErrUnreachable where it was not
// asked.
func (r isolationsRead) of(_ context.Context, bot string) (string, error) {
	read, ok := r[bot]
	if !ok {
		return "", fmt.Errorf("%w: the isolation of %s was not read", ErrUnreachable, bot)
	}
	return read.now, read.err
}

// readIsolations asks of each bot that holds a wait or is to be told of
// a worker, once. After one
// the daemon did not answer for, none is asked until the next pass.
func (s *service) readIsolations(ctx context.Context) (isolationsRead, error) {
	waits, err := s.repository.HeldWaits(ctx)
	if err != nil {
		return nil, err
	}
	bots, err := s.repository.WorkerLeads(ctx)
	if err != nil {
		return nil, err
	}
	for _, w := range waits {
		bots = append(bots, w.Bot)
	}
	read := isolationsRead{}
	for _, bot := range bots {
		if _, ok := read[bot]; ok {
			continue
		}
		now, err := s.isolationOf(ctx, bot)
		read[bot] = isolationRead{now, err}
		if err != nil && !errors.Is(err, ErrIsolationUnstated) {
			break
		}
	}
	return read, nil
}

// switched says whether a wait made under made is of another isolation
// than bot runs on now. Of one kept before waits held theirs nothing
// says how the bot stood, so it counts as switched only where the bot
// runs without isolation now.
func (s *service) switched(ctx context.Context, bot, made string, stands isolationAnswer) (bool, error) {
	now, err := stands(ctx, bot)
	if err != nil {
		return false, err
	}
	if made == madeBefore {
		return s.unsandboxed(ctx, bot)
	}
	return now != made, nil
}

// forgetSwitched drops the waits made under another isolation than
// their bot's now, and says so in its chat. One whose bot's cannot be
// read is kept and wakes nobody.
func (s *service) forgetSwitched(ctx context.Context, stands isolationAnswer) error {
	waits, err := s.repository.HeldWaits(ctx)
	if err != nil {
		return err
	}
	ended := map[string][]SwitchedWait{}
	var bots []string
	for _, w := range waits {
		switched, err := s.switched(ctx, w.Bot, w.Isolation, stands)
		if errors.Is(err, ErrUnreachable) {
			continue
		}
		if err != nil {
			return err
		}
		if !switched {
			// One of before is judged as any other from here on.
			if w.Isolation == madeBefore {
				if err := s.keepUnderNow(ctx, w, stands); err != nil {
					return err
				}
			}
			continue
		}
		if _, err := s.repository.CancelWait(ctx, w.Bot, w.ID); err != nil {
			return err
		}
		if _, ok := ended[w.Bot]; !ok {
			bots = append(bots, w.Bot)
		}
		ended[w.Bot] = append(ended[w.Bot], SwitchedWait{For: w.For, At: w.At})
	}
	for _, bot := range bots {
		if err := s.saySwitched(ctx, bot, ended[bot]); err != nil {
			return err
		}
	}
	return nil
}

// keepUnderNow has the wait w hold the isolation its bot runs on now.
func (s *service) keepUnderNow(ctx context.Context, w Wait, stands isolationAnswer) error {
	now, err := stands(ctx, w.Bot)
	if err != nil {
		return err
	}
	return s.repository.KeepWaitUnder(ctx, w.Bot, w.ID, now)
}

// saySwitched keeps one line in the owner's chat with bot that says
// which of its waits ended and why. It gives no task.
func (s *service) saySwitched(ctx context.Context, bot string, ended []SwitchedWait) error {
	if len(ended) == 0 {
		return nil
	}
	said := make([]string, len(ended))
	for i, w := range ended {
		what := w.For
		if what == "" {
			what = "the time " + w.At.UTC().Format(time.RFC3339)
		}
		said[i] = fmt.Sprintf("Your wait for %s ended with no wake: how you are isolated was switched.", what)
	}
	m := s.message(KindChat, participant.OwnerID, bot,
		"[From garam, not the owner] "+strings.Join(said, " "), "")
	m.Wake, m.Woke = true, &Woke{Switched: ended}
	return s.repository.Add(ctx, m, "")
}
