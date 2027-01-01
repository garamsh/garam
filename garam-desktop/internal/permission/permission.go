// Package permission owns the one decision of whether a participant
// may chat, mail, wake or call a tool, with the grants and settings it
// reads (ADR-0219 decisions 12 and 13). The PC grants nothing because
// two participants share it: a bot's chat or wake to another bot is
// denied, and its mail to one needs the owner's grant (ADR-0321). A
// caller depends on Checker and holds no rule of its own.
package permission

import (
	"context"
	"time"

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
	// SiteReach is a bot's reach of a host with a secret. The PC's own
	// rule for it is the secret's list of sites, which the secret
	// checks; only an organization's decision comes through here.
	ActionSiteReach Action = "site.reach"
)

// valid reports whether a is one of the actions.
func (a Action) valid() bool {
	switch a {
	case ActionChatSend, ActionMailSend, ActionWake, ActionToolCall, ActionSecretUse, ActionSiteReach:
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
	// AnswerWait is a letter between the owner's bots past what its
	// sender may send in an hour: it is kept and sent when the hour
	// allows.
	AnswerWait Answer = "wait"
)

// About is the context of an action. Its zero value is an action that
// answers no message and starts a wake chain.
type About struct {
	// Waited says the asker keeps what it asks about and asks again, so
	// what cannot be known now is waited for and not put to the owner.
	Waited bool
	// RepliedTo is the message answered.
	RepliedTo string
	// Chain is the wake chain a chat, a mail or a wake is in.
	Chain Chain
	// Letter says the action is a message being sent, and not a task or
	// a comment reaching someone.
	Letter bool
	// Outside says what is sent is marked as having come from outside.
	Outside bool
}

// Chain is a wake chain as it stands before the action.
type Chain struct {
	// Depth is the depth of what causes the wake, 0 for the owner's
	// action or an automation's firing.
	Depth int
	// Wakes is how many wakes the chain holds.
	Wakes int `json:"wakes"`
	// BegunOutside says the chain holds a request that came from outside
	// (ADR-0450).
	BegunOutside bool
}

// Checker decides. Where a bot is registered with an organization, the
// organization's decision stands over the PC's rules for the bot's
// tools, sites and secrets, deny winning (bot ADR 0080).
type Checker interface {
	// Check answers whether principal may do action to resource, a
	// recipient, for ActionToolCall a connector, for ActionSecretUse
	// a secret and for ActionSiteReach a host. A group, as principal or recipient, is its lead.
	Check(ctx context.Context, principal string, action Action, resource string, about About) (Answer, error)
	// CheckUntil is Check, with when an AnswerAllow that rests on an
	// organization's decision stands no longer unless it is checked again,
	// and zero for an answer that rests on none.
	CheckUntil(ctx context.Context, principal string, action Action, resource string, about About) (Answer, time.Time, error)
	// Denial answers why the organization the principal is registered with
	// denies action on resource, in words a person reads, and empty
	// where none does. It is what a denied Check is reported with.
	Denial(ctx context.Context, principal string, action Action, resource string) (string, error)
}

// Grant lets one principal do one action to one resource.
type Grant struct {
	Principal string
	Action    Action
	Resource  string
}

// LettersPerHour is how many letters a bot may send the owner's other
// bots in an hour. It is apart from Settings.MailsPerHour, which stays
// for every other send (ADR-0450 decision 19).
const LettersPerHour = 120

// Settings are what the owner changes about the check.
type Settings struct {
	// MailsPerHour is how many mails a sender may send in an hour.
	MailsPerHour int `json:"mailsPerHour"`
	// WakeDepth is the deepest wake of a chain.
	WakeDepth int `json:"wakeDepth"`
	// Wakes is how many wakes a chain may hold.
	Wakes int `json:"wakes"`
}

var (
	// ErrAction is an action that is none of the six.
	ErrAction = errorx.NewWithCode(errorx.KindInvalidArgument, "permission.action", "no such action", nil)
	// ErrNoValue is asking first set for a bot that cannot be told to:
	// one that runs without isolation, or whose isolation is not known
	// (ADR-0483).
	ErrNoValue = errorx.NewWithCode(errorx.KindFailedPrecondition, "permission.no_value",
		"a bot that runs without isolation asks for nothing", nil)
	// ErrNotGiven is asking first set for a grant that is not kept.
	ErrNotGiven = errorx.NewWithCode(errorx.KindNotFound, "permission.not_given", "no such grant", nil)
	// ErrLimit is a limit below zero.
	ErrLimit = errorx.NewWithCode(errorx.KindInvalidArgument, "permission.limit", "a limit is below zero", nil)
)
