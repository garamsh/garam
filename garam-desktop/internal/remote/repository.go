package remote

import (
	"context"
	"encoding/json"
	"time"

	format "github.com/garamsh/garam/lib/remote"
)

// Repository keeps what this PC knows of its devices, and none of their
// private keys.
type Repository interface {
	WordStore

	Use(ctx context.Context) (Use, error)
	// TurnOn records that remote use is on, with nothing stopped and no
	// removal.
	TurnOn(ctx context.Context) error
	// TurnOff records that it is off. What another device wrote and has
	// not begun will not.
	TurnOff(ctx context.Context) error
	// Stop has remote use stand still until Go, in place of any stop
	// there is.
	Stop(ctx context.Context, why Stopped) error
	// Go ends the stop that from has. One that came since stays.
	Go(ctx context.Context, from Use) error

	// Claimed records the session that says it is this PC.
	Claimed(ctx context.Context, session string) error

	// Tries are the wrong numbers typed at this PC.
	Tries(ctx context.Context) (format.Tries, error)
	KeepTries(ctx context.Context, tries format.Tries) error

	// Devices are the devices in state.
	Devices(ctx context.Context, state State) ([]Own, error)
	// Make keeps a new device, before any key of it is made.
	Make(ctx context.Context, folder, account string) error
	// Identify keeps the ID of a device that is made, and the first entry
	// of the list it begins, nil where it joins one.
	Identify(ctx context.Context, folder string, id format.Hash, entry *format.Signed) error
	// List makes the device that was made the one this PC is, following
	// f, and turns remote use on. The one before has ended.
	List(ctx context.Context, folder string, f Followed, own Document) error
	// End ends a device: what it followed is deleted, its keys are to be,
	// and what the others wrote to it and has not begun will not. The next
	// one serves no browser until the person says so. Where it was removed
	// by another device, at, remote use is off.
	End(ctx context.Context, folder string, removed time.Time) error
	// Forget deletes a device that ended, once its keys are deleted.
	Forget(ctx context.Context, folder string) error

	// Followed is the list a device follows.
	Followed(ctx context.Context, folder string) (Followed, error)
	// Follow adds the entries that follow those kept, puts leavings in
	// place of those kept, and forgets the key documents of the devices
	// that are not in listed.
	Follow(ctx context.Context, folder string, added []Entry, leavings []format.Signed, listed []format.Hash) error
	// Told records that the person saw which device an entry added.
	Told(ctx context.Context, folder string, sequence int64) error
	Documents(ctx context.Context, folder string) ([]Document, error)
	KeepDocument(ctx context.Context, folder string, d Document) error

	// Receiving are the receiving keys of a device, by number.
	Receiving(ctx context.Context, folder string) ([]Receiving, error)
	// AddReceiving keeps the number of a key before the key is made.
	AddReceiving(ctx context.Context, folder string, r Receiving) error
	// Published records that garam has the device's own key document, whose
	// key is number: every key before it was replaced at.
	Published(ctx context.Context, folder string, id format.Hash, number int64, at time.Time) error
	// ForgetReceiving deletes the row of a key, once the key is deleted.
	ForgetReceiving(ctx context.Context, folder string, number int64) error
}

// WordStore keeps what passes between this PC and its owner's other
// devices. A device is counted for from the first word on.
type WordStore interface {
	// SetWeb has this PC serve browsers, or not.
	SetWeb(ctx context.Context, on bool) error
	// Agreed records that garam's clock agreed with this PC's at now.
	Agreed(ctx context.Context, now int64) error
	// StopBy stops where a device named an entry that garam lacks. It
	// takes the place of no other stop.
	StopBy(ctx context.Context, by format.Hash) error

	// Peer is what is counted for a device, zero for one never heard of.
	Peer(ctx context.Context, folder string, id format.Hash) (Peer, error)
	Used(ctx context.Context, folder string, id format.Hash) ([]format.Row, error)
	// Take keeps all that an envelope did at once.
	Take(ctx context.Context, folder string, t Took) error
	// Receipt is the one that a used number was given, nil for none.
	Receipt(ctx context.Context, folder string, id format.Hash, number int64) (*Queued, error)

	// Queue keeps a kept word for a device under its next number.
	Queue(ctx context.Context, folder string, to format.Hash, word Queued) error
	// Outbox are the kept words a device does not have, by number.
	Outbox(ctx context.Context, folder string, to format.Hash) ([]Queued, error)
	// Ends records when a kept word ends.
	Ends(ctx context.Context, folder string, to format.Hash, number, until int64) error
	// Expire drops the kept words that ended before a time.
	Expire(ctx context.Context, folder string, to format.Hash, before int64) error
	// Tell keeps a kept word for each of words and, where met is a
	// browser, that the person was told at now that it met a limit, all
	// at once.
	Tell(ctx context.Context, folder string, words map[format.Hash]Queued, met *format.Hash, now int64) error
	// Stamp gives the time of the next envelope to a device and, but for
	// a kept one, its number. again is format.NextAt's.
	Stamp(ctx context.Context, folder string, to format.Hash, class format.Class, now int64) (number, at int64, again bool, err error)
	// Renew has every kept word to a device end anew.
	Renew(ctx context.Context, folder string, to format.Hash, until int64) error

	// Write queues a word of this PC's for another PC of the owner's and
	// keeps what it says, all at once.
	Write(ctx context.Context, folder string, to format.Hash, word Queued, w Wrote) error
	// WriteTakeBack queues a chat.take_back of the word of.
	WriteTakeBack(ctx context.Context, folder string, to format.Hash, word Queued, of format.RandomID) error
	// Wrote is what was said to another PC and is not among a chat's
	// items there, the first first.
	Wrote(ctx context.Context, folder string, to format.Hash) ([]Wrote, error)
	// Shown forgets the words that a chat there shows.
	Shown(ctx context.Context, folder string, to format.Hash, words []format.RandomID) error
	// Undelivered sets apart the words that will not be done, without the
	// bot they named.
	Undelivered(ctx context.Context, folder string, to format.Hash, words []format.RandomID) error
	// Unsendable drops a word that waits and can never be sent, and sets
	// it apart.
	Unsendable(ctx context.Context, folder string, to format.Hash, word format.RandomID) error
	// Age sets apart what was written longer than waiting before now and
	// still waits, which is then sent no more, and deletes what was kept
	// long enough, of every folder.
	Age(ctx context.Context, now int64, waiting time.Duration) error
	// Lost is every text of this PC's that will not be done, to whatever
	// PC, the first first; ForgetLost deletes one.
	Lost(ctx context.Context, folder string) ([]Wrote, error)
	ForgetLost(ctx context.Context, folder string, word format.RandomID) error

	// Word is how far a word of a device is, by its ID.
	Word(ctx context.Context, folder string, from format.Hash, word format.RandomID) (WordState, error)
	// Said are the words from other devices in a state, as they came.
	Said(ctx context.Context, state SaidState) ([]Said, error)
	SetSaid(ctx context.Context, message string, state SaidState) error
	// Drop deletes the words that began, and those that will not and whose
	// device nothing is kept of, but for the messages of kept.
	Drop(ctx context.Context, kept []string) error
	// Began are the messages of the words that began.
	Began(ctx context.Context) ([]string, error)
	// SaidIn are the words from other devices that messages are.
	SaidIn(ctx context.Context, messages []string) (map[string]Said, error)

	// Name gives each bot of shown and its chat a random ID, once, and has
	// its spans reach to now. The IDs and the spans of every other bot are
	// dropped, are to be deleted on each device that was told of it, and
	// its words that wait are undelivered. withdrawn says that there were
	// any.
	Name(ctx context.Context, shown Shown, now int64) (names Names, withdrawn bool, err error)

	// Chat is how far a device was told of a chat, which is counted from
	// then on.
	Chat(ctx context.Context, folder string, to format.Hash, bot string) (Told, error)
	// Number gives changes the device's own numbers and places. through
	// is the hub's number they reach to.
	Number(ctx context.Context, folder string, to format.Hash, bot string, changes []MessageChange, through int64) error
	// Preview records the message that a browser was given as the last of
	// a chat.
	Preview(ctx context.Context, folder string, to format.Hash, bot, message string) error
	// ToldOf are those of messages that a device was told of.
	ToldOf(ctx context.Context, folder string, to format.Hash, bot string, messages []string) (map[string]bool, error)
	// Heard forgets the messages that are gone, up to a change the device
	// has.
	Heard(ctx context.Context, folder string, to format.Hash, bot string, change int64) error
	// Items are at most limit items of a chat: those changed after, the
	// first first, or those before a place, the last first.
	Items(ctx context.Context, folder string, to format.Hash, bot string, q ItemQuery) ([]ToldItem, error)

	// Erase numbers all that a device is to delete, and answers it.
	Erase(ctx context.Context, folder string, to format.Hash, number int64) (Erase, error)

	// Given are how many messages a device was given since a time.
	Given(ctx context.Context, folder string, to format.Hash, since int64) (int, error)
	Give(ctx context.Context, folder string, to format.Hash, now int64, messages int) error
	// Approvals are how many send approvals of a browser were taken since
	// a time, and Approved counts one more. It keeps untold too, nil for
	// none, and answers its ID.
	Approvals(ctx context.Context, folder string, of format.Hash, since int64) (int, error)
	Approved(ctx context.Context, folder string, of format.Hash, now int64, untold *Untold) (id int64, err error)
	// Untold are those that are kept, the first first.
	Untold(ctx context.Context, folder string) ([]Untold, error)
	DropUntold(ctx context.Context, id int64) error
}

// Untold is a send that a browser let go and that the person was not told
// of yet.
type Untold struct {
	ID int64 `json:"-"`
	// Browser is what the browser is called, and Device its ID.
	Browser string
	Device  format.Hash
	// Name is what the bot was called, and Send the card as it then
	// stands.
	Name string
	Send Waiting
	// At is when it was approved, in milliseconds.
	At int64
}

// Peer is what is counted for another device, times in milliseconds.
type Peer struct {
	Marks format.Marks
	// Kept is the last number given to a kept word, and Oldest the lowest
	// that is still kept, or the next.
	Kept, Oldest int64
	// AskedAt is when an envelope of its was last taken.
	AskedAt int64
	// OpenedAt is when a browser's page was last opened, 0 for never, and
	// Void says that it is served no more.
	OpenedAt int64
	Void     bool
	// LimitedAt is when the person was last told that a browser met a
	// limit, 0 for never.
	LimitedAt int64
	// Erase is the number of the word to delete that it has not
	// confirmed, and Unsaid says that there is more to delete.
	Erase  int64
	Unsaid bool
}

// Queued is one of this PC's own kept words.
type Queued struct {
	Number  int64            `json:"-"`
	ID      format.RandomID  `json:"-"`
	Name    string           `json:"name"`
	Answers *format.RandomID `json:"answers,omitempty"`
	Data    json.RawMessage  `json:"data,omitempty"`
	// Names are the bots that Data names besides that of its chat. The
	// word is taken back with any of them.
	Names []string `json:"names,omitempty"`
	// Until is when it ends, 0 for one that was never sealed.
	Until int64 `json:"-"`
}

// Took is what one envelope did.
type Took struct {
	From   format.Hash
	Change format.Change
	Now    int64
	// Number is that of a kept one, and Receipt what it is answered.
	Number  int64
	Receipt *Queued
	// Said are the owner's words in it.
	Said *Said
	// TakeBack is a word of the device's that it took back: one that
	// waits to begin goes, and one that comes later is not done.
	TakeBack *format.RandomID
	// Answered is what a receipt said of a word of this PC's.
	Answered *Answered
	// Erased is the number of the word to delete that was carried out.
	Erased int64
	// Opened is when a browser's page was opened, and Void ends it.
	Opened int64
	Void   bool
}

// WordState is what is known of a kept word of a device.
type WordState struct {
	// Used is one that came and was answered.
	Used bool
	// Said is how far the owner's words in it are, empty where it has
	// none.
	Said SaidState
	// TakenBack is one the device took back.
	TakenBack bool
	// Message and Bot are those of the owner's words in it.
	Message, Bot string
}

// SaidState is how far the words from another device are.
type SaidState string

// The states of those words.
const (
	// SaidWaiting is not in the chat yet.
	SaidWaiting SaidState = "waiting"
	SaidBegun   SaidState = "begun"
	// SaidUndelivered will not be, which the device is to be told.
	SaidUndelivered SaidState = "undelivered"
)

// Said are the owner's words from another device.
type Said struct {
	Words
	Device format.Hash
	// Name is the device's.
	Name   string
	Number int64
	Word   format.RandomID
}

// Told is how far a device was told of a chat: by the hub's number, and
// by the device's own.
type Told struct {
	Through, Change, Place int64
	// Shown is the message a browser was last given as the chat's last.
	Shown string
}

// ToldItem is a message with the device's own numbers.
type ToldItem struct {
	Message       string
	Change, Place int64
	Gone          bool
	// Line says that it stands in the place of messages that stay on the
	// PC.
	Line bool
}

// ItemQuery has After or Before, or neither for the latest.
type ItemQuery struct {
	After, Before *int64
	// Message is the one asked for alone, empty for a page.
	Message string
	Limit   int
}

// Erase is what a device is to delete, and which of its words will not
// be done.
type Erase struct {
	Items       []format.ItemRef
	Undelivered []format.RandomID
}
