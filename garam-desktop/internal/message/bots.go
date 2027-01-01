package message

import "context"

// Given is what a task gives its bot.
type Given struct {
	// Content is the task's input.
	Content string
	// Files are put in the bot's workspace.
	Files []Upload
	// Suggest asks for what the person might say after the answer.
	Suggest bool
	// Conversation names the conversation the task is the next turn of,
	// empty for one of its own.
	Conversation string
	// Earlier is what was said in Conversation before, which the bot is
	// given only where its engine begins it anew.
	Earlier string
	// SandboxOnly has the task run in no workspace without a sandbox,
	// also after the daemon started anew.
	SandboxOnly bool
	// ScreenConfirmed says that the owner gave the task themselves at this
	// PC, which lets it use the bot's screen.
	ScreenConfirmed bool
}

// Kept is a record of a conversation that stays at the PC's daemon.
type Kept struct {
	// By is the engine that keeps it, empty where nothing is left.
	By string
	// Missing names the program the PC lacks to remove it, empty where
	// that is not why it stays.
	Missing string
	// Retries says that the daemon goes on trying to remove it.
	Retries bool
}

// Bots is the bots' tasks at the daemon.
type Bots interface {
	// Fits says whether one Give carries content.
	Fits(content string) bool
	// Carries is ErrFilesUnsupported where the daemon takes no files with
	// a message, and nil where it takes them or cannot be asked now.
	Carries(ctx context.Context) error
	// Converses reports whether the daemon has a bot go on with a
	// conversation, or answers ErrUnreachable.
	Converses(ctx context.Context) (bool, error)
	// Give gives bot the task id. It answers ErrGiven for an id given
	// before, ErrGone for a bot the daemon does not hold, ErrNoSandboxOnly,
	// ErrRefused or ErrUnreachable.
	Give(ctx context.Context, bot, id string, given Given) error
	// Read answers how the task id stands, or ErrGone or ErrUnreachable.
	Read(ctx context.Context, bot, id string) (Result, error)
	// Take has the daemon forget an ended task's result. A task it holds
	// no longer is taken.
	Take(ctx context.Context, bot, id string) error
	// Forget removes what the daemon and the bot's workspace keep of the
	// tasks ids, and the engine's record of each conversation one is a
	// turn of, whole, stopping one that runs, and answers the engine that
	// keeps a record it cannot remove, empty where none does. A bot the
	// daemon does not hold has nothing left.
	Forget(ctx context.Context, bot string, ids []string) (Kept, error)
	// Steps answers what changed of the task id's steps after the
	// revision after, or ErrGone or ErrUnreachable. A daemon that keeps
	// no steps answers none at that revision. The read has the task's
	// running output reported for a while.
	Steps(ctx context.Context, bot, id string, after int64) (StepChanges, error)
	// Stop stops the task id alone: one that waits never begins. It
	// answers ErrNoStop, ErrGone or ErrUnreachable.
	Stop(ctx context.Context, bot, id string) error
}
