package hubtool

import (
	"errors"
	"strings"
)

var (
	errToSelf  = errors.New("a message goes to someone else, so nothing was sent")
	errToWhom  = errors.New("a message goes to a member or a bot of your organization, named by the id garam gives them, so nothing was sent")
	errMailing = errors.New("a person is mailed only in answer to mail of theirs: give its id as replyTo, or use " +
		SendChat + ". Nothing was sent")
)

// Addressee is whom a message goes to in an organization.
type Addressee struct {
	// Slug names the bot, or the seat, below the organization, and is empty for a person.
	Slug string
	// Seat says it is the address of a seat, as a member's bot has.
	Seat bool
}

// AddresseeOf answers whom m goes to from the bot garam names self, or why garam takes no such message.
func AddresseeOf(self string, m Message) (Addressee, error) {
	named, isName := strings.CutPrefix(m.To, "grn:")
	home, slug, _ := strings.Cut(strings.TrimPrefix(self, "grn:"), "/iam/bot/")
	var to Addressee
	org, bot, isBot := strings.Cut(named, "/iam/bot/")
	if !isBot {
		if org, bot, isBot = strings.Cut(named, "/iam/seat/"); isBot {
			to.Seat = true
		}
	}
	to.Slug = bot
	isPerson := strings.Contains(named, "/iam/user/")
	switch {
	// A member's bot is reg-<id>, and its seat is that id.
	case m.To == "me", m.To == self, to.Seat && org == home && slug == "reg-"+bot:
		return Addressee{}, errToSelf
	case !isName, !isPerson && (!isBot || org != home):
		return Addressee{}, errToWhom
	case m.Kind == KindChat && isBot:
		return Addressee{}, NotSent(m.Kind, m.To)
	case m.Kind == KindMail && isPerson && m.ReplyTo == "":
		return Addressee{}, errMailing
	}
	return to, nil
}
