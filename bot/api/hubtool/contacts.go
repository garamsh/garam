package hubtool

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// The bounds of a search.
const (
	maxWordings     = 5
	maxWordingRunes = 200
)

// The bounds of what others wrote, in characters: a name, and an introduction.
const (
	nameRunes  = 100
	aboutRunes = 200
)

// Nobody is what a bot is told of a search that found none.
const Nobody = "Nobody you can see matches. Try other words, or " + ListContacts + "."

var (
	errNoContacts = errors.New("the hub reaches no contacts for you")
	// ErrNotAnswered is a garam that has no contacts to answer.
	ErrNotAnswered = errors.New("this garam does not answer contacts yet: write to whom a message, a page or a task names")
	errWordings    = errors.New("query is one to five wordings, each of 1 to 200 characters")
	errSought      = errors.New("give what to look for in query, a team to look in, or both")
	errContactKind = errors.New("kind is person, bot or team")
)

// The kinds of contact.
const (
	ContactPerson = "person"
	ContactBot    = "bot"
	ContactTeam   = "team"
)

// Contact is a person, a bot or a team one can write to, in the JSON of garam's contact routes. Whoever it
// names wrote the names, and About is somebody's claim.
type Contact struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	About string `json:"about"`
	// AboutBy is whose words About is: organization or self.
	AboutBy    string         `json:"aboutBy"`
	Teams      []ContactGroup `json:"teams"`
	AnswersFor *ContactName   `json:"answersFor"`
	// FilledBy is the bot in a seat, and Vacant says a seat has none.
	FilledBy *ContactName `json:"filledBy"`
	Vacant   bool         `json:"vacant"`
	// Accepts is how the bot may write to it now, empty for not at all.
	Accepts []Kind `json:"accepts"`
	// Presence is empty where the bot may not be told.
	Presence string `json:"presence"`
	// Match is close, loose or name, in a search by words alone.
	Match string `json:"match"`
	// Alike says another the bot may see has a name that looks the same.
	Alike bool `json:"alike"`
	// Path is the names of the teams a team stands under, the top one first.
	Path []string `json:"path"`
	// ReceivedBy is, of a team, the one whose contact reads what the bot sends it, nil where garam names none.
	ReceivedBy *ContactName `json:"receivedBy"`
}

// ContactGroup is a team a contact is in.
type ContactGroup struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Path []string `json:"path"`
}

// ContactName is another a contact names.
type ContactName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ContactList is a bot's own contacts.
type ContactList struct {
	Own       []Contact `json:"own"`
	Teams     []Contact `json:"teams"`
	MoreOwn   bool      `json:"moreOwn"`
	MoreTeams bool      `json:"moreTeams"`
}

// ContactSearch is what a bot looks for: Wordings that each say the same, empty where it asks who is in Team.
type ContactSearch struct {
	Wordings []string
	Kind     string
	Team     string
}

// ContactsFound is what a search came to, the best first.
type ContactsFound struct {
	Found []Contact `json:"found"`
	More  bool      `json:"more"`
}

// Contacts is whom one bot can write to.
type Contacts interface {
	List(ctx context.Context) (ContactList, error)
	Find(ctx context.Context, s ContactSearch) (ContactsFound, error)
}

type seekArguments struct {
	Query []string `json:"query"`
	Kind  string   `json:"kind"`
	Team  string   `json:"team"`
}

type (
	nameFact struct {
		ID   string `json:"id"`
		Name string `json:"name,omitempty"`
	}
	teamFact struct {
		ID   string   `json:"id"`
		Name string   `json:"name"`
		Path []string `json:"path,omitempty"`
	}
	// contactFact is one contact as a bot reads it: every name and About on one quoted line.
	contactFact struct {
		ID         string     `json:"id"`
		Name       string     `json:"name,omitempty"`
		Kind       string     `json:"kind"`
		About      string     `json:"about,omitempty"`
		AboutBy    string     `json:"aboutBy,omitempty"`
		Teams      []teamFact `json:"teams,omitempty"`
		Path       []string   `json:"path,omitempty"`
		AnswersFor *nameFact  `json:"answersFor,omitempty"`
		FilledBy   *nameFact  `json:"filledBy,omitempty"`
		Vacant     bool       `json:"vacant,omitempty"`
		// SendBy names the tools that reach it. Empty says that none does, so it is never left out.
		SendBy []string `json:"sendBy"`
		// MailNote says that somebody outside a team may read what is sent to it.
		MailNote string `json:"mailNote,omitempty"`
		Presence string `json:"presence,omitempty"`
		Match    string `json:"match,omitempty"`
		Alike    bool   `json:"alike,omitempty"`
	}
)

// quotedLine is the first most characters of text others wrote as one quoted line, without those nobody sees and
// those that change how the text around them is drawn: what garam refuses in a name (garam-server's naming
// package), and the variation selectors. Empty stays empty.
func quotedLine(text string, most int) string {
	line := seenLine(text, most)
	if line == "" {
		return ""
	}
	return tasktool.Quote(line)
}

// OneName is a name somebody else wrote as one line of at most the
// runes a name is listed with, with nothing in it that is not seen.
func OneName(name string) string { return seenLine(name, nameRunes) }

func seenLine(text string, most int) string {
	seen := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp):
			return ' '
		case unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector),
			unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r):
			return -1
		}
		return r
	}, text)
	line := []rune(strings.Join(strings.Fields(seen), " "))
	return strings.TrimSpace(string(line[:min(len(line), most)]))
}

func quotedLines(all []string) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, quotedLine(one, nameRunes))
	}
	return out
}

func nameOf(n *ContactName) *nameFact {
	if n == nil {
		return nil
	}
	return &nameFact{ID: n.ID, Name: quotedLine(n.Name, nameRunes)}
}

func contactOf(c Contact) contactFact {
	out := contactFact{
		ID: c.ID, Name: quotedLine(c.Name, nameRunes), Kind: c.Kind, About: quotedLine(c.About, aboutRunes), Path: quotedLines(c.Path),
		AnswersFor: nameOf(c.AnswersFor), FilledBy: nameOf(c.FilledBy), Vacant: c.Vacant, SendBy: []string{},
		Presence: c.Presence, Match: c.Match, Alike: c.Alike,
	}
	if out.About != "" {
		out.AboutBy = c.AboutBy
	}
	for _, t := range c.Teams {
		out.Teams = append(out.Teams, teamFact{ID: t.ID, Name: quotedLine(t.Name, nameRunes), Path: quotedLines(t.Path)})
	}
	if slices.Contains(c.Accepts, KindMail) {
		out.SendBy = append(out.SendBy, SendMail)
		if c.Kind == ContactTeam {
			out.MailNote = TeamNote(c.ID, c.ReceivedBy)
		}
	}
	if slices.Contains(c.Accepts, KindChat) {
		out.SendBy = append(out.SendBy, SendChat)
	}
	return out
}

func contactsOf(all []Contact) []contactFact {
	out := make([]contactFact, 0, len(all))
	for _, c := range all {
		out = append(out, contactOf(c))
	}
	return out
}

func callContacts(ctx context.Context, contacts Contacts, name string, arguments json.RawMessage) (Answer, error) {
	if name == FindContacts {
		return findContacts(ctx, contacts, arguments)
	}
	if err := tasktool.Decode(arguments, &struct{}{}); err != nil {
		return Answer{}, err
	}
	list, err := contacts.List(ctx)
	if err != nil {
		return Answer{}, err
	}
	return structured(struct {
		Note      string        `json:"note"`
		Own       []contactFact `json:"own"`
		Teams     []contactFact `json:"teams"`
		MoreOwn   bool          `json:"moreOwn"`
		MoreTeams bool          `json:"moreTeams"`
	}{Material, contactsOf(list.Own), contactsOf(list.Teams), list.MoreOwn, list.MoreTeams})
}

func findContacts(ctx context.Context, contacts Contacts, arguments json.RawMessage) (Answer, error) {
	var a seekArguments
	if err := tasktool.Decode(arguments, &a); err != nil {
		return Answer{}, err
	}
	s := ContactSearch{Kind: a.Kind, Team: strings.TrimSpace(a.Team)}
	if len(a.Query) > maxWordings {
		return Answer{}, errWordings
	}
	for _, wording := range a.Query {
		wording = strings.TrimSpace(wording)
		if wording == "" || utf8.RuneCountInString(wording) > maxWordingRunes {
			return Answer{}, errWordings
		}
		s.Wordings = append(s.Wordings, wording)
	}
	switch {
	case len(s.Wordings) == 0 && s.Team == "":
		return Answer{}, errSought
	case s.Kind != "" && s.Kind != ContactPerson && s.Kind != ContactBot && s.Kind != ContactTeam:
		return Answer{}, errContactKind
	}
	found, err := contacts.Find(ctx, s)
	if err != nil {
		return Answer{}, err
	}
	note := Material
	if len(found.Found) == 0 {
		note = Nobody
	}
	return structured(struct {
		Note  string        `json:"note"`
		Found []contactFact `json:"found"`
		More  bool          `json:"more"`
	}{note, contactsOf(found.Found), found.More})
}
