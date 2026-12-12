// Package registration owns the personal bots a desktop registers with
// an organization and the mail between the organization's members and
// them (ADR-0251).
//
// A registered bot is a member the organization can address, not an
// agent garam wakes: its owner's desktop opens the connection and takes
// the mail from here, so garam never dials a desktop (#2465). The owner
// is a member of the organization, and the registration goes with that
// membership.
package registration

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// ServiceType is the GRN service type of a registered bot, the one a
// bot of the organization carries (ADR-0203): `grn:<org>/iam/bot/<id>`.
const ServiceType = "bot"

// Bounds on what a desktop sends and a member writes.
const (
	MaxBots     = 50
	MaxIDLength = 128
	MaxName     = 128
	MaxBody     = 65536
	// MaxMail bounds one read of waiting mail, so a desktop that was
	// away takes it in pages.
	MaxMail = 100
)

// Sentinel errors.
var (
	ErrBotNotFound  = errorx.New(errorx.KindNotFound, "registered bot not found")
	ErrMailNotFound = errorx.New(errorx.KindNotFound, "mail not found")
)

// Kind is why a bot is among the organization's members.
type Kind string

const (
	// KindRepresentative is the one bot that stands for the desktop: all
	// mail to the desktop is addressed to it (ADR-0225 decision 3).
	KindRepresentative Kind = "representative"
	// KindRegistered is a personal bot its owner registered
	// (ADR-0249).
	KindRegistered Kind = "registered"
)

// Bot is a personal bot registered with an organization. Every field
// is persisted and the type holds no invariant over them, so it is a
// data carrier (ADR-0069).
type Bot struct {
	GRN          grn.GRN
	Organization grn.GRN
	Owner        grn.GRN
	// OwnerName is the owner's name, which the organization's screens
	// show beside the bot.
	OwnerName    string
	Desktop      string
	LocalID      string
	Kind         Kind
	Name         string
	RegisteredAt time.Time
}

// Entry is one bot as a desktop describes it: its identifier on that
// desktop, its name and why it is registered.
type Entry struct {
	LocalID string
	Name    string
	Kind    Kind
}

// Direction is which way a piece of mail went.
type Direction string

const (
	// DirectionIn is mail a member sent a registered bot.
	DirectionIn Direction = "in"
	// DirectionOut is a reply a bot's desktop sent back to a member.
	DirectionOut Direction = "out"
)

// Mail is one message between a member and a registered bot.
type Mail struct {
	ID        string
	Bot       grn.GRN
	Person    grn.GRN
	Direction Direction
	Body      string
	InReplyTo string
	CreatedAt time.Time
}

// Store keeps the registrations and their mail.
type Store interface {
	// Replace makes entries the whole registration of the desktop's bots
	// in org by owner: a bot already held keeps its GRN, one new is
	// given one, and one not named is removed with its mail. It answers
	// the bots as held after.
	Replace(ctx context.Context, org, owner grn.GRN, desktop string, entries []Entry) ([]Bot, error)
	// End removes every registration the desktop holds in org.
	End(ctx context.Context, org, owner grn.GRN, desktop string) error
	ListByOrg(ctx context.Context, org grn.GRN) ([]Bot, error)
	Get(ctx context.Context, bot grn.GRN) (*Bot, error)
	// Send stores mail from person to bot.
	Send(ctx context.Context, bot, person grn.GRN, body string) (Mail, error)
	// Waiting answers the mail the desktop has not taken, oldest first.
	Waiting(ctx context.Context, owner grn.GRN, desktop string, max int) ([]Mail, error)
	// Take marks mail taken, once; taking it again changes nothing.
	Take(ctx context.Context, owner grn.GRN, desktop, id string) error
	// Reply stores the desktop's answer to mail it holds.
	Reply(ctx context.Context, owner grn.GRN, desktop, id, body string) (Mail, error)
	// Replies answers the replies sent to person, newest first.
	Replies(ctx context.Context, person grn.GRN, max int) ([]Mail, error)
}

// NewBotGRN is the GRN garam gives a bot it registers in org.
func NewBotGRN(org grn.GRN, identifier string) grn.GRN {
	return grn.New(org.Identifier, ServiceType, identifier)
}

// ValidateEntries refuses a set no organization could hold: too many
// bots, a bot with no name or identifier, an identifier twice, a kind
// unknown, or other than one representative.
func ValidateEntries(entries []Entry) error {
	if len(entries) == 0 {
		return errorx.New(errorx.KindInvalidArgument, "registration names no bot: leaving removes the registration")
	}
	if len(entries) > MaxBots {
		return errorx.New(errorx.KindInvalidArgument, "registration names too many bots")
	}
	seen := make(map[string]bool, len(entries))
	representatives := 0
	for _, e := range entries {
		switch {
		case e.LocalID == "" || utf8.RuneCountInString(e.LocalID) > MaxIDLength:
			return errorx.New(errorx.KindInvalidArgument, "a bot's id is 1 to 128 characters")
		case strings.TrimSpace(e.Name) == "" || utf8.RuneCountInString(e.Name) > MaxName:
			return errorx.New(errorx.KindInvalidArgument, "a bot's name is 1 to 128 characters")
		case seen[e.LocalID]:
			return errorx.New(errorx.KindInvalidArgument, "a bot is named twice")
		}
		seen[e.LocalID] = true
		switch e.Kind {
		case KindRepresentative:
			representatives++
		case KindRegistered:
		default:
			return errorx.New(errorx.KindInvalidArgument, "a bot is the representative or registered")
		}
	}
	if representatives != 1 {
		return errorx.New(errorx.KindInvalidArgument, "a desktop registers exactly one representative")
	}
	return nil
}

// ValidateBody refuses mail with no text or more than a message holds.
func ValidateBody(body string) error {
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > MaxBody {
		return errorx.New(errorx.KindInvalidArgument, "mail is 1 to 65536 characters")
	}
	return nil
}

// ValidateDesktop refuses a desktop identifier that is empty or long.
func ValidateDesktop(desktop string) error {
	if desktop == "" || utf8.RuneCountInString(desktop) > MaxIDLength {
		return errorx.New(errorx.KindInvalidArgument, "a desktop's id is 1 to 128 characters")
	}
	return nil
}
