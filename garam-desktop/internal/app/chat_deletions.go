package app

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// deletionCheck is how often the app looks for a deletion that was cut
// off and is due to be tried again.
const deletionCheck = 5 * time.Second

// finishDeletions finishes by resume the deletions that were cut off, at
// once and then at every check for as long as the app runs.
func finishDeletions(
	ctx context.Context,
	resume func(context.Context, message.DropOfChat) error,
	drop message.DropOfChat,
	check time.Duration,
) {
	ticks := time.NewTicker(check)
	defer ticks.Stop()
	for {
		if err := resume(ctx, drop); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "a chat's deletion is left to finish", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticks.C:
		}
	}
}

// furtherChats is a chatEnder that knows a bot's chats beside its first.
type furtherChats interface {
	endFurtherChats(ctx context.Context, bot string, remove bool) (message.Deletion, error)
}

// endFurtherChats ends each chat of bot's beside its first where chats
// knows them: deleted where remove, and archived, to be read only, where
// not.
func endFurtherChats(ctx context.Context, chats chatEnder, bot string, remove bool) (message.Deletion, error) {
	further, ok := chats.(furtherChats)
	if !ok {
		return message.Deletion{}, nil
	}
	return further.endFurtherChats(ctx, bot, remove)
}

func (s *MessageService) endFurtherChats(
	ctx context.Context, bot string, remove bool,
) (message.Deletion, error) {
	var left message.Deletion
	chats, err := s.messages.Chats(ctx, bot)
	if err != nil {
		return left, err
	}
	for _, c := range chats {
		if c.First {
			continue
		}
		if !remove {
			archived := true
			if err := s.SetChat(ctx, c.ID, message.ChatChange{Archived: &archived}); err != nil {
				return left, err
			}
			continue
		}
		one, err := s.DeleteChat(ctx, c.ID)
		// Also of one that failed: what it left is said with the rest.
		left = leftBoth(left, one)
		if err != nil {
			return left, err
		}
	}
	return left, nil
}

// leftBoth says what two deletions left.
func leftBoth(a, b message.Deletion) message.Deletion {
	return message.Deletion{
		KeptBy:     cmp.Or(b.KeptBy, a.KeptBy),
		Missing:    cmp.Or(b.Missing, a.Missing),
		Retries:    a.Retries || b.Retries,
		BotRemoved: a.BotRemoved || b.BotRemoved,
	}
}
