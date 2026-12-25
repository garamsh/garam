package message

import "context"

// Bots is the bots' tasks at the daemon.
type Bots interface {
	// Fits says whether one Give carries content.
	Fits(content string) bool
	// Carries is ErrFilesUnsupported where the daemon takes no files with
	// a message, and nil where it takes them or cannot be asked now.
	Carries(ctx context.Context) error
	// Give gives bot the task id with the input content and the files,
	// which the daemon puts in the bot's workspace. It answers
	// ErrGiven for an id given before, ErrGone for a bot the daemon does
	// not hold, ErrRefused or ErrUnreachable. suggest asks for what the
	// person might say after the answer.
	Give(ctx context.Context, bot, id, content string, files []Upload, suggest bool) error
	// Read answers how the task id stands, or ErrGone or ErrUnreachable.
	Read(ctx context.Context, bot, id string) (Result, error)
	// Take has the daemon forget an ended task's result. A task it holds
	// no longer is taken.
	Take(ctx context.Context, bot, id string) error
	// Forget removes what the daemon and the bot's workspace keep of the
	// tasks ids, stopping one that runs, and answers the engine that
	// keeps a record it cannot remove, empty where none does. A bot the
	// daemon does not hold has nothing left.
	Forget(ctx context.Context, bot string, ids []string) (string, error)
	// Steps answers what changed of the task id's steps after the
	// revision after, or ErrGone or ErrUnreachable. A daemon that keeps
	// no steps answers none at that revision. The read has the task's
	// running output reported for a while.
	Steps(ctx context.Context, bot, id string, after int64) (StepChanges, error)
	// Stop stops the task id alone: one that waits never begins. It
	// answers ErrNoStop, ErrGone or ErrUnreachable.
	Stop(ctx context.Context, bot, id string) error
}
