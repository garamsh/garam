package message

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

// suggestion is what the owner might say after one answer in a chat of
// bot's.
type suggestion struct{ bot, after, text string }

// holdSuggestion keeps what the daemon answered as the chat's suggestion
// after the reply after, where the owner has not turned the bot's off
// since the task was given. Bots answers none that may not be shown.
func (s *service) holdSuggestion(ctx context.Context, bot, chat, after, text string) error {
	if text == "" {
		return nil
	}
	on, err := s.repository.Suggestions(ctx, bot)
	if err != nil || !on {
		return err
	}
	s.suggested.Store(chat, suggestion{bot: bot, after: after, text: text})
	return nil
}

// SetSuggestions implements Service.
func (s *service) SetSuggestions(ctx context.Context, bot string, on bool) error {
	other, err := s.participants.Resolve(ctx, bot)
	if err != nil {
		return errorx.Wrap(err, "find the bot")
	}
	if !on {
		s.suggested.Range(func(chat, held any) bool {
			if held.(suggestion).bot == other.ID {
				s.suggested.Delete(chat)
			}
			return true
		})
	}
	return s.repository.SetSuggestions(ctx, other.ID, on)
}

// Suggestions implements Service.
func (s *service) Suggestions(ctx context.Context, bot string) (bool, error) {
	return s.repository.Suggestions(ctx, bot)
}

// Suggested implements Service.
func (s *service) Suggested(chat, message string) string {
	held, ok := s.suggested.Load(chat)
	if !ok || held.(suggestion).after != message {
		return ""
	}
	return held.(suggestion).text
}
