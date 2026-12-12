package message

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Repository keeps messages, tasks and grant requests.
type Repository interface {
	// Add keeps m with its Uploads, and a pending task of bot for it
	// unless bot is empty.
	Add(ctx context.Context, m Message, bot string) error
	// Message answers the message id, or ErrUnknown.
	Message(ctx context.Context, id string) (Message, error)
	// File answers the file at index of the message id, or ErrNoFile.
	File(ctx context.Context, id string, index int) (Upload, error)
	// Received answers who sent recipient the message id, empty for one
	// recipient did not receive, and whether recipient has replied.
	Received(ctx context.Context, recipient, id string) (sender string, replied bool, err error)
	// Conversation answers what the two chatted, the results of the
	// tasks it gave among it, in order, each message with its Files.
	// It is that of the thread.
	Conversation(ctx context.Context, a, b, thread string) ([]Entry, error)
	// AddToolUse keeps a bot's call of a tool.
	AddToolUse(ctx context.Context, u ToolUse) error
	// Events answers the tool uses of the tasks the two chatted in the
	// thread, and the answers other bots sent into those tasks' wake
	// chains, in order.
	Events(ctx context.Context, a, b, thread string) ([]Event, error)
	// Conversations answers every chat participant takes part in, a
	// thread of its own each, the latest first.
	Conversations(ctx context.Context, participant string) ([]Conversation, error)
	// AddThread keeps the topic thread t.
	AddThread(ctx context.Context, t Thread) error
	// Thread answers the topic thread id, or ErrThread.
	Thread(ctx context.Context, id string) (Thread, error)
	// Threads answers bot's topic threads, closed ones included, oldest
	// first.
	Threads(ctx context.Context, bot string) ([]Thread, error)
	// RenameThread retitles the topic thread id, or answers ErrThread.
	RenameThread(ctx context.Context, id, title string) error
	// CloseThread closes the topic thread id, or answers ErrThread. A
	// closed thread stays closed.
	CloseThread(ctx context.Context, id string) error
	// Inbox answers the mail recipient received, in order.
	Inbox(ctx context.Context, recipient string) ([]Mail, error)
	// Unread counts the mail recipient has not read.
	Unread(ctx context.Context, recipient string) (int, error)
	// Read marks the mail id read. It reports false for none of
	// recipient's.
	Read(ctx context.Context, recipient, id string) (bool, error)
	// Held answers the held messages, in order.
	Held(ctx context.Context) ([]Message, error)
	// Release sends the held message id, with a pending task of bot for
	// it unless bot is empty. It reports false for one that is not held.
	Release(ctx context.Context, id, bot string) (bool, error)
	// Refuse refuses the held message id. It reports false for one that
	// is not held.
	Refuse(ctx context.Context, id string) (bool, error)
	// RefuseHandOffs refuses every held message about one of items.
	RefuseHandOffs(ctx context.Context, items []string) error
	// Running answers bot's task in hand: the given one, or else the
	// oldest pending one, which a tool call can come from before it is
	// recorded as given. It reports false for a bot with none.
	Running(ctx context.Context, bot string) (Task, bool, error)
	// Wakes counts the wakes of chain.
	Wakes(ctx context.Context, chain string) (int, error)

	// Ask keeps r, unless one for the same grant is open.
	Ask(ctx context.Context, r Request) error
	// Requests answers the open grant requests, oldest first.
	Requests(ctx context.Context) ([]Request, error)
	// Request answers the open grant request id, or ErrUnknown.
	Request(ctx context.Context, id string) (Request, error)
	// Answer closes the open grant request id in state.
	Answer(ctx context.Context, id string, state RequestState) error
	// AnswerAll closes every open grant request for action on resource
	// in state.
	AnswerAll(ctx context.Context, action permission.Action, resource string, state RequestState) error

	// Heads answers each bot's one task that has not ended: the given
	// one, or else the oldest pending one.
	Heads(ctx context.Context) ([]Task, error)
	// Given records that the daemon holds the task id.
	Given(ctx context.Context, id string) error
	// Started keeps that the bot's worker began the task id at at, and
	// leaves the first start of one it began before.
	Started(ctx context.Context, id string, at time.Time) error
	// Finish ends the task id in state and keeps reply, where there is
	// one, in one step. It reports false, and keeps nothing, for a task
	// that had ended.
	Finish(ctx context.Context, id string, state TaskState, reply *Message) (bool, error)
	// Untaken answers the ended tasks whose result the daemon may hold.
	Untaken(ctx context.Context) ([]Task, error)
	// Taken records that the daemon holds the task id no longer.
	Taken(ctx context.Context, id string) error

	// Unnotified answers the chats sent to a person by another, replies
	// and hand-offs among them, nobody was told of, in order.
	Unnotified(ctx context.Context) ([]Message, error)
	// Notified records that the person was told of the message id. It
	// reports false for one that was recorded before.
	Notified(ctx context.Context, id string) (bool, error)
}

// Permission is the one check, and the grant the owner's approval adds.
// permission.Service is it.
type Permission interface {
	permission.Checker
	Grant(ctx context.Context, g permission.Grant) error
}
