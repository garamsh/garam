package ask

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/card"
)

// telling is a card the bot is to be told of.
type telling struct {
	row Row
	e   effect
}

// untold says whether the bot has yet to be told how r ended: an answer,
// or a call that ended with none.
func untold(r Row) bool {
	if r.Told {
		return false
	}
	return r.State == card.StateAnswered && r.Answer != nil ||
		r.State == card.StateWithdrawn && r.Kind == card.KindCall
}

// noted is garam's lines on tell, to go before body. What services
// answered is cut until the whole fits an input, and each card keeps the
// line that says how it ended.
func (s *Service) noted(tell []telling, body string) string {
	for limit := maxAnswer; ; limit /= 2 {
		lines := make([]string, 0, len(tell))
		for _, t := range tell {
			lines = append(lines, note(t.row, t.e, limit))
		}
		all := strings.Join(lines, "\n\n")
		if limit == 0 || s.messages.Fits(all+"\n\n"+body) {
			return all
		}
	}
}

// Untold is what bot has yet to be told of the turns of its chat that
// asked a call and have no card left open, to go with the owner's next
// message there, body: a call that ends with no press begins no turn of
// its own.
func (s *Service) Untold(ctx context.Context, bot, chat, body string) (message.Untold, error) {
	var out message.Untold
	// A message sent from under a press finds the lock held. What is
	// untold goes with the message after.
	if !s.mu.TryLock() {
		return out, nil
	}
	defer s.mu.Unlock()
	err := s.messages.Deciding(func() error {
		all, err := s.repository.Of(ctx, bot)
		if err != nil {
			return err
		}
		all = slices.DeleteFunc(all, func(r Row) bool { return r.Chat != chat })
		// A call nobody looked at since it ran out ends now.
		world := s.memo()
		for i, r := range all {
			if r.Kind == card.KindCall && r.State == card.StateOpen {
				if all[i], _, err = s.read(ctx, world, r); err != nil {
					return err
				}
			}
		}
		calls, open := map[string]bool{}, map[string]bool{}
		for _, r := range all {
			calls[r.Task] = calls[r.Task] || r.Kind == card.KindCall
			open[r.Task] = open[r.Task] || r.State == card.StateOpen
		}
		var (
			tell []telling
			ids  []string
		)
		for _, r := range all {
			if !calls[r.Task] || open[r.Task] || !untold(r) {
				continue
			}
			var e effect
			if err := json.Unmarshal(r.Effect, &e); err != nil {
				return err
			}
			turn, err := s.messages.Turn(ctx, r.Task)
			if errors.Is(err, message.ErrUnknown) {
				continue
			}
			if err != nil {
				return err
			}
			out.Marks |= turn.Marks | r.away().Marks() | heard(e)
			tell, ids = append(tell, telling{r, e}), append(ids, r.ID)
		}
		if len(tell) == 0 {
			return nil
		}
		out.Note = s.noted(tell, body)
		out.Told = func(ctx context.Context, id string) error { return s.repository.Told(ctx, ids, id) }
		return nil
	})
	return out, err
}
