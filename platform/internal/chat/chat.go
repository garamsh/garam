// Package chat owns what the members and bots of an organization say to
// each other and to a group: a message, the conversations a participant
// takes part in, and how far each has read them (ADR-0274).
//
// The model and its words are the desktop hub's chat (ADR-0219 decision
// 8, ADR-0264): a message has a sender, a recipient, a body, the
// message it answers and when it was sent, and a person and a bot are
// the same kind of participant, so garam.sh and the hub agree on what a
// chat is. What differs is who is asked: the organization's roles and
// groups decide who may read and write, where the hub asks its own
// participants.
package chat

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// Limits.
const (
	// MaxBodyBytes is the longest message.
	MaxBodyBytes = 32 << 10
	// MaxListed bounds one read of a conversation and one list of the
	// conversations.
	MaxListed = 200
)

// Sentinel errors. The codes are the desktop hub's where the hub has the
// same refusal.
var (
	ErrBody       = errorx.NewWithCode(errorx.KindInvalidArgument, "message.body_invalid", "a message is empty or longer than 32 KiB", nil)
	ErrEncoding   = errorx.NewWithCode(errorx.KindInvalidArgument, "message.encoding", "text is UTF-8 without control characters", nil)
	ErrRecipient  = errorx.NewWithCode(errorx.KindInvalidArgument, "message.recipient", "a message goes to a member, a bot or a group of the organization", nil)
	ErrSelf       = errorx.NewWithCode(errorx.KindInvalidArgument, "message.self", "a message goes to someone else", nil)
	ErrRepliedTo  = errorx.NewWithCode(errorx.KindInvalidArgument, "message.replied_to", "a reply answers a message of the same conversation", nil)
	ErrNotInGroup = errorx.NewWithCode(errorx.KindNotFound, "message.group_not_found", "group not found", nil)
	ErrNoPartner  = errorx.NewWithCode(errorx.KindNotFound, "message.participant_not_found", "member or bot not found", nil)
)

// Message is one thing a participant said to another or to a group.
// Sender and Recipient are the GRNs of a member, a bot, or, for a
// recipient, a group.
type Message struct {
	ID        string
	Sender    string
	Recipient string
	// ToGroup says Recipient is a group: everyone in it reads the
	// message.
	ToGroup bool
	Body    string
	// RepliedTo is the message this one answers, empty for none.
	RepliedTo string
	SentAt    time.Time
}

// Conversation is the chat a participant has with another, or with a
// group: who that is, the last message either sent (none for a group
// nobody has written in) and how many messages the participant has not
// read.
type Conversation struct {
	With    string
	IsGroup bool
	Last    *Message
	Unread  int
}

// Draft is a message to be sent. To is a participant or a group.
type Draft struct {
	To        string
	Body      string
	RepliedTo string
}

// Store keeps the organizations' chats. Every read and write is of one
// organization, and one organization's participant never reaches
// another's.
type Store interface {
	// Participant answers whether who is a member, an agent or an
	// active registered bot of the organization.
	Participant(ctx context.Context, org grn.GRN, who string) (bool, error)
	// InGroup answers whether group is a group of the organization with
	// member in it.
	InGroup(ctx context.Context, org grn.GRN, group, member string) (bool, error)
	// Post keeps d from sender, which the caller has checked.
	Post(ctx context.Context, org grn.GRN, sender string, toGroup bool, d Draft) (Message, error)
	// Conversations answers the chats me takes part in, the latest first:
	// each with a participant who wrote to or was written to by me, and
	// each group me is in.
	Conversations(ctx context.Context, org grn.GRN, me string) ([]Conversation, error)
	// Messages answers up to MaxListed of the latest messages of the
	// conversation of me with peer, in order.
	Messages(ctx context.Context, org grn.GRN, me, peer string, isGroup bool) ([]Message, error)
	// Read marks the conversation read up to its last message.
	Read(ctx context.Context, org grn.GRN, me, peer string, isGroup bool) error
}

// Body answers s as a message's body, or why it cannot be kept.
func Body(s string) (string, error) {
	if !utf8.ValidString(s) || strings.ContainsFunc(s, func(r rune) bool {
		return r < 0x20 && r != '\n' && r != '\t' && r != '\r' || r == 0x7f
	}) {
		return "", ErrEncoding
	}
	if strings.TrimSpace(s) == "" || len(s) > MaxBodyBytes {
		return "", ErrBody
	}
	return s, nil
}
