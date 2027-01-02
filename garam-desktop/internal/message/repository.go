package message

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Repository keeps messages, tasks and grant requests.
//
// Where a method takes the two sides of a conversation and one of them is
// the owner, the other names one chat of the owner's: a chat's ID, which
// for a bot's first chat is the bot's.
type Repository interface {
	// Chats answers bot's chats, the first one first and then in the
	// order they were made. Chat answers one, or ErrUnknownChat.
	Chats(ctx context.Context, bot string) ([]Chat, error)
	Chat(ctx context.Context, id string) (Chat, error)
	// ChatOfSide answers the chat the side Bot side holds, and false
	// where it holds none.
	ChatOfSide(ctx context.Context, side string) (Chat, bool, error)
	// ChatSides answers the side Bots of the chats, by bot.
	ChatSides(ctx context.Context) (map[string][]string, error)
	// JoinLane has the tasks that wait in lane wait in into.
	JoinLane(ctx context.Context, lane, into string) error
	// ChatWaits reports whether a task of the chat waits or is given in
	// lane.
	ChatWaits(ctx context.Context, chat, lane string) (bool, error)
	// RestingChats answers the further chats that had no turn since before
	// and that nothing of theirs waits on.
	RestingChats(ctx context.Context, before time.Time) ([]RestingChat, error)
	// AddToNewChat is Add of the first message of another chat of its
	// recipient, made with it under the name given, by m.Chat.
	AddToNewChat(ctx context.Context, name, sideBot string, m Message, bot string) error
	// TurnChats answers what was chatted to recipient in the turn that
	// is the task id, in order, and left the hub.
	TurnChats(ctx context.Context, id, recipient string) ([]Message, error)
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
	Conversation(ctx context.Context, a, b string) ([]Entry, error)
	// AddTaskSend counts what bot sent another in a task at at to its
	// mail of the hour.
	AddTaskSend(ctx context.Context, bot string, at time.Time) error
	// AddToolUse keeps a bot's call of a tool.
	AddToolUse(ctx context.Context, u ToolUse) error
	// Events answers the tool uses of the tasks the two chatted, and the answers other bots sent into those tasks' wake
	// chains, in order.
	Events(ctx context.Context, a, b string) ([]Event, error)
	// Conversations answers every chat participant takes part in, the latest first.
	Conversations(ctx context.Context, participant string) ([]Conversation, error)
	// Inbox answers the mail recipient received, in order.
	Inbox(ctx context.Context, recipient string) ([]Mail, error)
	// Exchanged answers the mail participant sent or received, in
	// order. What it sent reads as read: only its recipient marks one.
	Exchanged(ctx context.Context, participant string) ([]Mail, error)
	// Unread counts the mail recipient has not read.
	Unread(ctx context.Context, recipient string) (int, error)
	// Read marks the mail id read. It reports false for none of
	// recipient's.
	Read(ctx context.Context, recipient, id string) (bool, error)
	// ReadChat marks read what sender chatted to recipient.
	ReadChat(ctx context.Context, recipient, sender string) error
	// SetChat keeps what the owner changes of the chat id, and makes a
	// participant's first chat where there is none.
	SetChat(ctx context.Context, id string, change ChatChange) error
	// SetSuggestions keeps whether the bot is asked for suggestions.
	SetSuggestions(ctx context.Context, bot string, on bool) error
	// Suggestions reports whether the bot is asked for suggestions.
	Suggestions(ctx context.Context, bot string) (bool, error)
	// ChatMessages answers the messages of the chat between a and b, in
	// order, held and refused ones among them.
	ChatMessages(ctx context.Context, a, b string) ([]ChatMessage, error)
	// EndChatTasks ends the tasks of the messages ids that were not given.
	EndChatTasks(ctx context.Context, ids []string) error
	// BeginDeletion keeps that the deletion of the chat id was asked for
	// at, until EndDeletion, drops the chat's conversation, so that what
	// is said from then on begins another, and answers what it takes.
	// Asking again moves the bounds to at.
	BeginDeletion(ctx context.Context, id string, at time.Time) (ChatCut, error)
	// CutMessages answers the messages cut takes, in order.
	CutMessages(ctx context.Context, cut ChatCut) ([]ChatMessage, error)
	// DeleteCut deletes the messages ids, and what bots wrote to the owner
	// in their turns, with their files, tasks, tool uses and work. In the
	// same step it removes the name the owner did not give the chat, the
	// chat where nothing is left of it, and the messages from what the
	// deletion kept still takes. It answers ErrDeletedAgain, and deletes
	// nothing, where the deletion kept is no longer cut.
	DeleteCut(ctx context.Context, cut ChatCut, ids []string) error
	// DeferDeletion keeps that finishing the chat's deletion failed, to be
	// tried again at next.
	DeferDeletion(ctx context.Context, id string, next time.Time) error
	// EndDeletion drops what BeginDeletion kept of the chat id and empties
	// the log of what was deleted with it.
	EndDeletion(ctx context.Context, id string) error
	// Deletions answers the deletions begun and not ended.
	Deletions(ctx context.Context) ([]ChatCut, error)
	// KeepLeft keeps what the deletion cut left, until TakeLeft.
	KeepLeft(ctx context.Context, cut ChatCut, left Deletion) error
	// TakeLeft answers what the deletions of bot's chats left, once.
	TakeLeft(ctx context.Context, bot string) (Deletion, error)
	// ChatConversation answers the name of the conversation the engine
	// continues for the chat id, which is fresh where it has none yet and
	// where no message of the chat was given under the one it has.
	ChatConversation(ctx context.Context, id, fresh string) (string, error)
	// Turns answers the latest messages of the chat the message before is
	// in that came before it, at most limit, the latest first: what the
	// owner wrote there themselves and what bot said in the tasks of it,
	// and nothing an automation or a request from outside brought.
	Turns(ctx context.Context, bot, before string, limit int) ([]Message, error)
	// TurnOf keeps that the task id is a turn of conversation, and that
	// the bot forgets some of the chat if the conversation begins anew
	// with it: cut says that not all is given again, and it held more
	// where the last turn done went on with one before it.
	TurnOf(ctx context.Context, id, conversation string, cut bool) error
	// Began keeps that the conversation of the task id began with it.
	Began(ctx context.Context, id string) error
	// Letters answers the unread messages of other bots that wait to
	// wake bot, in order.
	Letters(ctx context.Context, bot string) ([]WakeEvent, error)
	// Held answers the held messages, in order.
	Held(ctx context.Context) ([]Message, error)
	// Release sends the held message id, which wakes nobody. It reports
	// false for one that is not held.
	Release(ctx context.Context, id string) (bool, error)
	// Refuse refuses the held message id. It reports false for one that
	// is not held.
	Refuse(ctx context.Context, id string) (bool, error)
	// Running answers the task in hand of the lane: the given one, or
	// else the oldest pending one, which a tool call can come from before
	// it is recorded as given. It reports false for a lane with none. The
	// lane of a bot's first chat is the bot's ID.
	Running(ctx context.Context, lane string) (Task, bool, error)
	// InHand answers the task in hand of each lane of bot's.
	InHand(ctx context.Context, bot string) ([]Task, error)
	// Wakes counts the wakes of chain.
	Wakes(ctx context.Context, chain string) (int, error)
	// MarkTurn adds marks to the turn of bot that is task. TurnMarks
	// answers its marks, those of its message among them. Both are
	// ErrNoTask where bot has no such task.
	MarkTurn(ctx context.Context, bot, task string, marks Marks) error
	TurnMarks(ctx context.Context, bot, task string) (Marks, error)
	// MarkItems adds marks to each item, and ItemsMarked answers the
	// marks of them together. An empty item is none.
	MarkItems(ctx context.Context, items []string, marks Marks) error
	ItemsMarked(ctx context.Context, items []string) (Marks, error)
	// BegunOutside answers whether chain holds a request that came from
	// outside.
	BegunOutside(ctx context.Context, chain string) (bool, error)

	// StopSwitch answers the owner's stop switch.
	StopSwitch(ctx context.Context) (StopSwitch, error)
	// SetStopSwitch turns the stop switch on or off at at. Turning it on
	// keeps in the same step that each unended task that started by
	// itself is asked to stop, as AskStop does.
	SetStopSwitch(ctx context.Context, on bool, at time.Time) error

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

	// AddAsk keeps the open ask a and withdraws the bot's other open
	// asks, so a bot has one.
	AddAsk(ctx context.Context, a Ask) error
	// Asks answers the open asks, oldest first.
	Asks(ctx context.Context) ([]Ask, error)
	// OpenAsk answers the open ask id, or ErrUnknown.
	OpenAsk(ctx context.Context, id string) (Ask, error)
	// AnswerAsk keeps the answer of a, which names the ask that was
	// open. It reports false for one that is not.
	AnswerAsk(ctx context.Context, a Ask) (bool, error)
	// ReopenAsk opens the answered ask id again, false where it is not
	// answered or the bot has another open ask.
	ReopenAsk(ctx context.Context, id string) (bool, error)

	// Heads answers each bot's one task that has not ended: the given
	// one, or else the oldest pending one.
	Heads(ctx context.Context) ([]Task, error)
	// Waiting answers the bot's tasks that wait in the hub, oldest first.
	Waiting(ctx context.Context, bot string) ([]Task, error)
	// Given records that the daemon holds the task id.
	Given(ctx context.Context, id string) error
	// KeepTurnUnder keeps how the bot's isolation stood when the task id
	// was first given.
	KeepTurnUnder(ctx context.Context, id, isolation string) error
	// Started keeps that the bot's worker began the task id at at, and
	// leaves the first start of one it began before.
	Started(ctx context.Context, id string, at time.Time) error
	// Reason keeps why the task id waits, empty for one that waits for
	// nothing the daemon names.
	Reason(ctx context.Context, id, reason string) error
	// Moved keeps the engine account the bot had gone on to by itself
	// when it handled the task id.
	Moved(ctx context.Context, id, account string) error
	// Restarted records that the task of the message ran again from its
	// start.
	Restarted(ctx context.Context, id string) error
	// StoppedForMemory records that a command of the message's task was
	// stopped for memory.
	StoppedForMemory(ctx context.Context, id string) error
	// Finish ends the task id in state for reason and keeps reply, where there is
	// one, in one step. A reply that has the identifier of a kept message
	// makes that message the reply. It reports false, and keeps nothing, for a task
	// that had ended.
	Finish(ctx context.Context, id string, state TaskState, reason string, reply *Message) (bool, error)
	// Untaken answers the ended tasks whose result the daemon may hold.
	Untaken(ctx context.Context) ([]Task, error)
	// Taken records that the daemon holds the task id no longer.
	Taken(ctx context.Context, id string) error

	// Task answers the task of the message id, or ErrUnknown.
	Task(ctx context.Context, id string) (Task, error)
	// NameWork keeps what the bot named the work of the task id.
	NameWork(ctx context.Context, id, name string, done, total *int) error
	// News keeps when the daemon last heard of the task id.
	News(ctx context.Context, id string, at time.Time) error
	// AskStop keeps whether the owner asked to stop the task id. One
	// asked is owed to the daemon until StopSent.
	AskStop(ctx context.Context, id string, asked bool) error
	// StopSent keeps that the daemon heard the stop of the task id.
	StopSent(ctx context.Context, id string) error
	// StopsOwed answers the unended tasks whose stop the daemon has not
	// heard, oldest first.
	StopsOwed(ctx context.Context) ([]Task, error)
	// Ended keeps that the task id ended at at, and leaves an end it
	// keeps already.
	Ended(ctx context.Context, id string, at time.Time) error
	// Revision answers the revision of the steps kept of the task id, 0
	// for none.
	Revision(ctx context.Context, id string) (int64, error)
	// KeepSteps keeps the changed steps of the task id, within the sizes
	// a work keeps (ADR-0417 decision 3).
	KeepSteps(ctx context.Context, id string, changes StepChanges) error
	// Steps answers the kept steps of the task id, in the order they
	// started.
	Steps(ctx context.Context, id string) ([]Step, error)
	// DropOutputs drops the output of the steps that ended before before,
	// and keeps its size.
	DropOutputs(ctx context.Context, before time.Time) error
	// Works answers every work that has not ended, and those that ended
	// after since, in the order of their messages.
	Works(ctx context.Context, since time.Time) ([]Work, error)
	// ChatWorks answers the works of the chat id, in the order of their
	// messages; a first chat's include those of no chat of its bot's.
	ChatWorks(ctx context.Context, id string) ([]Work, error)
	// WorksOf answers the works of those of messages that have one.
	WorksOf(ctx context.Context, messages []string) ([]Work, error)

	// Unnotified answers the chats sent to a person by another, replies
	// and hand-offs among them, nobody was told of, in order.
	Unnotified(ctx context.Context) ([]Message, error)
	// Notified records that the person was told of the message id. It
	// reports false for one that was recorded before.
	Notified(ctx context.Context, id string) (bool, error)
	// Queued answers the letters that wait for their sender's hour, the
	// oldest first.
	Queued(ctx context.Context) ([]Message, error)
	// Queues reports whether a letter of sender's still waits.
	Queues(ctx context.Context, sender string) (bool, error)
	// DropQueued refuses a letter that waits, as the hub and not the
	// owner: it says nothing of what the owner allows.
	DropQueued(ctx context.Context, id string, at time.Time) error
	// SendQueued sends a letter that waits, and keeps at as when.
	SendQueued(ctx context.Context, id string, at time.Time) error
	// SettleWakes drops what a wake whose turn ended announced and what
	// the bot read before any wake, releases what a wake that did not
	// end announced, and forgets the wakes no limit counts at now.
	SettleWakes(ctx context.Context, now time.Time) error
	// WakeOff says whether the owner turned off that other bots wake bot.
	WakeOff(ctx context.Context, bot string) (bool, error)
	SetWakeOff(ctx context.Context, bot string, off bool) error
	// AddTaskEvent keeps a task's event, and SeenTask drops those of
	// the page that wait to wake bot.
	AddTaskEvent(ctx context.Context, e WakeEvent) error
	// AddOwnerEvent keeps e, what the owner's act reaches its bot by,
	// and that the act was told of, both or neither. An act told of
	// before adds nothing, and told adds no event.
	AddOwnerEvent(ctx context.Context, e WakeEvent, act string, told bool) error
	// ActsSince answers since when the owner's acts are told of.
	ActsSince(ctx context.Context) (time.Time, error)
	SeenTask(ctx context.Context, bot, page string, upTo int64) error
	// LastWakeEvent answers the newest event kept, 0 for none.
	LastWakeEvent(ctx context.Context) (int64, error)
	// EventsOf answers what the wake announced, and TakeBackWake drops
	// the wake, releasing what it announced.
	EventsOf(ctx context.Context, wake string) ([]WakeEvent, error)
	TakeBackWake(ctx context.Context, wake string) error
	// WakeFailures answers how many wakes of bot failed in a row, and
	// when the last of them ended.
	WakeFailures(ctx context.Context, bot string) (int, time.Time, error)
	// Unended says whether a task of a message of the automation's is
	// pending or given.
	Unended(ctx context.Context, automation string) (bool, error)
	// GivenTasks counts the tasks a daemon was given that have not ended.
	GivenTasks(ctx context.Context) (int, error)
	Askers(ctx context.Context, bot string) ([]Asker, error)
	SetAsker(ctx context.Context, bot string, asker Asker) error
	RemoveAsker(ctx context.Context, bot, asker string) error
	// StartRequests keeps starts of bot's as started, each only where its
	// asker's requests start by themselves now.
	StartRequests(ctx context.Context, bot string, starts []Started) error
	// StartedBy answers who started the request ref of bot's and is still
	// on its list.
	StartedBy(ctx context.Context, bot, ref string) ([]string, error)
	// HoldRequest keeps the message ref of sender's for the owner's press
	// to start bot, and HeldRequests answers those.
	HoldRequest(ctx context.Context, bot, ref, sender string) error
	HeldRequests(ctx context.Context, bot string) ([]WakeEvent, error)
	HeldRequest(ctx context.Context, bot, ref string) (WakeEvent, bool, error)
	// Pressable answers the bots for which a request is held or pressed,
	// and ForgetPresses ends both of one.
	Pressable(ctx context.Context) ([]string, error)
	ForgetPresses(ctx context.Context, bot string) error
	// UnannouncedLetters answers the letters no wake has named, but those
	// the owner pressed.
	UnannouncedLetters(ctx context.Context) ([]WakeEvent, error)
	// PressRequest has a held request wake bot, and keeps the press with
	// the digest of what the owner saw, which PressedDigest answers,
	// empty where none was pressed.
	PressRequest(ctx context.Context, bot, ref, digest string, at time.Time) error
	PressedDigest(ctx context.Context, bot, ref string) (string, error)
	// ForgetWakes drops what is kept of waking a bot that is gone.
	ForgetWakes(ctx context.Context, bot string) error
	// WakeEvents answers what waits to be announced to a bot with no
	// task, the oldest first.
	// A wait is listed once now has reached its time.
	WakeEvents(ctx context.Context, now time.Time) ([]WakeEvent, error)
	// AddWait keeps a wait, Waits lists those of bot not yet announced,
	// and CancelWait drops one of them, saying whether there was one.
	AddWait(ctx context.Context, e WakeEvent) error
	Waits(ctx context.Context, bot string) ([]Wait, error)
	CancelWait(ctx context.Context, bot, id string) (bool, error)
	// KeepWaitUnder keeps that bot's wait id was made under isolation.
	KeepWaitUnder(ctx context.Context, bot, id, isolation string) error
	// HeldWaits lists those of every bot, the nearest first.
	HeldWaits(ctx context.Context) ([]Wait, error)
	// Watches lists the watched waits not ended by now, Watching keeps
	// what reads one, and EndWatch ends one and makes it due.
	Watches(ctx context.Context, now time.Time) ([]Watch, error)
	Watching(ctx context.Context, id, data string, seen time.Time) error
	EndWatch(ctx context.Context, id, how string, now time.Time) error
	// AddWorkerEvent keeps e to wake the worker's lead, once for a turn,
	// and SeenWorker has those of turns wake it no more: none kept yet, and
	// none whose wake was not given.
	AddWorkerEvent(ctx context.Context, e WorkerEvent) error
	SeenWorker(ctx context.Context, bot string, turns []string) error
	// WorkerLeads answers the bots an event of a worker waits for.
	WorkerLeads(ctx context.Context) ([]string, error)
	// QuietWorker has the event id wake nobody and wait for the bot's
	// next turn, and QuietWorkers answers those of bot.
	QuietWorker(ctx context.Context, id int64) error
	QuietWorkers(ctx context.Context, bot string) ([]WakeEvent, error)
	// ConversationOf answers the name of the conversation the turn went
	// on in, empty for none.
	ConversationOf(ctx context.Context, turn string) (string, error)
	// WorkerWakes counts the wakes by workers in bot's chat since the
	// owner last wrote in it.
	WorkerWakes(ctx context.Context, bot, chat string) (int, error)
	// DropWakeEvents forgets events that wake nobody.
	DropWakeEvents(ctx context.Context, ids []int64) error
	// AddWake keeps the wake m with its task, as the announcement of
	// events, counted against each of senders, and as one of the chat's
	// where workers made it.
	AddWake(ctx context.Context, m Message, events []int64, senders []string) error
	// WakesSince counts the wakes of bot made after since, and
	// WakesNaming those that named sender.
	WakesSince(ctx context.Context, bot string, since time.Time) (int, error)
	WakesNaming(ctx context.Context, bot, sender string, since time.Time) (int, error)
	// OwnersWord is when the owner last wrote to bot themselves, zero for
	// never.
	OwnersWord(ctx context.Context, bot string) (time.Time, error)
	// Announced reports whether the wake named the message ref.
	Announced(ctx context.Context, wake, ref string) (bool, error)
	// Limit keeps whether the hold of kind is on bot's wakes at now.
	Limit(ctx context.Context, bot string, kind LimitKind, held bool, now time.Time) error
	// ClaimLimited answers the holds the owner has not been told of.
	ClaimLimited(ctx context.Context, now time.Time) ([]Limited, error)
	// ClaimUntold answers once each message Add kept as Untold.
	ClaimUntold(ctx context.Context) ([]Unwoken, error)
	// Unqueue ends a letter's waiting for the hour and leaves it held,
	// counted in the hour of at.
	Unqueue(ctx context.Context, id string, at time.Time) error
}

// Permission is the one check, and the grant the owner's approval adds.
// permission.Service is it.
type Permission interface {
	permission.Checker
	Grant(ctx context.Context, g permission.Grant) error
}
