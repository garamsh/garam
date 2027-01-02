// Package inbox is the signed-in person's Inbox: garam's rows joined
// with those this PC makes itself, in garam's shape (ADR-0475 decisions
// 9 to 11 and 19). Of its own it makes the rows of the personal tasks.
package inbox

import (
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrYourTurn refuses to put away a row whose question is open.
	ErrYourTurn = errorx.NewWithCode(errorx.KindFailedPrecondition, "inbox.your_turn",
		"the row has an open question: answer it first", nil)
	// ErrUnknown refuses the ID of a row this PC has none of.
	ErrUnknown = errorx.NewWithCode(errorx.KindNotFound, "inbox.unknown", "there is no such row", nil)
)

// own starts the ID of a row this PC made, whose marks it keeps itself.
// No row of garam's has one.
const own = "pc:"

// Own says whether this PC made the row id.
func Own(id string) bool { return strings.HasPrefix(id, own) }

// MailID is the ID of the row of this PC's mail id.
func MailID(id string) string { return own + "mail:" + id }

// noticed starts the ID of a row of a comment on a page of this PC's.
const noticed = own + "notice:"

// NoticeID is the ID of the row of the page notice id.
func NoticeID(id string) string { return noticed + id }

// NoticeOf is the ID of the page notice whose row id is.
func NoticeOf(id string) (string, bool) { return strings.CutPrefix(id, noticed) }

// announcement starts the ID of a row of an organization's mail to
// every member. This PC keeps its marks and nothing else of it.
const announcement = own + "orgmail:"

// AnnouncementID is the ID of the row of the organizations' mail id.
func AnnouncementID(id string) string { return announcement + id }

// OfAnnouncement says whether the row id is one of such a mail's.
func OfAnnouncement(id string) bool { return strings.HasPrefix(id, announcement) }

// botMark starts the key a bot's marks of a row are kept under: a bot
// marks its own rows (ADR-0475 decision 13).
const botMark = "bot:"

// BotMarkID is the key of bot's marks of the row id.
func BotMarkID(bot, id string) string { return botMark + bot + "/" + id }

// OfTask says whether the row id is one of a personal task's.
func OfTask(id string) bool { _, ok := taskOf(id); return ok }

// taskOf is the ID of the task whose row id is.
func taskOf(id string) (string, bool) {
	// A bot's ID holds slashes, so its mark is cut where the row's ID
	// starts.
	if marked, ok := strings.CutPrefix(id, botMark); ok {
		if at := strings.Index(marked, "/"+own); at >= 0 {
			id = marked[at+1:]
		}
	}
	rest, ok := strings.CutPrefix(id, own)
	kind, rest, _ := strings.Cut(rest, ":")
	kept, _, _ := strings.Cut(rest, ":")
	return kept, ok && (kind == "task" || kind == "comment" || kind == "diverged")
}

// What a row waits for.
const (
	TurnYours = "yours"
	TurnNone  = "none"
)

// Sender is who did what a row tells.
type Sender struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bot  bool   `json:"bot"`
	// Standing is `in_org`, `out_of_org` or `unknown`.
	Standing string `json:"standing"`
	// Address is the From address of an email's sender, whole. One from
	// outside has no ID, and Name is their own claim.
	Address string `json:"address,omitempty"`
	// Deleted says a person who deleted their account, who has no name.
	Deleted bool `json:"deleted,omitempty"`
}

// What of this PC's waits for the owner, as Subject.Source names it.
const (
	SourceMessage = "held_message"
	SourceTask    = "held_task"
	SourceComment = "held_comment"
	SourceGrant   = "grant"
	SourceAsk     = "owner_ask"
	SourceCard    = "card"
	// SourceOrgCard is a card of a chat with a bot on a cluster.
	SourceOrgCard = "org_card"
	// SourceSeat is a seat that waits for the owner's answer.
	SourceSeat = "seat"
	// SourceSeatSkills is the skills a seat waits to have accepted.
	SourceSeatSkills = "seat_skills"
	SourceAddress    = "site_address"
)

// EventOffer marks a row of a bot's ask to apply for a seat, whose
// title is the seat's name.
const EventOffer = "offer"

// EventDiverged marks the row of a personal task whose page an earlier
// version wrote after the task was made of it.
const EventDiverged = "diverged"

// Subject is the move, comment, question or other thing a row is of.
type Subject struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Move      string `json:"move,omitempty"`
	Event     string `json:"event,omitempty"`
	Company   string `json:"company,omitempty"`
	Mentioned bool   `json:"mentioned,omitempty"`
	// EmailNotice is what an `email_notice` row tells of a bot's email.
	EmailNotice string `json:"emailNotice,omitempty"`
	// Source says which of this PC's waiting things ID names, empty on
	// any other row. The app draws what the thing says before it takes an
	// answer: the row holds no button.
	Source string `json:"source,omitempty"`
}

// Ask is the question of a row, while it is open.
type Ask struct {
	Question string            `json:"question,omitempty"`
	Text     string            `json:"text"`
	Buttons  []worktask.Button `json:"buttons"`
	Context  string            `json:"context,omitempty"`
	Multiple bool              `json:"multiple,omitempty"`
}

// Outcome is how what a row asked ended.
type Outcome struct {
	At        time.Time `json:"at"`
	By        *Sender   `json:"by,omitempty"`
	Label     string    `json:"label,omitempty"`
	Words     string    `json:"words,omitempty"`
	TakenBack bool      `json:"takenBack"`
}

// Row is one thing that happened.
type Row struct {
	ID string `json:"id"`
	// Org is the organization's slug, empty for a row of none.
	Org     string    `json:"org,omitempty"`
	OrgName string    `json:"orgName,omitempty"`
	At      time.Time `json:"at"`
	// Kind is `task`, `question`, `mail`, `request` or `event`.
	Kind  string  `json:"kind"`
	Link  string  `json:"link"`
	Of    Subject `json:"of"`
	From  *Sender `json:"from,omitempty"`
	Title string  `json:"title,omitempty"`
	Line  string  `json:"line,omitempty"`
	// LineBy is who wrote Line in a personal task's row, which is not
	// From where the line is a question's and the row its answer's.
	LineBy string `json:"-"`
	// Body is the whole text of an organization's mail, which this PC
	// reads nowhere else.
	Body    string   `json:"body,omitempty"`
	Turn    string   `json:"turn"`
	Ask     *Ask     `json:"ask,omitempty"`
	Outcome *Outcome `json:"outcome,omitempty"`
	// Reply is what one line sent from the row becomes: `answer`,
	// `comment`, `mail`, `page` or `none`.
	Reply   string     `json:"reply"`
	Preview string     `json:"preview"`
	Read    bool       `json:"read"`
	Done    bool       `json:"done"`
	Later   *time.Time `json:"later,omitempty"`
	Edited  bool       `json:"edited"`
	Deleted bool       `json:"deleted"`
}

// List is the rows, the newest first.
type List struct {
	Rows []Row `json:"rows"`
	// Yours is garam's count of the lines that wait for the person, which
	// leaves this PC's rows out, and Unread how many rows of both they
	// have not opened.
	Yours  int                `json:"yours"`
	Unread int                `json:"unread"`
	Orgs   []worktask.OrgRead `json:"orgs"`
	// OrgsUnread says garam's part could not be read, so the list holds
	// this PC's rows alone.
	OrgsUnread bool `json:"orgsUnread"`
	// Moving says the personal tasks are not in the list yet.
	Moving bool `json:"moving"`
	// Unopened is how many personal tasks do not open or were not made
	// of their pages, so their rows are not here.
	Unopened int `json:"unopened"`
	// Locked says the keychain keeps the personal tasks shut, and
	// PCUnread that this PC's rows could not be read for another reason.
	Locked   bool `json:"locked"`
	PCUnread bool `json:"pcUnread"`
	// More are the links that have rows older than those here.
	More []string `json:"more,omitempty"`
	// OutsideOrgs is how reading the rows of no organization went, empty
	// or `read` where it did.
	OutsideOrgs string `json:"outsideOrgs,omitempty"`
	// Truncated says there are rows past the pages that were read.
	Truncated bool `json:"truncated"`
}

// Marks is what the reader sets on rows; a field left out stays. Later
// is a time in RFC 3339, empty to take it back.
type Marks struct {
	IDs   []string `json:"ids"`
	Read  *bool    `json:"read,omitempty"`
	Done  *bool    `json:"done,omitempty"`
	Later *string  `json:"later,omitempty"`
}
