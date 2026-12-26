package registeredbot

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// SeatBot is the bot a seat is filled with: the seat's words and the
// owner's choice.
type SeatBot struct {
	Name string
	SOUL string
	Choice
	// Key names the bot, the same on every try of one choice.
	Key string
}

// Hub is what a registered bot needs of the local hub: a bot of its
// own, the organization tag, and an inbox.
type Hub interface {
	// CreateBot makes a bot named name, seeded with soul alone, and
	// answers its identifier. It shares nothing with another bot.
	CreateBot(ctx context.Context, name, soul, kind string) (string, error)
	// CreateSeatBot makes a seat's bot, with a workspace, an engine
	// folder and memory of its own, and answers its identifier. Of the
	// personal bot it is shown with, it takes the look alone.
	CreateSeatBot(ctx context.Context, b SeatBot) (string, error)
	// Settle answers c with the engine and model the owner's bot it
	// names fills in, refused where this PC cannot run a seat's bot so.
	Settle(ctx context.Context, c Choice) (Choice, error)
	// Chosen says what garam is told of a bot made of c: what it runs on
	// and how it is isolated.
	Chosen(ctx context.Context, c Choice) (AI, string, error)
	// DeveloperMode says whether this PC runs bots with no sandbox, and
	// whether it could tell.
	DeveloperMode(ctx context.Context) (on, known bool)
	// OldDaemon says the daemon answers and is of a release that does
	// not say whether it runs bots with no sandbox.
	OldDaemon(ctx context.Context) bool
	// StartOwed starts bot where a change of it stopped it and could not
	// start it again.
	StartOwed(ctx context.Context, bot string) error
	// RequireSandbox has the daemon run bot in no workspace without a
	// sandbox. A bot it holds no more is left.
	RequireSandbox(ctx context.Context, bot string) error
	// Rename has bot called name on this PC.
	Rename(ctx context.Context, bot, name string) error
	// SetSOUL has bot be told soul, after its current task.
	SetSOUL(ctx context.Context, bot, soul string) error
	// Given answers the owner's connectors and secrets that bot holds,
	// its model keys aside.
	Given(ctx context.Context, bot string) ([]Given, error)
	// TakeBack takes g from bot.
	TakeBack(ctx context.Context, bot string, g Given) error
	// KeepsMemory says whether this PC keeps a place for the memory of
	// bots.
	KeepsMemory() bool
	// KeepMemory writes p in bot's memory, where it may be written
	// already. One changed both here and at garam since it was written
	// is an error of KindAborted.
	KeepMemory(ctx context.Context, bot string, p KeptPage) error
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
	// Look answers how this PC draws bot now, zero where it holds no such
	// bot.
	Look(ctx context.Context, bot string) (participant.Drawn, error)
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
