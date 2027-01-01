package hubtool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// Notice is a row of the bot's Inbox that is no mail: one thing that
// happened in a task, on a page or to the bot (ADR-0475 decision 9).
type Notice struct {
	ID string
	// Kind is the row's, and What the move, comment, question or event it
	// is of.
	Kind, What string
	// Link names what it is of, and Task, Page, Comment and Thread the
	// same where the tools take them.
	Link, Task, Page, Comment, Thread string
	// Title and Line are words of what it links, each perhaps another's.
	Title, Line string
	// Share names a page someone shared with the bot, which its tools do not open.
	Share    string
	Unshared *bool
	// Turn says the row waits for the bot.
	Turn bool
	By   tasktool.Person
	At   time.Time
	Read bool
}

// Notices are the rows of one bot's Inbox beside its mail, whether or
// not its place reaches a Cowork.
type Notices interface {
	// Personal says they are of the owner's own space.
	Personal() bool
	// Notices answers the latest first, and whether there are more.
	Notices(ctx context.Context, unread bool) (notices []Notice, more bool, err error)
	ReadNotices(ctx context.Context, ids []string) error
}

var errNoNotices = errors.New("this bot's notices are not kept here")

type markReadArguments struct {
	IDs []string `json:"ids"`
}

// maxMarked is how many notices one call marks read.
const maxMarked = 100

func markRead(ctx context.Context, notices Notices, arguments json.RawMessage) (Answer, error) {
	var args markReadArguments
	if err := tasktool.Decode(arguments, &args); err != nil {
		return Answer{}, err
	}
	if len(args.IDs) == 0 || len(args.IDs) > maxMarked {
		return Answer{}, fmt.Errorf("%w: name 1 to %d notices", tasktool.ErrArguments, maxMarked)
	}
	if err := notices.ReadNotices(ctx, args.IDs); err != nil {
		return Answer{}, err
	}
	return structured(map[string][]string{"read": args.IDs})
}

// noticeFact is a notice as a bot reads it.
type noticeFact struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	What string `json:"what,omitempty"`
	Link string `json:"link,omitempty"`
	Task string `json:"task,omitempty"`
	Page string `json:"page,omitempty"`
	// Share names a page someone shared with the bot, which its tools do
	// not open.
	Share   string `json:"share,omitempty"`
	Comment string `json:"comment,omitempty"`
	Thread  string `json:"thread,omitempty"`
	// Unshared is the conversation's, on the owner's own page.
	Unshared *bool     `json:"unshared,omitempty"`
	Turn     bool      `json:"yourTurn,omitempty"`
	By       whoFact   `json:"by"`
	At       time.Time `json:"at"`
	Read     bool      `json:"read"`
}

// inboxNotices is what an inbox answers beside its mail.
type inboxNotices struct {
	Notices []noticeFact `json:"notices,omitempty"`
	More    bool         `json:"moreNotices,omitempty"`
	// Unread says why the notices are missing.
	Unread   string         `json:"noticesUnread,omitempty"`
	Material []saidMaterial `json:"material,omitempty"`
	Note     string         `json:"note,omitempty"`
}

// noticesOf answers the bot's rows. Its mail is answered without them
// where they cannot be read, and where the place keeps none.
func noticesOf(ctx context.Context, notices Notices, unread bool) inboxNotices {
	if notices == nil {
		return inboxNotices{}
	}
	all, more, err := notices.Notices(ctx, unread)
	if err != nil {
		return inboxNotices{Unread: "the notices could not be read now: " + err.Error()}
	}
	out, m := inboxNotices{More: more}, &said{personal: notices.Personal()}
	for _, n := range all {
		out.Notices = append(out.Notices, noticeFact{
			ID: n.ID, Kind: n.Kind, What: n.What, Link: n.Link, Task: n.Task, Page: n.Page, Share: n.Share,
			Comment: n.Comment, Thread: n.Thread, Unshared: n.Unshared, Turn: n.Turn,
			By: whoOf(n.By), At: n.At, Read: n.Read,
		})
		by := m.anyone()
		if !m.personal && n.By.Standing != tasktool.StandingInOrg {
			by.Standing = n.By.Standing
		}
		m.add("title", n.ID, by, n.Title)
		if n.Line != "" {
			m.add("line", n.ID, by, n.Line)
		}
		m.name(n.By)
	}
	if out.Material = m.all; len(m.all) > 0 {
		out.Note = tasktool.Note
	}
	return out
}
