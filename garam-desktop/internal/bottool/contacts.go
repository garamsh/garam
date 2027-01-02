package bottool

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/contacts"
	"github.com/garamsh/garam/lib/errorx"
)

// Contacts is whom each registered bot can write to in its
// organization, as the bot itself, and the way there (ADR-0396). garam
// decides whom it shows and what it takes.
type Contacts interface {
	List(ctx context.Context, bot string) (hubtool.ContactList, error)
	Find(ctx context.Context, bot string, s hubtool.ContactSearch) (hubtool.ContactsFound, error)
	// Lookup answers what stands at each of ids that bot is shown, by
	// the id asked for.
	Lookup(ctx context.Context, bot string, ids []string) (map[string]hubtool.Contact, error)
	// Self answers how garam names bot.
	Self(ctx context.Context, bot string) (string, error)
	// TeamMail answers what was written to the teams bot receives for
	// and nobody has answered, the oldest first, and whether there may
	// be more than it read.
	TeamMail(ctx context.Context, bot string) ([]hubtool.Mail, bool, error)
	// Write sends m to to, whom hubtool.AddresseeOf answers of it. Its
	// ReplyTo is the id garam knows the mail by that it answers. It
	// answers ErrUnsure where it cannot tell whether it was sent.
	Write(ctx context.Context, bot string, to hubtool.Addressee, m hubtool.Message) (hubtool.Sent, error)
}

// WithContacts gives the registered bots the contacts c answers.
func WithContacts(c Contacts) Option {
	return func(s *service) { s.contacts = c }
}

// Remotes answers the id garam knows the mail message by, which it
// brought to bot on this PC.
type Remotes func(ctx context.Context, bot, message string) (string, error)

// WithRemotes lets a registered bot write back to a team's answer.
func WithRemotes(r Remotes) Option {
	return func(s *service) { s.remotes = r }
}

// errAsksFirst is a message a registered bot may send only where its
// owner asks for it.
var errAsksFirst = errorx.New(errorx.KindPermissionDenied,
	"your owner has not allowed you to write to your organization on your own, so nothing was sent: "+
		"say what you want to send and to whom, and send it when they ask you to in their chat")

// contactsAs is Contacts as one bot.
type contactsAs struct {
	service  *service
	contacts Contacts
	call     Call
}

var _ hubtool.Contacts = contactsAs{}

// List implements hubtool.Contacts.
func (a contactsAs) List(ctx context.Context) (hubtool.ContactList, error) {
	// A registered bot's contacts are garam-server's.
	out, err := a.contacts.List(ctx, a.call.Bot)
	if err != nil {
		return out, err
	}
	return out, a.service.took(ctx, a.call, true)
}

// Find implements hubtool.Contacts.
func (a contactsAs) Find(ctx context.Context, s hubtool.ContactSearch) (hubtool.ContactsFound, error) {
	out, err := a.contacts.Find(ctx, a.call.Bot, s)
	if err != nil {
		return out, err
	}
	return out, a.service.took(ctx, a.call, true)
}

// channel is the participant that stands for the bot's organization.
func (m messagesAs) channel(ctx context.Context) (string, error) {
	if m.service.channels == nil {
		return "", errNoChannel
	}
	return m.service.channels(ctx, m.call.Bot)
}

// write sends d by garam, held to the check of the bot's mail to its
// organization as what it gives another in a task is.
func (m messagesAs) write(ctx context.Context, d hubtool.Message) (hubtool.Sent, error) {
	if m.service.contacts == nil {
		return hubtool.Sent{}, errNoChannel
	}
	self, err := m.service.contacts.Self(ctx, m.call.Bot)
	if err != nil {
		return hubtool.Sent{}, err
	}
	to, err := hubtool.AddresseeOf(self, d)
	if err != nil {
		return hubtool.Sent{}, err
	}
	owners, err := m.service.messages.OwnersChat(ctx, m.call.Bot, m.call.Task)
	if err != nil {
		return hubtool.Sent{}, err
	}
	channel, err := m.channel(ctx)
	if err != nil {
		return hubtool.Sent{}, err
	}
	held, err := m.service.messages.ReachInTask(ctx, m.call.Bot, m.call.Task, channel)
	switch {
	case err != nil:
		return hubtool.Sent{}, err
	case held && !owners:
		return hubtool.Sent{}, errAsksFirst
	}
	return m.service.contacts.Write(ctx, m.call.Bot, to, d)
}

// The bounds of what is answered of the owner's bots, as garam's are.
const (
	listedAtMost = 30
	foundAtMost  = 5
	aboutRunes   = 200
	// recentFor is how long mail brings its other side forward.
	recentFor = 30 * 24 * time.Hour
)

// personalContacts is whom one bot of the owner's can write to: the
// owner and their other bots on this PC (ADR-0396). A bot registered
// with an organization is none of them: it reads that organization's
// messages alone.
type personalContacts struct {
	service *service
	bot     string
}

var _ hubtool.Contacts = personalContacts{}

// all answers them in the participants' order.
func (p personalContacts) all(ctx context.Context) ([]hubtool.Contact, error) {
	listed, err := p.service.participants.List(ctx)
	if err != nil {
		return nil, err
	}
	var owner hubtool.ContactName
	for _, one := range listed {
		if one.ID == participant.OwnerID {
			owner = hubtool.ContactName{ID: one.ID, Name: one.Name}
		}
	}
	out := []hubtool.Contact{}
	for _, one := range listed {
		c := hubtool.Contact{ID: one.ID, Name: one.Name, About: introduced(one.Role), AboutBy: "self", Kind: hubtool.ContactPerson}
		switch {
		case one.ID == p.bot:
			continue
		// Another person stands for an organization, whose mail its
		// registered bots alone answer.
		case one.Kind != participant.KindBot && one.ID != participant.OwnerID:
			continue
		case one.Kind == participant.KindBot:
			registered, err := p.service.isRestricted(ctx, one.ID)
			if err != nil {
				return nil, err
			}
			if registered {
				continue
			}
			// Bots reach each other by mail alone.
			c.Kind, c.AnswersFor, c.Accepts = hubtool.ContactBot, &owner, []hubtool.Kind{hubtool.KindMail}
		default:
			c.Accepts = []hubtool.Kind{hubtool.KindMail, hubtool.KindChat}
		}
		out = append(out, c)
	}
	return out, nil
}

// introduced is the start of role that an introduction has room for.
func introduced(role string) string {
	if line := []rune(role); len(line) > aboutRunes {
		return string(line[:aboutRunes])
	}
	return role
}

// recent is when the bot last exchanged mail with each, of late.
func (p personalContacts) recent(ctx context.Context) (map[string]time.Time, error) {
	all, err := p.service.messages.Exchanged(ctx, p.bot)
	if err != nil {
		return nil, err
	}
	out := map[string]time.Time{}
	for _, m := range all {
		other := m.Sender
		if other == p.bot {
			other = m.Recipient
		}
		if time.Since(m.SentAt) < recentFor && m.SentAt.After(out[other]) {
			out[other] = m.SentAt
		}
	}
	return out, nil
}

// List implements hubtool.Contacts: whom the bot exchanged mail with of
// late, the latest first, and then the others by name.
func (p personalContacts) List(ctx context.Context) (hubtool.ContactList, error) {
	own, err := p.all(ctx)
	if err != nil {
		return hubtool.ContactList{}, err
	}
	recent, err := p.recent(ctx)
	if err != nil {
		return hubtool.ContactList{}, err
	}
	slices.SortFunc(own, func(a, b hubtool.Contact) int {
		return cmp.Or(recent[b.ID].Compare(recent[a.ID]), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	n := min(len(own), listedAtMost)
	return hubtool.ContactList{Own: own[:n], MoreOwn: n < len(own)}, nil
}

// Find implements hubtool.Contacts, by the rules garam finds an
// organization's by.
func (p personalContacts) Find(ctx context.Context, s hubtool.ContactSearch) (hubtool.ContactsFound, error) {
	if s.Team != "" {
		return hubtool.ContactsFound{}, errNoTeam
	}
	all, err := p.all(ctx)
	if err != nil {
		return hubtool.ContactsFound{}, err
	}
	recent, err := p.recent(ctx)
	if err != nil {
		return hubtool.ContactsFound{}, err
	}
	at := map[string]hubtool.Contact{}
	entries := make([]contacts.Entry, 0, len(all))
	for _, c := range all {
		at[c.ID] = c
		entries = append(entries, contacts.Entry{ID: c.ID, Name: c.Name, About: c.About})
	}
	index := contacts.NewIndex(entries)
	found := index.Find(contacts.Query{
		Wordings: s.Wordings,
		Recent:   recent,
		Among:    func(id string) bool { return s.Kind == "" || at[id].Kind == s.Kind },
	})
	out := hubtool.ContactsFound{More: len(found) > foundAtMost}
	for _, f := range contacts.Page(found, foundAtMost) {
		c := at[f.ID]
		c.Match, c.Alike = string(f.Match), len(index.LookAlikes(f.ID)) > 0
		out.Found = append(out.Found, c)
	}
	return out, nil
}

// errNoTeam is a search in a team, which the owner's bots are in none
// of.
var errNoTeam = errorx.New(errorx.KindNotFound, "your owner's bots are in no team: look by query alone")
