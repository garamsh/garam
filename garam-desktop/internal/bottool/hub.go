package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// callHub answers a call of one of hubtool's tools as c's bot. standing
// is why it is not known whether the bot is registered, which leaves
// its messages alone: its inbox then says that the notices were not
// read.
func (s *service) callHub(ctx context.Context, c Call, limited bool, standing error) Answer {
	place := hubtool.Place{Messages: messagesAs{service: s, call: c, limited: limited}}
	if s.cards != nil {
		place.Asks = asksAs{service: s, call: c, limited: limited}
	}
	if !limited && s.finder != nil {
		place.Finder = findAs{service: s, finder: s.finder, call: c}
	}
	switch {
	case !limited:
		place.Contacts = personalContacts{service: s, bot: c.Bot}
	case s.contacts != nil:
		place.Contacts = contactsAs{service: s, contacts: s.contacts, call: c}
	}
	kept := s.ownSkills
	if limited {
		kept = s.skills
	}
	if kept != nil {
		place.Skills = skillsAs{service: s, skills: kept, call: c, limited: limited}
	}
	if w, err := s.coworkOf(limited); err == nil {
		place.Cowork = coworkAs{service: s, cowork: w, tasks: s.coworks.tasks(limited), call: c, limited: limited}
	}
	if all := s.coworks.comments(limited); all != nil {
		as := commentsAs{service: s, comments: all, call: c, limited: limited}
		place.Comments, place.Notices = as, as
	}
	if standing != nil {
		place.Notices = unreadNotices{err: standing}
	}
	a, err := hubtool.Call(ctx, place, c.Name, c.Arguments)
	if errors.Is(err, errHeld) {
		return answered(heldAnswer)
	}
	if err != nil {
		return failed(err.Error())
	}
	return Answer{Text: a.Text, Structured: a.Structured}
}

// unreadNotices is the rows of a bot whose standing is not known.
type unreadNotices struct{ err error }

var _ hubtool.Notices = unreadNotices{}

// Personal implements hubtool.Notices.
func (unreadNotices) Personal() bool { return false }

// ReadNotices implements hubtool.Notices.
func (u unreadNotices) ReadNotices(context.Context, []string) error { return u.err }

func (u unreadNotices) Notices(context.Context, bool) ([]hubtool.Notice, bool, error) {
	return nil, false, u.err
}

// messagesAs is the hub's messages as the bot of one call.
type messagesAs struct {
	service *service
	call    Call
	limited bool
}

var _ hubtool.Messages = messagesAs{}

// Send implements hubtool.Messages, from the task the bot has in hand.
func (m messagesAs) Send(ctx context.Context, d hubtool.Message) (hubtool.Sent, error) {
	answers := d.Kind == hubtool.KindMail && d.ReplyTo != ""
	switch {
	case m.limited && answers && (strings.HasPrefix(d.To, "grn:") || strings.HasPrefix(d.To, organizationPrefix)):
		channel, err := m.channel(ctx)
		if err != nil {
			return hubtool.Sent{}, err
		}
		writer, err := m.brought(ctx, channel, d.ReplyTo)
		if errors.Is(err, hubtool.ErrNoWriter) {
			return m.answerForTeam(ctx, d)
		}
		if err != nil {
			return hubtool.Sent{}, err
		}
		if d.To == channel {
			d.To = writer
		}
		if err := hubtool.CheckAnswer(writer, d); err != nil {
			return hubtool.Sent{}, err
		}
		if registeredbot.IsTeam(writer) {
			return m.writeBack(ctx, d)
		}
		// The mail came here from the organization's participant, which
		// carries the answer back.
		d.To = channel
	case m.limited && strings.HasPrefix(d.To, "grn:"):
		return m.write(ctx, d)
	}
	kind := message.KindMail
	if d.Kind == hubtool.KindChat {
		kind = message.KindChat
	}
	made, err := m.service.messages.Send(ctx, message.Draft{
		Kind: kind, Sender: m.call.Bot, Recipient: d.To, Body: d.Text, RepliedTo: d.ReplyTo, Task: m.call.Task,
		StatusOnly: d.StatusOnly,
	})
	if err != nil {
		return hubtool.Sent{}, err
	}
	out := hubtool.Sent{ID: made.ID, State: string(made.State)}
	if made.Waits {
		out.State = "waiting"
		out.Note = "kept: you have sent your owner's other bots as many messages as an hour takes, " +
			"and it goes when the hour allows, so do not send it again"
	} else if made.State == message.StateHeld {
		m.service.heldCard(ctx, m.call.Bot, m.call.Task, ask.RefHeldMessage, made.ID)
		out.Note = "held for the owner's approval: it goes when the owner approves it, and not if they refuse it"
	}
	return out, nil
}

// organizationPrefix begins the identifier of the participant that
// stands for an organization.
const organizationPrefix = "org:"

// errOtherChannel is an answer that nothing would carry.
var errOtherChannel = errorx.New(errorx.KindInvalidArgument,
	"the mail replyTo names did not come from your organization, so nothing was sent: write without replyTo, to a person by "+hubtool.SendChat)

// brought answers who wrote the mail id that channel brought here: the
// identifier of a person or a bot, or the address of a team. It is
// errOtherChannel of mail another sent, and ErrNoWriter of mail that is
// not here.
func (m messagesAs) brought(ctx context.Context, channel, id string) (string, error) {
	all, err := m.service.messages.Inbox(ctx, m.call.Bot)
	if err != nil {
		return "", err
	}
	for _, one := range all {
		if one.ID != id {
			continue
		}
		writer, ok := registeredbot.WriterOf(one.Body)
		if one.Sender != channel || !ok {
			return "", errOtherChannel
		}
		return writer, nil
	}
	return "", hubtool.ErrNoWriter
}

// writeBack sends d, which answers a team's answer, to that team: garam
// knows the answer by its own id.
func (m messagesAs) writeBack(ctx context.Context, d hubtool.Message) (hubtool.Sent, error) {
	if m.service.remotes == nil {
		return hubtool.Sent{}, errNoChannel
	}
	remote, err := m.service.remotes(ctx, m.call.Bot, d.ReplyTo)
	if err != nil {
		return hubtool.Sent{}, err
	}
	d.ReplyTo = remote
	return m.write(ctx, d)
}

// answerForTeam sends d, which answers what was written to a team the
// bot receives for.
func (m messagesAs) answerForTeam(ctx context.Context, d hubtool.Message) (hubtool.Sent, error) {
	received, _, err := m.TeamMail(ctx)
	if err != nil {
		return hubtool.Sent{}, err
	}
	for _, one := range received {
		if one.ID != d.ReplyTo {
			continue
		}
		if err := hubtool.CheckAnswer(one.Writer(), d); err != nil {
			return hubtool.Sent{}, err
		}
		return m.write(ctx, d)
	}
	return hubtool.Sent{}, hubtool.ErrNoWriter
}

// TeamMail implements hubtool.Messages: garam keeps it until it is
// answered, so it is read there each time and none is kept here. A bot
// of the owner's receives for no team.
func (m messagesAs) TeamMail(ctx context.Context) ([]hubtool.Mail, bool, error) {
	if !m.limited || m.service.contacts == nil {
		return nil, false, nil
	}
	mail, more, err := m.service.contacts.TeamMail(ctx, m.call.Bot)
	if err != nil {
		return nil, false, err
	}
	given, err := m.service.messages.GivenWork(ctx, m.call.Bot, m.call.Task)
	if err != nil {
		return nil, false, err
	}
	if given {
		for i := range mail {
			mail[i].Body = hiddenGiven
		}
		return mail, more, nil
	}
	return mail, more, m.service.took(ctx, m.call, len(mail) > 0)
}

// Inbox implements hubtool.Messages. It reads the whole inbox.
func (m messagesAs) Inbox(ctx context.Context) ([]hubtool.Mail, bool, error) {
	all, err := m.service.messages.Inbox(ctx, m.call.Bot)
	out := make([]hubtool.Mail, 0, len(all))
	given, marks := m.gives(), message.Marks(0)
	open, refused, pressed := false, make([]bool, len(all)), make([]bool, len(all))
	work, failed := m.service.messages.GivenWork(ctx, m.call.Bot, m.call.Task)
	if failed != nil {
		return nil, false, failed
	}
	if !m.limited {
		// Of an isolated bot nothing more is read.
		is, failed := m.service.open(ctx, m.call)
		if failed != nil {
			return nil, false, failed
		}
		open = is
	}
	if open {
		for i, one := range all {
			started, failed := m.service.messages.PressedFor(ctx, m.call.Bot, m.call.Task, one.ID)
			if failed != nil {
				return nil, false, failed
			}
			if pressed[i] = started; started {
				continue
			}
			no, failed := m.notAsked(ctx, one)
			if failed != nil {
				return nil, false, failed
			}
			refused[i] = no
		}
	}
	for i, one := range all {
		// A registered bot's mail is all garam-server's. The list of
		// another's inbox withholds what is marked, and read_mail gives it.
		body := one.Body
		switch {
		case !given(one):
			// The answer leaves it out.
			body = ""
		case open && refused[i]:
			body = waiting
		case pressed[i]:
			// The turn bears the request's marks since its wake.
			marks |= one.Marks &^ message.MarkOutside
		case work && m.call.Name != hubtool.ReadMail:
			body = hiddenGiven
		case m.limited:
			marks |= one.Marks | message.MarkOutside
		case m.call.Name == hubtool.ReadMail:
			marks |= one.Marks
		default:
			instead, err := m.service.stands(ctx, m.call, one.Marks)
			if err != nil {
				return nil, false, err
			}
			if instead != "" {
				body = instead
			}
		}
		out = append(out, hubtool.Mail{
			ID: one.ID, From: one.Sender, Group: one.Group, ReplyTo: one.RepliedTo, Standing: string(one.Standing),
			SentAt: one.SentAt, Read: one.Read, Body: body, Owner: one.Sender == participant.OwnerID,
			Team: m.teamOf(one),
		})
	}
	if err != nil {
		return out, false, err
	}
	return out, false, m.service.tookMarked(ctx, m.call, marks, false)
}

// notAsked says whether one is mail that a bot with no sandbox is not
// given. What began away is held by its own rule.
func (m messagesAs) notAsked(ctx context.Context, one message.Mail) (bool, error) {
	switch {
	case one.Marks.Away():
		return false, nil
	case one.Marks.Outside():
		return true, nil
	case mayAsk(m.call, nil, one.Sender):
		return false, nil
	}
	askers, err := m.service.askersOf(ctx, m.call, one.ID)
	return !mayAsk(m.call, askers, one.Sender), err
}

// withheldMail says whether id is mail that c's bot, which runs with no
// sandbox, is not given.
func (m messagesAs) withheldMail(ctx context.Context, id string) (bool, error) {
	all, err := m.service.messages.Inbox(ctx, m.call.Bot)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(all, func(one message.Mail) bool { return one.ID == id })
	if i < 0 {
		return false, nil
	}
	if pressed, err := m.service.messages.PressedFor(ctx, m.call.Bot, m.call.Task, id); err != nil || pressed {
		return false, err
	}
	if refused, err := m.notAsked(ctx, all[i]); err != nil || !refused {
		return false, err
	}
	return m.service.open(ctx, m.call)
}

// gives says of each mail of the inbox whether the call answers with
// it: read_mail with the one it names, and list_inbox with all it
// lists.
func (m messagesAs) gives() func(message.Mail) bool {
	var a struct {
		ID         string `json:"id"`
		UnreadOnly bool   `json:"unreadOnly"`
	}
	// hubtool refused arguments it cannot read before it asked.
	_ = json.Unmarshal(m.call.Arguments, &a)
	return func(one message.Mail) bool {
		if m.call.Name == hubtool.ReadMail {
			return one.ID == a.ID
		}
		return !a.UnreadOnly || !one.Read
	}
}

// teamOf is the team whose answer one is, nil where it is none's. Only
// what an organization's participant brought names one.
func (m messagesAs) teamOf(one message.Mail) *hubtool.MailTeam {
	if !m.limited || !strings.HasPrefix(one.Sender, organizationPrefix) {
		return nil
	}
	team, closed, ok := registeredbot.TeamOf(one.Body)
	switch {
	case !ok:
		return nil
	case closed:
		return &hubtool.MailTeam{ID: team, State: hubtool.TeamMailClosed}
	}
	return &hubtool.MailTeam{ID: team, State: hubtool.TeamMailAnswer}
}

// MarkRead implements hubtool.Messages. Mail that a bot with no sandbox is
// not given stays unread.
func (m messagesAs) MarkRead(ctx context.Context, id string) error {
	if !m.limited {
		withheld, err := m.withheldMail(ctx, id)
		if err != nil || withheld {
			return err
		}
	}
	return m.service.messages.MarkRead(ctx, m.call.Bot, id)
}

// coworkAs is a Cowork as the bot of one call. tasks is nil where the
// hub reaches none.
type coworkAs struct {
	service *service
	cowork  Cowork
	tasks   Tasks
	call    Call
	// limited says the Cowork is the organization's, on garam-server.
	limited bool
}

var _ hubtool.Cowork = coworkAs{}

func hubNode(n document.Node) hubtool.Node {
	out := hubtool.Node{
		ID: n.ID, Path: n.Path, Name: n.Name, Type: string(n.Type), Body: n.Body, Properties: n.Properties,
		Author: n.Author, Editor: n.Editor, Version: n.Version, ChangedAt: n.ChangedAt,
	}
	if n.Drawer != nil {
		out.Drawer = &hubtool.Drawer{DefaultType: string(n.Drawer.DefaultType)}
		for _, f := range n.Drawer.Fields {
			out.Drawer.Fields = append(out.Drawer.Fields, hubtool.Field{Name: f.Name, Kind: string(f.Kind), Options: f.Options})
		}
	}
	return out
}

func hubNodes(all []document.Node, err error) ([]hubtool.Node, error) {
	out := make([]hubtool.Node, 0, len(all))
	for _, n := range all {
		out = append(out, hubNode(n))
	}
	return out, err
}

func nodeDraft(d hubtool.NodeDraft) document.NodeDraft {
	out := document.NodeDraft{
		Parent: d.Parent, Name: d.Name, Type: document.NodeType(d.Type), Body: d.Body, Properties: d.Properties,
	}
	if s := d.Schedule; s != nil {
		out.Schedule = &document.Schedule{Start: s.Start, End: s.End, Attendees: s.Attendees}
	}
	return out
}

func nodeChange(c hubtool.NodeChange) document.NodeChange {
	return document.NodeChange{Body: c.Body, Version: c.Version, Properties: c.Properties}
}

// Self implements hubtool.Cowork.
func (a coworkAs) Self(ctx context.Context) (string, error) { return a.cowork.Self(ctx, a.call.Bot) }

// Name implements hubtool.Cowork.
func (a coworkAs) Name() string { return a.call.Bot }

// listed answers the nodes of a list. An organization's are all
// outside and mark the turn; of this PC's, a marked one is answered
// with what was written withheld, and marks nothing.
func (a coworkAs) listed(
	ctx context.Context, outside bool, all []document.Node, err error,
) ([]hubtool.Node, error) {
	out, err := hubNodes(all, err)
	if err != nil {
		return out, err
	}
	if outside {
		return out, a.service.took(ctx, a.call, true)
	}
	drawers := map[string][]document.Node{}
	for i, n := range out {
		if n, err = a.shownPath(ctx, n, drawers); err != nil {
			return nil, err
		}
		if out[i], err = a.withheld(ctx, n); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// withheld is n as a list answers it: without its words where it is
// marked.
func (a coworkAs) withheld(ctx context.Context, n hubtool.Node) (hubtool.Node, error) {
	instead, err := a.service.withheld(ctx, a.call, n.ID)
	if err != nil || instead == "" {
		return n, err
	}
	return hubtool.Node{ID: n.ID, Type: n.Type, Name: instead, Version: n.Version, ChangedAt: n.ChangedAt}, nil
}

// gaveNode marks the turn by the node it was answered with, which is
// outside where outside is set.
func (a coworkAs) gaveNode(ctx context.Context, outside bool, n document.Node, err error) (hubtool.Node, error) {
	if err != nil {
		return hubNode(n), err
	}
	if err := a.service.notAnothers(ctx, a.call, n.ID); err != nil {
		return hubtool.Node{}, err
	}
	if err := a.service.took(ctx, a.call, outside, n.ID); err != nil || outside {
		return hubNode(n), err
	}
	return a.shownPath(ctx, hubNode(n), map[string][]document.Node{})
}

// wrote marks by the node a write answered, which the turn reads, and
// marks the node where the turn is marked.
func (a coworkAs) wrote(ctx context.Context, outside bool, n document.Node, err error) (hubtool.Node, error) {
	out := hubNode(n)
	if err != nil {
		return out, err
	}
	if err := a.service.echoed(ctx, a.call, outside, n.ID); err != nil {
		return out, err
	}
	if err := a.service.left(ctx, a.call, n.ID); err != nil || outside {
		return out, err
	}
	return a.shownPath(ctx, out, map[string][]document.Node{})
}

// linked says whether the call asks for a node other than id, so that
// id is one read_node lists beside the one asked for.
func (a coworkAs) linked(id string) bool {
	var args struct {
		ID string `json:"id"`
	}
	// hubtool refused arguments it cannot read before it asked.
	_ = json.Unmarshal(a.call.Arguments, &args)
	return a.call.Name == hubtool.ReadNode && tasktool.PageOf(args.ID) != id
}

// keyed is d under the ID its node is to take.
func (a coworkAs) keyed(ctx context.Context, d document.NodeDraft) (document.NodeDraft, error) {
	id, err := a.service.keyed(ctx, a.call, uuid.NewString)
	d.Key = id
	return d, err
}

// Children implements hubtool.Cowork.
func (a coworkAs) Children(ctx context.Context, parent string) ([]hubtool.Node, error) {
	all, err := a.cowork.Children(ctx, a.call.Bot, a.namedPath(ctx, parent))
	return a.listed(ctx, a.limited, all, err)
}

// Node implements hubtool.Cowork.
func (a coworkAs) Node(ctx context.Context, id string) (hubtool.Node, error) {
	// A task answers a page by a link to it.
	id = tasktool.PageOf(id)
	n, err := a.cowork.Node(ctx, a.call.Bot, id)
	if err == nil && !a.limited && a.linked(id) {
		shown, err := a.shownPath(ctx, hubNode(n), map[string][]document.Node{})
		if err != nil {
			return shown, err
		}
		return a.withheld(ctx, shown)
	}
	return a.gaveNode(ctx, a.limited, n, err)
}

// Search implements hubtool.Cowork.
func (a coworkAs) Search(ctx context.Context, under, query string) ([]hubtool.Node, error) {
	all, err := a.cowork.Search(ctx, a.call.Bot, a.namedPath(ctx, under), query)
	return a.listed(ctx, a.limited, all, err)
}

// Backlinks implements hubtool.Cowork.
func (a coworkAs) Backlinks(ctx context.Context, id string) ([]hubtool.Node, error) {
	all, err := a.cowork.Backlinks(ctx, a.call.Bot, id)
	return a.listed(ctx, a.limited, all, err)
}

// Create implements hubtool.Cowork.
func (a coworkAs) Create(ctx context.Context, d hubtool.NodeDraft) (hubtool.Node, error) {
	d.Parent = a.namedPath(ctx, d.Parent)
	draft, err := a.keyed(ctx, nodeDraft(d))
	if err != nil {
		return hubtool.Node{}, err
	}
	n, err := a.cowork.Create(ctx, a.call.Bot, draft)
	return a.wrote(ctx, a.limited, n, err)
}

// Change implements hubtool.Cowork.
func (a coworkAs) Change(ctx context.Context, id string, c hubtool.NodeChange) (hubtool.Node, error) {
	if err := a.service.left(ctx, a.call, id); err != nil {
		return hubtool.Node{}, err
	}
	n, err := a.cowork.Change(ctx, a.call.Bot, id, nodeChange(c))
	return a.wrote(ctx, a.limited, n, err)
}

// Questions implements hubtool.Cowork. An organization's body holds no
// question, which is its task's (ADR-0475 decision 8), so only a
// personal page may still draw one.
func (a coworkAs) Questions(ctx context.Context, id string) ([]tasktool.Question, error) {
	if a.limited || a.tasks == nil {
		return nil, nil
	}
	questions, err := a.tasks.Questions(ctx, a.call.Bot, id)
	if err != nil {
		slog.WarnContext(ctx, "the questions of a page were not read", "bot", a.call.Bot, "error", err)
		return nil, fmt.Errorf("read the page's questions: %w", err)
	}
	open, err := a.service.open(ctx, a.call)
	if err != nil {
		return nil, err
	}
	if open {
		askers, err := a.service.askersOf(ctx, a.call, id)
		if err != nil {
			return nil, err
		}
		questions = askedQuestions(a.call, askers, questions)
	}
	return questions, nil
}

// memoryOutside says whether the bot's memory is on garam-server, as
// a registered bot's is unless this PC keeps it.
func (a coworkAs) memoryOutside() bool {
	switch a.cowork.(type) {
	case MemoryHere, PersonalCowork:
		return false
	}
	return a.limited
}

// Memory implements hubtool.Cowork.
func (a coworkAs) Memory(ctx context.Context, parent, query string) ([]hubtool.Node, error) {
	all, err := a.cowork.Memory(ctx, a.call.Bot, a.namedPath(ctx, parent), query)
	return a.listed(ctx, a.memoryOutside(), all, err)
}

// MemoryNode implements hubtool.Cowork.
func (a coworkAs) MemoryNode(ctx context.Context, id string) (hubtool.Node, error) {
	n, err := a.cowork.MemoryNode(ctx, a.call.Bot, id)
	return a.gaveNode(ctx, a.memoryOutside(), n, err)
}

// Remember implements hubtool.Cowork.
func (a coworkAs) Remember(ctx context.Context, d hubtool.NodeDraft) (hubtool.Node, error) {
	d.Parent = a.namedPath(ctx, d.Parent)
	draft, err := a.keyed(ctx, nodeDraft(d))
	if err != nil {
		return hubtool.Node{}, err
	}
	n, err := a.cowork.Remember(ctx, a.call.Bot, draft)
	return a.wrote(ctx, a.memoryOutside(), n, err)
}

// ChangeMemory implements hubtool.Cowork.
func (a coworkAs) ChangeMemory(ctx context.Context, id string, c hubtool.NodeChange) (hubtool.Node, error) {
	if err := a.service.left(ctx, a.call, id); err != nil {
		return hubtool.Node{}, err
	}
	n, err := a.cowork.ChangeMemory(ctx, a.call.Bot, id, nodeChange(c))
	return a.wrote(ctx, a.memoryOutside(), n, err)
}

// Forget implements hubtool.Cowork.
func (a coworkAs) Forget(ctx context.Context, id string) error {
	return a.cowork.Forget(ctx, a.call.Bot, id)
}
