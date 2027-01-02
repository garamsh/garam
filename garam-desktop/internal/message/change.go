package message

import "time"

// ChangeKind is what a change of a chat is to.
type ChangeKind string

// The kinds of thing whose changes are numbered.
const (
	ChangeMessage ChangeKind = "message"
	// ChangeChat is what the owner keeps of a chat beside its messages.
	ChangeChat ChangeKind = "chat"
	ChangeWork ChangeKind = "work"
	ChangeCard ChangeKind = "card"
)

// Change is the latest change of one thing, with the thing as it now
// stands. A thing changed again moves to a higher number.
type Change struct {
	// Number is one sequence over every chat. A host does not send it to
	// a device as it is, since the gaps would show the changes the device
	// is not served: it maps it to a number of the device's own.
	Number int64
	Kind   ChangeKind
	// ID is the message's ID, the work's message, the card's ID, or,
	// for a chat, its other side than the owner.
	ID string
	// Gone says the thing is no longer part of a chat: a reader that
	// holds it drops it.
	Gone bool
	// Sides are the IDs of the two sides of the chat the thing is in,
	// the lesser first. A thing gone keeps them.
	Sides [2]string
	// In is the ID of the owner's chat the thing is in, empty for none.
	In string

	// Message, Chat and Work are the thing by its Kind, nil where Gone.
	// A card is read by its ID where cards are kept.
	Message *PlacedEntry
	Chat    *ChatSettings
	Work    *Work
}

// ChangePage is a page of the changes after a number.
type ChangePage struct {
	// Changes are in the order of their numbers, so the last one's is
	// the number to ask after next.
	Changes []Change
	// More says that there are changes after these.
	More bool
}

// ChatSettings is what the owner keeps of a chat.
type ChatSettings struct {
	Name string
	// Title is Conversation.Title.
	Title    string
	Archived bool
	// Given and NamedAt are Conversation's.
	Given   string
	NamedAt time.Time
}

// PlacedEntry is an entry of a chat with where it stands in it.
type PlacedEntry struct {
	Entry
	// Place orders the entries of a chat: the higher, the later. The
	// place of a deleted entry may be given to a later one, so an entry
	// is told by its ID.
	Place int64
	// Read says the recipient has read it.
	Read bool
}

// HistoryPageSize is how many messages a page of a chat's history
// holds.
const HistoryPageSize = 50

// HistoryPage is a page of a chat read back from its latest.
type HistoryPage struct {
	// Entries are oldest first.
	Entries []PlacedEntry
	// Older reads the page before this one, zero at the chat's start.
	Older int64
	// Number is one no change that this page does not show is at or
	// under: a reader of the latest page asks the changes after it.
	Number int64
}
