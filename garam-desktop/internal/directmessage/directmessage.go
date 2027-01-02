// Package directmessage is a message from the signed-in person to one
// person or bot of an organization (ADR-0498).
package directmessage

import (
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
)

// Recipient is one a message may be sent to, in one organization.
type Recipient struct {
	// Org is the slug the send is made under.
	Org     string `json:"org"`
	OrgName string `json:"orgName"`
	// ID is the address the message is sent to.
	ID   string            `json:"id"`
	Name string            `json:"name,omitempty"`
	Bot  bool              `json:"bot"`
	Look *document.BotLook `json:"look,omitempty"`
	// Team names a team of one whose name another entry has too.
	Team   string     `json:"team,omitempty"`
	LastAt *time.Time `json:"lastAt,omitempty"`
}

// Recipients is whom the person may write to.
type Recipients struct {
	// Offered is false where nobody is signed in or the server has no
	// messages, and then the rest is empty.
	Offered    bool               `json:"offered"`
	Recipients []Recipient        `json:"recipients"`
	Orgs       []worktask.OrgRead `json:"orgs"`
	// Truncated says more match than were read.
	Truncated bool `json:"truncated"`
}

// Message is one message of a conversation.
type Message struct {
	ID string `json:"id"`
	// Mine says the person sent it.
	Mine bool      `json:"mine"`
	Body string    `json:"body"`
	At   time.Time `json:"at"`
	// Outside says somebody outside the organization may have had words
	// in it (ADR-0498 decision 12).
	Outside bool `json:"outside"`
}

// Conversation is one page of the messages with one person or bot.
type Conversation struct {
	// Name is empty where there is none to show, and Deleted says that
	// is a person who deleted their account.
	Name    string            `json:"name,omitempty"`
	Bot     bool              `json:"bot"`
	Look    *document.BotLook `json:"look,omitempty"`
	Deleted bool              `json:"deleted"`
	CanSend bool              `json:"canSend"`
	// Messages are the oldest first.
	Messages []Message `json:"messages"`
	// Older reads the page just before this one, empty at the start.
	Older string `json:"older,omitempty"`
}

// Draft is a message to send.
type Draft struct {
	Org string `json:"org"`
	To  string `json:"to"`
	// RequestID names this send, so that one made again under it is kept
	// once.
	RequestID string `json:"requestId"`
	Body      string `json:"body"`
}
