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
	CreateBot(ctx context.Context, name, soul, kind string) (string, error)
	// Tag shows bot to organization as one of its registered bots.
	Tag(ctx context.Context, organization, bot string) error
	// Contain has the bot declare no egress until its organization's
	// decision on each host is held, so that its first task reaches
	// nothing the organization could deny (bot ADR 0083).
	Contain(ctx context.Context, bot string) error
	// Untag takes the tag away; the bot, its chats and its memory stay.
	Untag(ctx context.Context, organization, bot string) error
	// Halt stops the bot at once. The bot stays, for its owner to start
	// or delete.
	Halt(ctx context.Context, bot string) error
	// Release lifts what the organization had placed on the bot.
	Release(ctx context.Context, bot string) error
	// Remove deletes a bot just made whose registration could not keep
	// it, so that no record-less bot is left.
	Remove(ctx context.Context, bot string) error
	// Isolation says how bot is isolated on this PC now, isolated or
	// on_this_pc.
	Isolation(ctx context.Context, bot string) (string, error)
	// AI says what bot runs on now, zero where this PC holds no such bot.
	AI(ctx context.Context, bot string) (AI, error)
	// Ended tells the owner that the registration of the bot named name
	// with organization ended.
	Ended(ctx context.Context, organization, name string)
	// Correspondent answers the participant that stands for the
	// organization's members in bot's inbox, kept if it is not.
	Correspondent(ctx context.Context, organization string) (string, error)
	// Receive keeps body in bot's inbox as mail from from, with the mark
	// garam put on it (ADR-0321), and answers the message.
	Receive(ctx context.Context, bot, from, body, standing string) (message.Message, error)
	// Replies answers the mail bot sent to from, the oldest first.
	Replies(ctx context.Context, from string) ([]message.Message, error)
}
