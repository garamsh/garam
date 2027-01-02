package app

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// deletionWaits are the waits before each try at the deletions the app's
// end cut off: the daemon a chat is forgotten through may start after the
// app. One still left is tried again at the next start.
var deletionWaits = []time.Duration{0, 5 * time.Second, 30 * time.Second, 2 * time.Minute}

// finishDeletions finishes by resume the deletions that were cut off, and
// drops by forget the cards of each chat it finished.
func finishDeletions(
	ctx context.Context,
	resume func(context.Context) ([]message.Unfinished, error),
	forget func(ctx context.Context, bot, chat string) error,
	waits []time.Duration,
) {
	for _, wait := range waits {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		finished, err := resume(ctx)
		for _, d := range finished {
			if err := forget(ctx, d.Bot, d.Chat); err != nil {
				slog.WarnContext(ctx, "the cards of a deleted chat are left", "bot", d.Bot, "error", err)
			}
		}
		if err == nil {
			return
		}
		slog.WarnContext(ctx, "a chat's deletion is left to finish", "error", err)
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
		if err != nil {
			return left, err
		}
		left = leftBoth(left, one)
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
