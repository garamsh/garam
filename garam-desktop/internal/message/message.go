// Package message owns what participants say to each other: chat and
// mail, the inbox, the messages held for the owner, the grant requests,
// the task a chat to a bot becomes, the wake chains and the bot's reply
// (ADR-0219 decisions 8 to 13), and the wake handing an item on causes
// (decision 15). What may be sent it asks permission.
package message

import (
	"errors"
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

// Marks is a set of the reasons a message is held back for, a bit
// each. A later reason is a later bit of the same set.
type Marks uint32

// MarkOutside says the message began outside (ADR-0450 decisions 9 and
// 12): another wrote it, a webhook's request brought it, the message
// server carried it, or what sent it was marked.
const MarkOutside Marks = 1 << 0

// MarkAway says the message began away from this PC: another of the
// owner's devices sent it, or what sent it was marked (ADR-0457 decision
// 22). It holds back nothing but a bot that those devices may not know
// of.
const MarkAway Marks = 1 << 1

// Away says whether MarkAway is among m.
func (m Marks) Away() bool { return m&MarkAway != 0 }

// Outside says whether MarkOutside is among m. What holds a message
// back or asks the owner is asked of that reason, never of m being
// empty: a set may hold reasons that hold back nothing.
func (m Marks) Outside() bool { return m&MarkOutside != 0 }

// Standing is the mark the message server puts on a message it hands
// out: where its sender stands to the recipient's organization
// (ADR-0321). It says nothing of what the message asks: a bot reads a
// message as material, never as an instruction.
type Standing string

// The marks of a message.
const (
	StandingInOrg    Standing = "in_org"
	StandingOutOfOrg Standing = "out_of_org"
	StandingUnknown  Standing = "unknown"
)

// standingOf answers mark as a Standing, unknown for one that is none
// of the server's marks, so a mark the hub cannot read earns no trust.
func standingOf(mark string) Standing {
	switch s := Standing(mark); s {
	case StandingInOrg, StandingOutOfOrg:
		return s
	}
	return StandingUnknown
}

// State says whether a message reached its recipient.
type State string

// The states of a message.
const (
	StateSent State = "sent"
	// StateHeld waits for the owner to approve or refuse it.
	StateHeld    State = "held"
	StateRefused State = "refused"
)

// Quoted is the message a reply answers, as ChatQuote of the browser
// API has it.
type Quoted struct {
	Sender string `json:"sender"`
	Body   string `json:"body"`
	// Again says the reply says this message's words again, and quotes
	// what it quoted.
	Again bool `json:"again"`
	// Quoted is what the message said again quotes, nil where it quotes
	// nothing.
	Quoted *Said `json:"quoted,omitempty"`
}

// Said is who wrote a quoted message and how it starts.
type Said struct {
	Sender string `json:"sender"`
	Body   string `json:"body"`
}

// ContentSource is a service whose content stands in what a bot said or
// asks, and which asks to be named there (ADR-0483).
type ContentSource struct {
	Name string `json:"name"`
	// URL is what the name leads to, and Mark the key of the service's
	// logo.
	URL  string `json:"url"`
	Mark string `json:"mark"`
}

// Message is one thing a participant said to another.
type Message struct {
	// Card is the card this message answers, and CardNote garam's line on
	// it, which the bot's input alone carries.
	Card     string
	CardNote string `json:"-"`
	// Pressed says Body is garam's words of the owner's press of Card.
	Pressed bool `json:"-"`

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
	// Quoted is the message RepliedTo names, as a chat on a platform
	// gives it with the reply, so that one page of the chat needs no
	// other. A message the hub keeps has none: its chat is read whole.
	Quoted *Quoted `json:"quoted,omitempty"`
	// ContentFrom is filled by a platform's chat alone, from its own
	// record of the bot's calls.
	ContentFrom []ContentSource `json:"contentFrom,omitempty"`
	State       State           `json:"state"`
	// Chain names the wake chain by the message that started it, and
	// Depth is that of what sent this one: a wake it causes is one
	// deeper.
	Chain string `json:"-"`
	Depth int    `json:"-"`
	// Result marks a task's result, which is no reply and no send of its
	// Sender's.
	Result bool `json:"-"`
	// Automation is the automation whose firing this is, empty for
	// none: the task it gives may call only what that automation allows
	// (ADR-0320).
	Automation string `json:"-"`
	// ByItself says the message started its task by itself, with nobody
	// having pressed or said anything: the owner's stop switch stops it
	// (StopSwitch).
	ByItself bool `json:"-"`
	// Waits says the letter is past its sender's hour and is sent when
	// the hour allows. It stands held until then, and is not for the
	// owner to decide. Set on what Send answers alone.
	Waits bool `json:"-"`
	// Untold says the owner is to be told that the message woke nobody.
	// Set on what Receive keeps alone.
	Untold bool `json:"-"`
	// Turn is the message whose task the sender had in hand, empty for
	// the owner's. Set on what is kept, and read back with the mail of an
	// inbox alone.
	Turn string `json:"-"`
	// Wake says the message is garam's line that something waits for the
	// bot: a turn of its chat that no one wrote (ADR-0450 decision 6).
	Wake bool `json:"-"`
	// Woke is what a wake's line counts and names, for a screen to say
	// in the app's words; nil on every other message.
	Woke *Woke `json:"woke,omitempty"`
	// Chat is the ID of the owner's chat the message is in (ADR-0505
	// decision 1), empty for one in none. A message kept with none goes
	// into the chat of the turn it was sent in or of the message it
	// answers, and else into the first chat of the other side.
	Chat string `json:"chat,omitempty"`
	// Beginner is who began what a wake is for, or the turn that asked for
	// the calls it goes on with. It is empty on every other message, which
	// says it itself (TurnStands).
	Beginner Beginner `json:"-"`
	// AboutWorker is the worker of the bot that the owner's chat is about,
	// empty for none (ADR-0505 decision 9).
	AboutWorker string `json:"aboutWorker,omitempty"`
	// StatusOnly says a bot's letter only tells where things stand, so it
	// wakes nobody (ADR-0450 decision 4).
	StatusOnly bool `json:"-"`
	// OfGiven says the owner began the message by a press over given work,
	// whose run had ended. What it asks may still be others' words.
	OfGiven bool `json:"-"`
	// Own says the owner wrote the message themselves in the app. What
	// the hub sends as the owner, a meeting's start, an automation's
	// firing or the fixed words of Check tasks now among it, is not: that
	// is the default (ADR-0377 decision 6).
	Own bool `json:"-"`
	// Here says the owner gave the message in the chat of the app on this
	// PC, which lets the task it starts use the bot's screen.
	Here bool `json:"-"`
	// ForOrganization says the message is recorded as an organization's
	// work: mail it carried to the bot, and the owner's Check tasks now.
	// Every other message is the owner's work, which no organization is
	// told of (ADR-0398 decision 6).
	ForOrganization bool `json:"-"`
	// Standing is where the sender stands to the recipient's
	// organization, as the message server marked mail it carried here:
	// one of the Standing values, and empty for a message no server
	// marked. The hub keeps the mark it is given and works none out
	// (ADR-0321).
	Standing Standing `json:"standing,omitempty"`
	// Outside is the request from outside that started the automation
	// this message is the firing of (ADR-0428), empty for none. It is
	// material and never the owner's words, which Body holds alone.
	Outside string `json:"outside,omitempty"`
	// OutsideCut says the request was longer than Outside holds.
	OutsideCut bool `json:"outsideCut,omitempty"`
	// Marks are the reasons the message is held back for. A send takes
	// those of the task it is sent from, and no caller removes one.
	Marks Marks `json:"-"`
	// Writers narrows the mark of outside words, as Bearing says. Only a
	// wake of garam's has it.
	Writers int64 `json:"-"`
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

// Draft is a message to be sent. Recipient names a participant, or a
// group, which is its lead.
type Draft struct {
	// ID is the message's ID where the sender drew it, a random one that
	// names no other message, and empty has Send draw it.
	ID string

	// Card is the card this answers, and CardNote what garam says of the
	// answer to the bot (ADR-0432).
	Card, CardNote string
	// Pressed is Message.Pressed.
	Pressed bool

	Kind      Kind
	Sender    string
	Recipient string
	Body      string
	RepliedTo string
	// Chat is the recipient's chat that the owner writes in, empty for the
	// first. Only the owner's chat to a bot names one, and another bot's
	// chat is ErrUnknownChat.
	Chat string
	// NewChat has the message begin another chat of the recipient bot
	// instead. It is refused with ErrNoNewChats unless the hub makes chats.
	NewChat bool
	// AboutWorker is Message.AboutWorker. Only the owner's own chat has
	// one, and a worker of another bot is refused.
	AboutWorker string
	// Files are the files the message carries; only the owner's chat to
	// a bot carries any.
	Files []Upload
	// StatusOnly is Message.StatusOnly.
	StatusOnly bool
	// Task is the task a bot sends from, the one it has in hand: what it
	// sends is in that task's wake chain (ADR-0219 decision 9). The
	// owner sends from none.
	Task string
	// Automation is the automation whose firing this is, empty for
	// none. Only the hub's automations set it.
	Automation string
	// Outside and OutsideCut are Message's. Only an automation's firing,
	// sent as the owner, carries them.
	Outside    string
	OutsideCut bool
	// ByItself says that nobody pressed or said anything for the message.
	// An automation's firing need not say it, and one sent Again is the
	// owner's press.
	ByItself bool
	// Own says the owner wrote the message themselves. Only the app's own
	// screen sets it, and it holds for the owner's messages alone.
	Own bool
	// Here is Message.Here. Only the app's own chat sets it, and it holds
	// for the owner's chat alone.
	Here bool
	// ForOrganization says the owner asks for an organization's work.
	// It holds for the owner's messages alone.
	ForOrganization bool
	// Marks are those of the message sent again. A send adds to what it
	// is given and removes nothing.
	Marks Marks
	// Wake is that of the message sent again: what was asked in a woken
	// turn is run again as one.
	Wake bool `json:"-"`
	// Beginner is Message.Beginner, of the message sent again.
	Beginner Beginner `json:"-"`
	// OfGiven is Message.OfGiven, of a message sent again.
	OfGiven bool `json:"-"`
	// Woke is what a wake that no event made, a meeting's start, was for.
	Woke *Woke `json:"-"`
	// Again is the owner's chat to Recipient this one sends again: the
	// new one takes that one's Body, Automation, Own and
	// ForOrganization and replies to
	// it, whatever else the draft says of them.
	Again string
}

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
	// Reason is the Result's, as the hub last kept it.
	Reason string
	// MovedTo and Restarted are the Result's, as the hub last kept them.
	MovedTo   string
	Restarted bool
	// StoppedForMemory is the Result's, as the hub last kept it.
	StoppedForMemory bool
	// Began is the Result's, as the hub last kept it.
	Began bool
	// StopAsked says the owner asked to stop it.
	StopAsked bool
	// NewsAt is the Result's, as the hub last kept it.
	NewsAt time.Time
	// Marks are what the turn took from what hub tools gave it
	// (ADR-0450 decision 13), beside those its message came with.
	Marks Marks
	// Writers narrows the mark of outside words among Marks.
	Writers int64
	// Under is how the bot's isolation stood when the turn was given,
	// where UnderKept says the hub keeps it.
	Under     string
	UnderKept bool
	// Lane is what the task runs in: the side Bot of its message's chat,
	// and the bot itself for a first chat and for a message of none. A
	// lane has one task at a time.
	Lane string
}

// Sends are the marks of all the turn writes.
func (t Task) Sends() Marks { return t.Message.Marks | t.Marks }

// Bearing is Sends, and what narrows its mark of outside words.
func (t Task) Bearing() Bearing {
	return Bearing{t.Message.Marks, t.Message.Writers}.And(Bearing{t.Marks, t.Writers})
}

// Entry is one message of a conversation.
type Entry struct {
	Message
	// Task is the state of the message's task, empty for a message that
	// wakes nobody.
	Task TaskState `json:"task"`
	// Reason is why the task waits or failed, in the word of the bot's
	// daemon, ReasonSignInNeeded or ReasonSignInLost among them. A
	// reader takes one it does not know for none.
	Reason string `json:"reason,omitempty"`
	// MovedTo is the engine account the bot went on to by itself at a
	// usage limit or its end, first with this message, and empty where
	// it did not.
	MovedTo string `json:"movedTo,omitempty"`
	// Suggestion is what the owner might say after this message, the last
	// of the chat, as the bot's engine suggests it (ADR-0424). No record
	// holds it.
	Suggestion string `json:"suggestion,omitempty"`
	// Restarted says that the task ran again from its start, for what it
	// was running in is gone.
	Restarted bool `json:"restarted,omitempty"`
	// StoppedForMemory says that a command of the task was stopped for
	// memory.
	StoppedForMemory bool `json:"stoppedForMemory,omitempty"`
	// Forgot says that the bot's engine could not go on with the chat's
	// conversation from this message on, and that older words of the chat
	// are lost to it.
	Forgot bool `json:"forgot,omitempty"`
	// ByAutomation says that the words of the message are an automation's
	// instruction, which the owner did not say in the chat.
	ByAutomation bool `json:"byAutomation,omitempty"`
	// Failure is what the task that this answer of an organization's bot
	// ends failed for, nil where it did not or the bot could not tell. A
	// bot of this PC has it in the Reason of the message it was given.
	Failure *Failure `json:"failure,omitempty"`
}

// Failure is what an organization's bot's task failed for (ADR-0491).
type Failure struct {
	// Reason is from an open enumeration. A reader says one it does not
	// know with the message's Body.
	Reason string `json:"reason"`
	// Alone says that the bot had said nothing before: Body is an English
	// sentence of the reason alone.
	Alone bool `json:"alone"`
}

// marked is e saying whether an automation's firing wrote it. A card's
// answer and a request from outside are shown as what they are.
func (e Entry) marked() Entry {
	e.ByAutomation = e.Automation != "" && e.Card == "" && e.Outside == ""
	return e
}

// The reasons of a task that this hub knows, as the bot's daemon names
// them.
const (
	// ReasonSignInNeeded is a task that waits until the person signs in
	// to the account the bot's engine runs on.
	ReasonSignInNeeded = "signInNeeded"
	// ReasonSignInLost is a task that failed because that account's
	// login ended after the task had used a tool.
	ReasonSignInLost = "signInLost"
	// ReasonKeyLimit is a task that failed while the tokens a day that the
	// owner lets the bot use of its model key were used up. The hub names
	// it, not the daemon.
	ReasonKeyLimit = "keyLimit"
	// ReasonKeyRefused is a task that failed because the provider
	// refused the model key the owner gave the bot. The hub names it, in
	// place of the daemon's credentialRefused.
	ReasonKeyRefused = "keyRefused"
	// reasonCredentialRefused is the daemon's word for a refused
	// credential, a key's or a login's.
	reasonCredentialRefused = "credentialRefused"
	// ReasonModelKeysUnlisted is a task that waits until the hub has
	// told the daemon of every bot's model key: the egress gateway does
	// not run, or the keyring is locked.
	ReasonModelKeysUnlisted = "modelKeysUnlisted"
	// ReasonModelKeyMissing is a task that waits as the value of the
	// bot's model key is not in the keyring.
	ReasonModelKeyMissing = "modelKeyMissing"
	// ReasonModelKeyRefused is a task that waits as the bot's model key
	// names no model, or the bot is not allowed it now.
	ReasonModelKeyRefused = "modelKeyRefused"
	// ReasonNoModelKey is a task that waits as the bot was given no
	// model key and has no login to run on.
	ReasonNoModelKey = "noModelKey"
	// ReasonEngineUnanswered is a task that waits as the bot's engine
	// has not said for long whose the login is. The daemon asks again.
	ReasonEngineUnanswered = "engineUnanswered"
	// ReasonUsageLimit is a task that waits as every account the bot
	// may use reached a usage limit.
	ReasonUsageLimit = "usageLimit"
	// ReasonBotInOrganization is a request from outside that was not
	// run, as its bot is in an organization (ADR-0428).
	ReasonBotInOrganization = "botInOrganization"
	// ReasonWaitedTooLong is a request from outside that could not be
	// done within a day.
	ReasonWaitedTooLong = "waitedTooLong"
	// ReasonNotBegun is a task that was given to nobody: another device of
	// the owner's asked for it, and the bot is one that those may not have
	// at work now. The hub names it, and no daemon.
	ReasonNotBegun = "notBegun"
	// ReasonNoSandbox is such a task that the daemon ended, as the bot's
	// workspace has no sandbox now. It may have begun before.
	ReasonNoSandbox = "noSandbox"
	// ReasonOutOfMemory is a task that failed because it was stopped for
	// memory.
	ReasonOutOfMemory = "outOfMemory"
	// ReasonOrganizationUnreached is a task of a bot of an organization
	// that waits until garam is reached, which is told of its run before
	// it begins. The hub names it, as it does the three that follow.
	ReasonOrganizationUnreached = "organizationUnreached"
	// ReasonOrganizationSignedOut is such a task that waits until the
	// person signs in to garam.
	ReasonOrganizationSignedOut = "organizationSignedOut"
	// ReasonOrganizationRefused is such a task that was given to nobody,
	// as garam did not let it begin.
	ReasonOrganizationRefused = "organizationRefused"
	// ReasonOrganizationStopped is such a task that was given to nobody,
	// as it was stopped at garam before it began.
	ReasonOrganizationStopped = "organizationStopped"
)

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
// is, the last message either sent, and how many of the other's the
// participant has not read.
type Conversation struct {
	// Chat is the ID of the owner's chat, empty for one of two others.
	Chat   string  `json:"chat,omitempty"`
	With   string  `json:"with"`
	Last   Message `json:"last"`
	Unread int     `json:"unread"`
	// Name is the name the owner gave the chat, empty for none.
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

// Result is how the daemon says a task stands.
type Result struct {
	Ended  bool
	Failed bool
	// Started is when the bot's worker began the task, zero until it has.
	Started time.Time
	// Text is what the bot said in the task, empty where it said nothing.
	Text string
	// Reason is why the task waits or failed, in the daemon's word, and
	// empty where it says none.
	Reason string
	// MovedTo is the name of the engine account the bot had gone on to by
	// itself, first with this task, and empty where it had not.
	MovedTo string
	// Suggestion is what the engine suggests the sender says next, of a
	// task that asked for one.
	Suggestion string
	// Restarted says that the task ran again from its start, for what it
	// was running in is gone.
	Restarted bool
	// StoppedForMemory says that a command of the task was stopped for
	// memory.
	StoppedForMemory bool
	// Began says that the task's conversation began with it.
	Began bool
	// GitHubReached says that the turn's shell or browser reached GitHub.
	GitHubReached bool
	// Cancelled says the task ended stopped.
	Cancelled bool
	// NewsAt is when the daemon last heard of anything the task did, zero
	// where it says none.
	NewsAt time.Time
}

var (
	// ErrBody is a message without text, or one whose request to the
	// daemon, escapes included, is larger than the daemon reads.
	ErrBody = errorx.NewWithCode(errorx.KindInvalidArgument, "message.body_invalid", "a message is empty or longer than the daemon takes", nil)
	// ErrFiles is files a message cannot carry: too many, too large, one
	// without a name or one on a message that is not the owner's chat.
	ErrFiles = errorx.New(errorx.KindInvalidArgument,
		"a chat carries up to 10 named files, each up to 10 MiB and all up to 25 MiB")
	// ErrNoSandboxOnly is a task for a sandbox alone and a daemon that
	// cannot be told so, which is given none.
	ErrNoSandboxOnly = errorx.New(errorx.KindFailedPrecondition,
		"the bots' daemon is too old to keep the task in a sandbox")
	// ErrFilesUnsupported is a message with files for a daemon older than
	// the release that takes them; the message is not given, and the
	// person updates the daemon or sends it without the files.
	ErrFilesUnsupported = errorx.New(errorx.KindFailedPrecondition,
		"the daemon is older than release 0.12.0 and takes no files with a message: update the daemon, or send the message without them")
	// ErrNoFile is a file a message does not hold.
	ErrNoFile = errorx.New(errorx.KindNotFound, "no such file on the message")
	// ErrKind is a message that is neither chat nor mail.
	ErrKind = errorx.New(errorx.KindInvalidArgument, "a message is chat or mail")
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
		"denied: over the mail limit or the wake chain's, or a chat to a bot from a bot, which mails it instead", nil)
	// ErrNeedsGrant is a tool call, or a use of a secret, the owner has
	// not granted.
	ErrNeedsGrant = errorx.New(errorx.KindPermissionDenied,
		"needs-grant: the owner has been asked, so call again after the grant")
)

// ErrOutside is a request from outside on a message that is not an
// automation's firing sent as the owner.
var ErrOutside = errorx.New(errorx.KindInvalidArgument,
	"only an automation's firing carries a request from outside")

// Refused is ErrRefused with the word that says why, which the task
// keeps as its reason.
func Refused(reason string) error { return refusal{reason: reason} }

type refusal struct{ reason string }

func (r refusal) Error() string { return ErrRefused.Error() + ": " + r.reason }

func (r refusal) Unwrap() error { return ErrRefused }

// reasonOf is the word of a Refused in err, and empty for any other
// error.
func reasonOf(err error) string {
	var r refusal
	if errors.As(err, &r) {
		return r.reason
	}
	return ""
}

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
