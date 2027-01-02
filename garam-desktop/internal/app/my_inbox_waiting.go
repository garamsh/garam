package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	"github.com/garamsh/garam/lib/errorx"
)

// OwnerAsked is what bots on this PC wait for the owner to answer.
// MessageService is it.
type OwnerAsked interface {
	HeldMessages(ctx context.Context) ([]message.Message, error)
	HeldTasks(ctx context.Context) ([]bottool.HeldTask, error)
	HeldComments(ctx context.Context) ([]bottool.HeldComment, error)
	GrantRequests(ctx context.Context) ([]message.Request, error)
	OwnerAsks(ctx context.Context) ([]message.Ask, error)
	OpenCards(ctx context.Context) ([]cardask.Card, error)
	// OrgCards are the cards of the chats with the bots on clusters.
	OrgCards(ctx context.Context) ([]account.OrgCard, error)
	// Exchanged and MarkRead are the mail of the bots on this PC.
	Exchanged(ctx context.Context, participant string) ([]message.Mail, error)
	MarkRead(ctx context.Context, id string) error
}

// SiteNames are the names the bots' secrets go to inside a network.
type SiteNames interface {
	List(ctx context.Context) ([]siteaddress.Name, error)
}

// SeatsHeld are the seats that wait on the owner or hold their bot.
// RegisteredBotService is it.
type SeatsHeld interface {
	Seats(ctx context.Context) ([]registeredbot.SeatView, error)
}

// OwnerWaiting is everything of this PC's that waits for the owner.
type OwnerWaiting struct {
	Asked  OwnerAsked
	Sites  SiteNames
	People document.Participants
	// Seats are the organizations' seats, nil for none.
	Seats SeatsHeld
}

// WithWaiting has the Inbox list what waits on this PC.
func WithWaiting(w OwnerWaiting) MyInboxOption {
	return func(s *MyInboxService) { s.waiting = &w }
}

// endedKept is how long a row of what waited stays among those put away.
const endedKept = 30 * 24 * time.Hour

// waits says row is of a thing that still waits for the owner.
func waits(row inbox.Row) bool { return row.Of.Source != "" && row.Turn == inbox.TurnYours }

// waitingRows are the rows of what waits, and of what was seen to wait
// and no longer does. A source that cannot be read is said, and nothing
// of it is taken as ended.
func (s *MyInboxService) waitingRows(ctx context.Context) ([]inbox.Row, bool, error) {
	if s.waiting == nil {
		return nil, false, nil
	}
	now := s.now()
	if err := s.marks.ForgetWaited(ctx, now.Add(-endedKept)); err != nil {
		return nil, false, err
	}
	all, err := s.marks.Waited(ctx)
	if err != nil {
		return nil, false, err
	}
	kept := map[string]inbox.Waited{}
	for _, w := range all {
		kept[w.ID] = w
	}
	rows, failed := s.waiting.rows(ctx)
	seen := map[string]bool{}
	for i := range rows {
		id := rows[i].ID
		seen[id] = true
		w, found := kept[id]
		if rows[i].At.IsZero() {
			// An address has no time of its own: it is as old as its row.
			rows[i].At = now
			if found {
				rows[i].At = w.At
			}
		}
		if found && w.Ended.IsZero() {
			continue
		}
		if err := s.marks.KeepWaited(ctx, inbox.Waited{
			ID: id, Source: rows[i].Of.Source, Kind: rows[i].Kind, Of: rows[i].Of.ID,
			Bot: botOf(rows[i]), At: rows[i].At,
		}); err != nil {
			return nil, false, err
		}
	}
	for _, w := range all {
		if seen[w.ID] || slices.Contains(failed, w.Source) {
			continue
		}
		if w.Ended.IsZero() {
			w.Ended = now
			if err := s.marks.KeepWaited(ctx, w); err != nil {
				return nil, false, err
			}
		}
		row := waitingRow(w.Source, w.Kind, w.Of, w.At)
		row.Turn, row.Done = inbox.TurnNone, true
		row.Outcome = &inbox.Outcome{At: w.Ended}
		if w.Bot != "" {
			row.From = s.waiting.sender(ctx, w.Bot)
		}
		// What a seat's row is of starts with its organization.
		if w.Source == inbox.SourceSeat || w.Source == inbox.SourceSeatSkills {
			row.Org, _, _ = strings.Cut(w.Of, "/")
		}
		rows = append(rows, row)
	}
	return rows, len(failed) > 0, nil
}

// mailRows are the mail sent to the owner since the time given, and any
// older one still unread.
func (s *MyInboxService) mailRows(ctx context.Context, since time.Time) ([]inbox.Row, error) {
	if s.waiting == nil {
		return nil, nil
	}
	mails, err := s.waiting.Asked.Exchanged(ctx, participant.OwnerID)
	if err != nil {
		return nil, err
	}
	var rows []inbox.Row
	for _, m := range mails {
		if m.Recipient != participant.OwnerID || (m.Read && m.SentAt.Before(since)) {
			continue
		}
		id := inbox.MailID(m.ID)
		from := s.waiting.sender(ctx, m.Sender)
		if m.Standing != "" {
			from.Standing = string(m.Standing)
		}
		rows = append(rows, inbox.Row{
			ID: id, At: m.SentAt, Kind: "mail", Link: id, Of: inbox.Subject{Type: "mail", ID: m.ID},
			From: from, Line: inbox.FirstLine(m.Body), Turn: inbox.TurnNone, Reply: "mail",
			Preview: "read", Read: m.Read,
		})
	}
	return rows, nil
}

func botOf(row inbox.Row) string {
	if row.From == nil {
		return ""
	}
	return row.From.ID
}

func waitingRow(source, kind, of string, at time.Time) inbox.Row {
	id := "pc:" + source + ":" + of
	return inbox.Row{
		ID: id, At: at, Kind: kind, Link: id, Of: inbox.Subject{Type: kind, ID: of, Source: source},
		Turn: inbox.TurnYours, Reply: "none", Preview: "read",
	}
}

// rows are what waits now, and the sources that could not be read.
func (w *OwnerWaiting) rows(ctx context.Context) (out []inbox.Row, failed []string) {
	add := func(source, kind, of, bot string, at time.Time, title, line string) {
		row := waitingRow(source, kind, of, at)
		row.Title, row.Line = inbox.FirstLine(title), inbox.FirstLine(line)
		if bot != "" {
			row.From = w.sender(ctx, bot)
		}
		out = append(out, row)
	}
	unread := func(source string, err error) {
		if err != nil {
			failed = append(failed, source)
		}
	}

	messages, err := w.Asked.HeldMessages(ctx)
	unread(inbox.SourceMessage, err)
	for _, m := range messages {
		add(inbox.SourceMessage, "request", m.ID, m.Sender, m.SentAt, "", m.Body)
	}
	tasks, err := w.Asked.HeldTasks(ctx)
	unread(inbox.SourceTask, err)
	for _, t := range tasks {
		add(inbox.SourceTask, "request", t.ID, t.Bot, t.HeldAt, t.Title, "")
	}
	comments, err := w.Asked.HeldComments(ctx)
	unread(inbox.SourceComment, err)
	for _, c := range comments {
		add(inbox.SourceComment, "request", c.ID, c.Bot, c.HeldAt, c.Title, c.Body)
	}
	grants, err := w.Asked.GrantRequests(ctx)
	unread(inbox.SourceGrant, err)
	for _, r := range grants {
		if r.State == message.RequestOpen {
			add(inbox.SourceGrant, "request", r.ID, r.Principal, r.AskedAt, "", "")
		}
	}
	asks, err := w.Asked.OwnerAsks(ctx)
	unread(inbox.SourceAsk, err)
	for _, a := range asks {
		if a.State != message.AskOpen {
			continue
		}
		if a.Offer == nil {
			add(inbox.SourceAsk, "question", a.ID, a.Bot, a.AskedAt, "", a.Question)
			continue
		}
		// An application's question is made here in English, so the row
		// names the seat and the screen says the rest.
		add(inbox.SourceAsk, "question", a.ID, a.Bot, a.AskedAt, a.Offer.Name, "")
		out[len(out)-1].Of.Event = inbox.EventOffer
	}
	cards, err := w.Asked.OpenCards(ctx)
	unread(inbox.SourceCard, err)
	for _, c := range cards {
		// A task's question is listed by the task's own row, and a card
		// whose asked text is unread only points at what is listed here.
		if c.RefKind == cardask.RefQuestion || (c.Unread && c.RefKind != "") {
			continue
		}
		add(inbox.SourceCard, "question", c.ID, c.Bot, c.AskedAt, c.Message, "")
	}
	bounded, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	cluster, err := w.Asked.OrgCards(bounded)
	unread(inbox.SourceOrgCard, err)
	for _, c := range cluster {
		row := waitingRow(inbox.SourceOrgCard, "question", c.ID, c.AskedAt)
		row.Title, row.OrgName = inbox.FirstLine(c.Message), c.OrgName
		row.Org, _ = clusterBot(c.Bot)
		row.From = &inbox.Sender{ID: c.Bot, Name: c.BotName, Bot: true, Standing: "in_org"}
		out = append(out, row)
	}
	if w.Seats != nil {
		asked, cancel := context.WithTimeout(ctx, orgListWait)
		defer cancel()
		seats, err := w.Seats.Seats(asked)
		if errorx.IsKind(err, errorx.KindUnauthenticated) {
			seats, err = nil, nil
		}
		unread(inbox.SourceSeat, err)
		for _, s := range seats {
			// The organization's skills wait apart from the terms.
			if s.SkillsWaiting > 0 {
				row := waitingRow(inbox.SourceSeatSkills, "request", s.Organization+"/"+s.ID, s.Terms.At)
				row.Org, row.Title = s.Organization, inbox.FirstLine(s.Terms.Name)
				out = append(out, row)
			}
			if !seatWaits(s) {
				continue
			}
			at := s.Terms.At
			if s.Request != nil {
				at = s.Request.At
			}
			row := waitingRow(inbox.SourceSeat, "request", s.Organization+"/"+s.ID, at)
			row.Org, row.Title = s.Organization, inbox.FirstLine(s.Terms.Name)
			out = append(out, row)
		}
	}
	names, err := w.Sites.List(ctx)
	unread(inbox.SourceAddress, err)
	for _, n := range names {
		if len(n.Found) > 0 || n.Taken {
			add(inbox.SourceAddress, "request", n.Host, "", time.Time{}, n.Host, "")
		}
	}
	return out, failed
}

// seatWaits says the owner's answer is waited for: a request of the
// organization's, or later instructions for the bot in the seat.
func seatWaits(s registeredbot.SeatView) bool {
	switch s.State {
	case registeredbot.SeatAsked:
		return s.Request != nil && s.Request.ByOrganization
	case registeredbot.SeatFilled:
		return s.Accepted != nil && s.Declined != s.Terms.Version
	}
	return false
}

func (w *OwnerWaiting) sender(ctx context.Context, id string) *inbox.Sender {
	out := &inbox.Sender{ID: id, Bot: !document.IsPerson(id), Standing: "unknown"}
	if found, err := w.People.Resolve(ctx, id); err == nil {
		out.Name = found.Name
	}
	return out
}
