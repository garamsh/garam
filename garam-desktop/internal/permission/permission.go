// Package permission owns the one decision of whether a participant
// may chat, mail, wake or call a tool, with the grants and settings it
// reads (ADR-0219 decisions 12 and 13). A caller depends on Checker and
// holds no rule of its own.
package permission

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

// Action is what a principal asks to do.
type Action string

// The actions a Checker decides.
const (
	ActionChatSend Action = "chat.send"
	ActionMailSend Action = "mail.send"
	// Wake is the wake that handing on an item causes.
	ActionWake     Action = "wake"
	ActionToolCall Action = "tool.call"
	// SecretUse is a bot's use of one of the owner's secrets.
	ActionSecretUse Action = "secret.use"
)

// valid reports whether a is one of the actions.
func (a Action) valid() bool {
	switch a {
	case ActionChatSend, ActionMailSend, ActionWake, ActionToolCall, ActionSecretUse:
		return true
	}
	return false
}

// Answer is what a Checker decides.
type Answer string

// The answers of a Checker.
const (
	AnswerAllow Answer = "allow"
	AnswerDeny  Answer = "deny"
	// NeedsGrant is what the owner can still allow.
	AnswerNeedsGrant Answer = "needs-grant"
)

// About is the context of an action. Its zero value is an action that
// answers no message, hands on no item and starts a wake chain.
type About struct {
	// RepliedTo is the message answered.
	RepliedTo string
	// HandOff is the item handed on.
	HandOff HandOff
	// Chain is the wake chain a chat or a wake is in.
	Chain Chain
}

// HandOff is an item going from one process to the next. Either owner
// may be a group.
type HandOff struct {
	// Owner owns the process the item leaves.
	Owner string
	// NextOwner owns the process it goes to.
	NextOwner string
}

// Chain is a wake chain as it stands before the action.
type Chain struct {
	// Depth is the depth of what causes the wake, 0 for the owner's
	// action or an automation's firing.
	Depth int
	// Wakes is how many wakes the chain holds.
	Wakes int `json:"wakes"`
}

// Checker decides. It is what a later policy service replaces.
type Checker interface {
	// Check answers whether principal may do action to resource, a
	// recipient, for ActionToolCall a connector or, for ActionSecretUse,
	// a secret. A group, as principal or recipient, is its lead.
	Check(ctx context.Context, principal string, action Action, resource string, about About) (Answer, error)
}

// Grant lets one principal do one action to one resource.
type Grant struct {
	Principal string
	Action    Action
	Resource  string
}

// Settings are what the owner changes about the check.
type Settings struct {
	// BotToBot lets bots chat, mail and wake each other.
	BotToBot bool `json:"botToBot"`
	// MailsPerHour is how many mails a sender may send in an hour.
	MailsPerHour int `json:"mailsPerHour"`
	// WakeDepth is the deepest wake of a chain.
	WakeDepth int `json:"wakeDepth"`
	// Wakes is how many wakes a chain may hold.
	Wakes int `json:"wakes"`
}

var (
	// ErrAction is an action that is none of the five.
	ErrAction = errorx.NewWithCode(errorx.KindInvalidArgument, "permission.action", "no such action", nil)
	// ErrLimit is a limit below zero.
	ErrLimit = errorx.NewWithCode(errorx.KindInvalidArgument, "permission.limit", "a limit is below zero", nil)
)
