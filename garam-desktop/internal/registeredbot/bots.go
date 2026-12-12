package registeredbot

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// Hub is what a registered bot needs of the local hub: a bot of its
// own, the organization tag, and an inbox.
type Hub interface {
	// CreateBot makes a bot named name, seeded with soul alone, and
	// answers its identifier. It shares nothing with another bot.
	CreateBot(ctx context.Context, name, soul string) (string, error)
	// Tag shows bot to organization as one of its registered bots.
	Tag(ctx context.Context, organization, bot string) error
	// Untag takes the tag away; the bot, its chats and its memory stay.
	Untag(ctx context.Context, organization, bot string) error
	// Correspondent answers the participant that stands for the
	// organization's members in bot's inbox, kept if it is not.
	Correspondent(ctx context.Context, organization string) (string, error)
	// Receive keeps body in bot's inbox as mail from from and answers
	// the message.
	Receive(ctx context.Context, bot, from, body string) (message.Message, error)
	// Replies answers the mail bot sent to from, the oldest first.
	Replies(ctx context.Context, from string) ([]message.Message, error)
}
