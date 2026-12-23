package hubtool

import (
	"errors"
	"fmt"
	"strings"
)

var (
	errToSelf  = errors.New("a message goes to someone else, so nothing was sent")
	errToWhom  = errors.New("a message goes to a member, a bot or a team of your organization, named by the id garam gives them, so nothing was sent")
	errMailing = errors.New("a person is mailed only in answer to mail of theirs: give its id as replyTo, or use " +
		SendChat + ". Nothing was sent")
	errTeamChat = errors.New("a team is mailed, not chatted to: use " + SendMail + ". Nothing was sent")
)

// Addressee is whom a message goes to in an organization.
type Addressee struct {
	// Slug names the bot, the seat or the team below the organization, and is empty for a person.
	Slug string
	// Seat says it is the address of a seat, as a member's bot has.
	Seat bool
	// Team says it is the address of a team, whose contact receives the mail.
	Team bool
}

// AddresseeOf answers whom m goes to from the bot garam names self, or why garam takes no such message.
func AddresseeOf(self string, m Message) (Addressee, error) {
	named, isName := strings.CutPrefix(m.To, "grn:")
	home, _, _ := strings.Cut(strings.TrimPrefix(self, "grn:"), "/iam/bot/")
	var to Addressee
	org, bot, isBot := strings.Cut(named, "/iam/bot/")
	if !isBot {
		org, bot, isBot = strings.Cut(named, "/iam/seat/")
		to.Seat = isBot
	}
	if !isBot {
		org, bot, to.Team = strings.Cut(named, "/iam/group/")
	}
	to.Slug = bot
	isPerson := strings.Contains(named, "/iam/user/")
	switch {
	case m.To == "me", isSelf(self, m.To):
		return Addressee{}, errToSelf
	case !isName, !isPerson && (!isBot && !to.Team || org != home):
		return Addressee{}, errToWhom
	case m.Kind == KindChat && isBot:
		return Addressee{}, NotSent(m.Kind, m.To)
	case m.Kind == KindChat && to.Team:
		return Addressee{}, errTeamChat
	case m.Kind == KindMail && isPerson && m.ReplyTo == "":
		return Addressee{}, errMailing
	}
	return to, nil
}

// isSelf says whether id is self, a bot, or the seat it is in: a member's bot is reg-<id>, and its seat is
// that id.
func isSelf(self, id string) bool { return botOf(id) == self }

// botOf is id, or the bot in the seat id is.
func botOf(id string) string {
	if org, seat, ok := strings.Cut(id, "/iam/seat/"); ok {
		return org + "/iam/bot/reg-" + seat
	}
	return id
}

// CheckAnswer answers why m, an answer to mail writer wrote, is not sent: it names someone else, and an answer
// goes to the writer whomever it names. writer is a GRN, or the identifier one ends in.
func CheckAnswer(writer string, m Message) error {
	to := botOf(m.To)
	if to == botOf(writer) || !strings.HasPrefix(writer, "grn:") && strings.HasSuffix(to, "/"+writer) {
		return nil
	}
	return fmt.Errorf("%s did not write mail %q, %s did, so nothing was sent: answer the one who wrote it, or leave replyTo out, "+
		"to a person by "+SendChat, m.To, m.ReplyTo, writer)
}

// ErrNoWriter is an answer to mail whose writer is not known here.
var ErrNoWriter = errors.New("it is not known here who wrote the mail replyTo names, so nothing was sent: " +
	"take the id from " + ListInbox + ", or write without it: a bot by " + SendMail + ", a person by " + SendChat)
