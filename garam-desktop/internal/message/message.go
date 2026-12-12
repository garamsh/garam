// Package message owns what participants say to each other: chat and
// mail, the inbox, the messages held for the owner, the grant requests,
// the task a chat to a bot becomes, the wake chains and the bot's reply
// (ADR-0219 decisions 8 to 13), and the wake handing an item on causes
// (decision 15). What may be sent it asks permission.
package message

import (
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Kind says whether a message wakes its recipient.
type Kind string

// The kinds of a message.
const (
	// KindChat wakes: a bot gets a task.
	KindChat Kind = "chat"
	// KindMail goes to the inbox and wakes nobody.
	KindMail Kind = "mail"
)

// State says whether a message reached its recipient.
type State string

// The states of a message.
const (
	StateSent State = "sent"
	// StateHeld waits for the owner to approve or refuse it.
	StateHeld    State = "held"
	StateRefused State = "refused"
)

// Message is one thing a participant said to another.
type Message struct {
	// ID is also the identifier of the message's task, where it has one.
	ID        string `json:"id"`
	Kind      Kind   `json:"kind"`
	Sender    string `json:"sender"`
	Recipient string `json:"recipient"`
	// Group is the group the message was addressed to, its Recipient
	// being the lead, or empty.
	Group string `json:"group"`
	Body  string `json:"body"`
	// RepliedTo is the message this one answers, empty for none.
	RepliedTo string    `json:"repliedTo"`
	SentAt    time.Time `json:"sentAt"`
	State     State     `json:"state"`
	// Chain names the wake chain by the message that started it, and
	// Depth is that of what sent this one: a wake it causes is one
	// deeper.
	Chain string `json:"-"`
	Depth int    `json:"-"`
	// Result marks a task's result, which is no reply and no send of its
	// Sender's.
	Result bool `json:"-"`
	// Item is the item a hand-off's wake is about, empty for any other
	// message. A hand-off is chat: it wakes a bot or notifies a person.
	Item string `json:"item,omitempty"`
	// Thread is the conversation of the owner and a bot the chat is in:
	// DefaultThread or the identifier of one of the bot's topic threads.
	Thread string `json:"thread,omitempty"`
	// Files lists what the message carries: name, type and size of each
	// attached file, in the order they were attached. Their bytes are
	// read through MessageService.MessageFile.
	Files []FileInfo `json:"files,omitempty"`
	// Uploads holds the bytes of the files a message being sent carries,
	// for the repository to keep with it; no message that was read has
	// them.
	Uploads []Upload `json:"-"`
}

// FileInfo is what a message says of one file attached to it.
type FileInfo struct {
	Name string `json:"name"`
	// Type is the file's media type.
	Type string `json:"type"`
	// Size is the file's bytes.
	Size int64 `json:"size"`
}

// Upload is a file attached to a message being sent.
type Upload struct {
	Name string `json:"name"`
	// Type is the file's media type, empty where it is not known.
	Type string `json:"type"`
	// Data is the file's bytes; the Wails bindings carry it as base64, a
	// third larger than the file, so the limits below bound the bytes
	// and not what crosses the page's IPC.
	Data []byte `json:"data"`
}

// The most files a message carries, and the most bytes of one file and
// of all of them.
const (
	MaxFiles     = 10
	MaxFileBytes = 10 << 20
	MaxFilesSize = 25 << 20
	// MaxFileName is the most bytes of a file's name, as the daemon counts
	// them (MSG-10).
	MaxFileName = 255
	// DefaultFileType is the type of a file sent with none.
	DefaultFileType = "application/octet-stream"
)

// DefaultThread is the identifier of a bot's default conversation. Every
// message is in one thread; the default has no record, each topic thread
// has one.
const DefaultThread = "default"

// ThreadTitleMax is the most runes of a topic thread's title.
const ThreadTitleMax = 80

// Thread is one conversation of the owner with a bot: its default one,
// or a topic of its own. A thread keeps its own messages and, in the
// bot's hand-off, its own context; SOUL and memory are the bot's.
type Thread struct {
	// ID is DefaultThread for a bot's default conversation.
	ID  string `json:"id"`
	Bot string `json:"bot"`
	// Title is empty for the default thread.
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
	// Closed is true for a topic thread that takes no new message.
	Closed bool `json:"closed"`
}

// Draft is a message to be sent. Recipient names a participant, or a
// group, which is its lead.
type Draft struct {
	Kind      Kind
	Sender    string
	Recipient string
	Body      string
	RepliedTo string
	// Thread is the thread of the owner's chat with a bot, and for a
	// bot's chat to the owner the thread it answers. Empty is the default
	// thread, except for a bot's chat to the owner from a task the owner
	// sent in a thread: that answers the task's thread.
	Thread string
	// Files are the files the message carries; only the owner's chat to
	// a bot carries any.
	Files []Upload
	// Task is the task a bot sends from, the one it has in hand: what it
	// sends is in that task's wake chain (ADR-0219 decision 9). The
	// owner sends from none.
	Task string
}

// Wake is the wake handing an item on causes (ADR-0219 decision 15),
// kept as chat from Actor to the owner of the process the item went to.
type Wake struct {
	// ID is the move's, and the kept message's: asked again, the wake
	// answers what it came to and wakes nobody twice.
	ID string
	// Actor is who handed the item on, and Task the task it has in hand,
	// empty for the owner.
	Actor string
	Task  string
	// From and To own the processes the item leaves and goes to, each a
	// participant or a group; From is empty for an item's creation.
	From string
	To   string
	Item string
	// Text is the woken one's chat: a bot's task input.
	Text string
}

// Woken is what a Wake came to.
type Woken string

// What a Wake comes to.
const (
	// WokenTask gave a bot a task.
	WokenTask Woken = "woken"
	// WokenNotified notifies a person.
	WokenNotified Woken = "notified"
	// WokenHeld waits for the owner's approval.
	WokenHeld Woken = "held"
	// WokenDenied is refused, and wakes nobody ever.
	WokenDenied Woken = "denied"
	// WokenNobody is a person handing an item to themself, who is told
	// nothing of what they did.
	WokenNobody Woken = "not-woken"
)

// Mail is one mail of an inbox.
type Mail struct {
	Message
	Read bool `json:"read"`
}

// RequestState says what the owner answered a grant request.
type RequestState string

// The states of a grant request.
const (
	RequestOpen    RequestState = "open"
	RequestGranted RequestState = "granted"
	RequestRefused RequestState = "refused"
)

// Request asks the owner for the grant a bot's tool call, or its use of
// a secret, lacked.
type Request struct {
	ID        string            `json:"id"`
	Principal string            `json:"principal"`
	Action    permission.Action `json:"action"`
	Resource  string            `json:"resource"`
	State     RequestState      `json:"state"`
	AskedAt   time.Time         `json:"askedAt"`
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
	// Started is whether the hub keeps the task's start.
	Started bool
}

// Entry is one message of a conversation.
type Entry struct {
	Message
	// Task is the state of the message's task, empty for a message that
	// wakes nobody.
	Task TaskState `json:"task"`
}

// EventKind says what happened in a conversation besides a message.
type EventKind string

// The kinds of a conversation's events.
const (
	// EventToolUse is a bot calling one of the hub's tools or a
	// connector's in the task a message gave it.
	EventToolUse EventKind = "toolUse"
	// EventAnswer is a message another bot sent the bot in answer to
	// what the task made it ask, in the wake chain the task started.
	EventAnswer EventKind = "answer"
	// EventWorkerStart is the bot's worker starting the task a message
	// gave it, as its daemon reports the start.
	EventWorkerStart EventKind = "workerStart"
)

// Event is one thing that happened in a conversation: a tool a bot
// used in a task, a worker starting a task, or another bot's answer to
// the bot.
type Event struct {
	ID   string    `json:"id"`
	Kind EventKind `json:"kind"`
	// Sender is the bot that used the tool or started the task, or the
	// other bot that answered.
	Sender string `json:"sender"`
	// Task is the message of the conversation the event came of.
	Task string `json:"task"`
	// Tool is the tool's name, for a tool use.
	Tool string `json:"tool,omitempty"`
	// Body is what the other bot answered, for an answer.
	Body string    `json:"body,omitempty"`
	At   time.Time `json:"at"`
}

// MaxToolUses is how many tool uses are kept for one conversation: the
// newest, the older ones are dropped as a new one is kept.
const MaxToolUses = 100

// MaxEvents is how many events Events answers: the newest.
const MaxEvents = 200

// ToolUse is a bot's call of a tool in a task, as kept.
type ToolUse struct {
	ID   string
	Bot  string
	Task string
	Tool string
	At   time.Time
}

// Conversation is the chat a participant has with another: who that
// is, and the last message either sent.
type Conversation struct {
	With string `json:"with"`
	// Thread is the thread of the chat; a bot's chats with the owner are
	// one conversation for each thread.
	Thread string  `json:"thread,omitempty"`
	Last   Message `json:"last"`
}

// Result is how the daemon says a task stands.
type Result struct {
	Ended  bool
	Failed bool
	// Started is when the bot's worker began the task, zero until it has.
	Started time.Time
	// Text is what the bot said in the task, empty where it said nothing.
	Text string
}

var (
	// ErrBody is a message without text, or one whose request to the
	// daemon, escapes included, is larger than the daemon reads.
	ErrBody = errorx.NewWithCode(errorx.KindInvalidArgument, "message.body_invalid", "a message is empty or longer than the daemon takes", nil)
	// ErrFiles is files a message cannot carry: too many, too large, one
	// without a name or one on a message that is not the owner's chat.
	ErrFiles = errorx.New(errorx.KindInvalidArgument,
		"a chat carries up to 10 named files, each up to 10 MiB and all up to 25 MiB")
	// ErrFilesUnsupported is a message with files for a daemon older than
	// the release that takes them; the message is not given, and the
	// person updates the daemon or sends it without the files.
	ErrFilesUnsupported = errorx.New(errorx.KindFailedPrecondition,
		"the daemon is older than release 0.12.0 and takes no files with a message: update the daemon, or send the message without them")
	// ErrNoFile is a file a message does not hold.
	ErrNoFile = errorx.New(errorx.KindNotFound, "no such file on the message")
	// ErrKind is a message that is neither chat nor mail.
	ErrKind = errorx.New(errorx.KindInvalidArgument, "a message is chat or mail")
	// ErrThread is a thread the chat cannot be in: none, another bot's,
	// or one given to a chat that is not between the owner and a bot.
	ErrThread = errorx.NewWithCode(errorx.KindNotFound, "message.thread_not_found", "no such conversation of that bot with the owner", nil)
	// ErrThreadClosed is a topic thread that was closed.
	ErrThreadClosed = errorx.NewWithCode(errorx.KindFailedPrecondition, "message.thread_closed", "the conversation is closed", nil)
	// ErrThreadTitle is a title that is empty or too long.
	ErrThreadTitle = errorx.NewWithCode(errorx.KindInvalidArgument, "message.thread_title", "a conversation's title is 1 to 80 characters", nil)
	// ErrDefaultThread is a change to the default conversation, which is
	// neither renamed nor closed.
	ErrDefaultThread = errorx.NewWithCode(errorx.KindFailedPrecondition, "message.thread_default", "the default conversation is neither renamed nor closed", nil)
	// ErrNoTask is a bot's send that names no task, or one the bot does
	// not have in hand: it would escape the wake chain's limits.
	ErrNoTask = errorx.New(errorx.KindFailedPrecondition, "a bot sends only from the task it has in hand")
	// ErrSender is a sender that is no participant but a group.
	ErrSender = errorx.New(errorx.KindInvalidArgument, "a group sends nothing")
	// ErrUnknown is a message, or a request, the hub does not hold as
	// asked: none, not the participant's, or answered before.
	ErrUnknown = errorx.New(errorx.KindNotFound, "no such message or request")
	// ErrDenied is a send or a tool call the hub refuses.
	ErrDenied = errorx.NewWithCode(errorx.KindPermissionDenied, "message.denied",
		"denied: over the mail limit or the wake chain's, or bots may not message each other", nil)
	// ErrNeedsGrant is a tool call, or a use of a secret, the owner has
	// not granted.
	ErrNeedsGrant = errorx.New(errorx.KindPermissionDenied,
		"needs-grant: the owner has been asked, so call again after the grant")
)

// The errors of Bots.
var (
	// ErrUnreachable is a daemon that cannot be asked now. The task
	// waits.
	ErrUnreachable = errorx.NewWithCode(errorx.KindUnavailable, "message.daemon_unreachable", "the daemon cannot be asked now", nil)
	// ErrGiven is an identifier the bot was given a message under before.
	ErrGiven = errorx.New(errorx.KindAlreadyExists, "the bot was given the message before")
	// ErrGone is a bot or a message the daemon does not hold.
	ErrGone = errorx.NewWithCode(errorx.KindNotFound, "message.gone", "the daemon holds no such bot or message", nil)
	// ErrRefused is a message the daemon will never take.
	ErrRefused = errorx.NewWithCode(errorx.KindInvalidArgument, "message.refused", "the daemon refuses the message", nil)
)
