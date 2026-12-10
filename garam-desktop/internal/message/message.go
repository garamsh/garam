// Package message owns what participants say to each other: the owner's
// chat to a bot, the task it becomes and the bot's reply (ADR-0219
// decisions 8 to 11).
package message

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// maxBody is the most one message holds, which is what the daemon takes
// of one.
const maxBody = 1 << 20

// Message is one thing a participant said to another.
type Message struct {
	// ID is also the identifier of the message's task, where it has one.
	ID        string `json:"id"`
	Sender    string `json:"sender"`
	Recipient string `json:"recipient"`
	Body      string `json:"body"`
	// RepliedTo is the message this one answers, empty for none.
	RepliedTo string    `json:"repliedTo"`
	SentAt    time.Time `json:"sentAt"`
}

// TaskState says how far a bot's task has come.
type TaskState string

// The states of a task.
const (
	// TaskPending waits in the hub while its bot is busy or the daemon
	// unreachable.
	TaskPending TaskState = "pending"
	// TaskGiven is held by the daemon and has not ended.
	TaskGiven  TaskState = "given"
	TaskDone   TaskState = "done"
	TaskFailed TaskState = "failed"
)

// Task is one message a bot is to handle.
type Task struct {
	Message Message
	Bot     string
	State   TaskState
}

// Entry is one message of a conversation.
type Entry struct {
	Message
	// Task is the state of the message's task, empty for a message that
	// wakes nobody.
	Task TaskState `json:"task"`
}

// Result is how the daemon says a task stands.
type Result struct {
	Ended  bool
	Failed bool
	// Text is what the bot said in the task, empty where it said nothing.
	Text string
}

var (
	// ErrBody is a message without text, or with more than the daemon
	// takes.
	ErrBody = errorx.New(errorx.KindInvalidArgument, "a message holds between 1 byte and 1 MiB of text")
	// ErrNotABot is chat to a participant that is no bot.
	ErrNotABot = errorx.New(errorx.KindNotFound, "no such bot")
)

// The errors of Bots.
var (
	// ErrUnreachable is a daemon that cannot be asked now. The task
	// waits.
	ErrUnreachable = errorx.New(errorx.KindUnavailable, "the daemon cannot be asked now")
	// ErrGiven is an identifier the bot was given a message under before.
	ErrGiven = errorx.New(errorx.KindAlreadyExists, "the bot was given the message before")
	// ErrGone is a bot or a message the daemon does not hold.
	ErrGone = errorx.New(errorx.KindNotFound, "the daemon holds no such bot or message")
	// ErrRefused is a message the daemon will never take.
	ErrRefused = errorx.New(errorx.KindInvalidArgument, "the daemon refuses the message")
)
