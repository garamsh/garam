package message

import (
	"context"
	"crypto/rand"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Participants is who can send and receive. A group's identifier
// resolves to its lead.
type Participants interface {
	Resolve(ctx context.Context, id string) (participant.Participant, error)
}

// Service is what the hub does with messages.
type Service interface {
	// Send keeps d if the hub allows it, holding one that needs the
	// owner's grant, and answers ErrDenied for one it refuses. A chat to
	// a bot becomes its task.
	Send(ctx context.Context, d Draft) (Message, error)
	// Receive keeps mail from a correspondent, a participant that stands
	// for someone outside this PC, in the inbox of bot, unread. It
	// wakes nobody and is held for nobody: the organization that sent
	// it decided it may (ADR-0258). A sender that is a bot of this PC
	// or the owner is refused.
	Receive(ctx context.Context, bot, correspondent, body string) (Message, error)
	// Fits says whether Send takes body as a message's text: one with
	// text that the daemon reads in one request.
	Fits(body string) bool
	// Wake keeps w as the actor's chat to the next owner, a group's
	// lead for a group, if the hub allows it as a wake. It holds one
	// that needs the owner's grant and keeps one it refuses as refused.
	// Asked again under an ID it keeps, it answers what that came to.
	// An actor waking themself, or a group they lead, wakes nobody.
	Wake(ctx context.Context, w Wake) (Woken, error)
	// InHand answers nil where who acts from task as Send requires of a
	// sender: the owner from none, a bot from the task it has in hand.
	// Else it answers ErrNoTask.
	InHand(ctx context.Context, who, task string) error
	// Outcome answers what the wake it kept under id has come to since,
	// a held one approved or refused included.
	Outcome(ctx context.Context, id string) (Woken, error)
	// RefuseHandOffs refuses every held wake about one of items.
	RefuseHandOffs(ctx context.Context, items []string) error
	// Conversation answers the default chat between the two
	// participants, a task's result to a bot, which is mail, included.
	Conversation(ctx context.Context, a, b string) ([]Entry, error)
	// ConversationIn answers the chat of the thread between the owner
	// and a bot as Conversation does, a closed thread's included.
	ConversationIn(ctx context.Context, a, b, thread string) ([]Entry, error)
	// File answers the file at index of the message id, in the order it
	// was attached, or ErrNoFile.
	File(ctx context.Context, id string, index int) (Upload, error)
	// RecordToolUse keeps that bot called tool in the task of the
	// message task.
	RecordToolUse(ctx context.Context, bot, task, tool string) error
	// Events answers what happened in the chat of the thread between a
	// and b besides messages: tools used and other bots' answers, in
	// order.
	Events(ctx context.Context, a, b, thread string) ([]Event, error)
	// CreateThread opens a topic conversation of the owner with bot.
	CreateThread(ctx context.Context, bot, title string) (Thread, error)
	// Threads answers bot's open conversations with the owner: its
	// default one, then its topics, oldest first.
	Threads(ctx context.Context, bot string) ([]Thread, error)
	// RenameThread retitles a topic conversation.
	RenameThread(ctx context.Context, id, title string) error
	// CloseThread closes a topic conversation: it takes no new message,
	// and what it holds stays readable.
	CloseThread(ctx context.Context, id string) error
	// Conversations answers every chat the participant takes part in,
	// the latest first.
	Conversations(ctx context.Context, participant string) ([]Conversation, error)
	// Inbox answers the mail the participant received, read and unread.
	Inbox(ctx context.Context, participant string) ([]Mail, error)
	// MarkRead marks one mail of the participant's inbox read.
	MarkRead(ctx context.Context, participant, id string) error

	// Held answers the messages waiting for the owner.
	Held(ctx context.Context) ([]Message, error)
	// Approve sends the held message id, once, or granting its sender
	// that action to its recipient for good: wake for a hand-off.
	Approve(ctx context.Context, id string, forGood bool) error
	// Refuse keeps the held message id from ever being sent.
	Refuse(ctx context.Context, id string) error

	// UseTool says whether bot may call tool. A call needing a grant
	// answers ErrNeedsGrant and asks the owner for it.
	UseTool(ctx context.Context, bot, tool string) error
	// UseSecret says whether bot may use secret, and asks the
	// owner for the grant as UseTool does.
	UseSecret(ctx context.Context, bot, secret string) error
	// ReachSite says whether bot may reach host with a secret: the
	// secret's own sites decide for the PC, and an organization the bot
	// is shown to may refuse a host.
	ReachSite(ctx context.Context, bot, host string) error
	// Requests answers the grant requests waiting for the owner.
	Requests(ctx context.Context) ([]Request, error)
	// Grant adds the grant the request id asks for.
	Grant(ctx context.Context, id string) error
	// Decline closes the request id without a grant.
	Decline(ctx context.Context, id string) error
	// DeclineAll closes every open request for action on resource
	// without a grant.
	DeclineAll(ctx context.Context, action permission.Action, resource string) error

	// Deliver moves every bot's task one step on and answers the replies
	// it kept. A daemon that cannot be asked is no error: the tasks wait.
	// Only one call may run at a time.
	Deliver(ctx context.Context) ([]Message, error)
	// Notify calls tell with each chat sent to a person by another, a
	// reply or a hand-off among them, that no call took yet. Each is recorded as told before tell is
	// called, so it is told once at most, and one tell fails on is not
	// told again.
	Notify(ctx context.Context, tell func(Message) error) error
}

type service struct {
	// deciding holds from a check to the record of what it allowed:
	// permission.Check reserves neither the one reply nor a place under a
	// limit, so two sends at once could both pass.
	deciding sync.Mutex

	repository   Repository
	participants Participants
	permission   Permission
	bots         Bots
	now          func() time.Time
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(
	repository Repository, participants Participants, permission Permission, bots Bots,
	now func() time.Time,
) Service {
	return &service{
		repository: repository, participants: participants, permission: permission, bots: bots, now: now,
	}
}

func (s *service) Send(ctx context.Context, d Draft) (Message, error) {
	action, err := action(d.Kind)
	if err != nil {
		return Message{}, err
	}
	if !s.Fits(d.Body) {
		return Message{}, ErrBody
	}
	uploads, err := checkFiles(d)
	if err != nil {
		return Message{}, err
	}
	if len(uploads) > 0 {
		if err := s.bots.Carries(ctx); err != nil {
			return Message{}, err
		}
	}
	sender, err := s.participants.Resolve(ctx, d.Sender)
	if err != nil {
		return Message{}, errorx.Wrap(err, fmt.Sprintf("find the sender %q", d.Sender))
	}
	if sender.ID != d.Sender {
		return Message{}, ErrSender
	}
	recipient, err := s.participants.Resolve(ctx, d.Recipient)
	if err != nil {
		return Message{}, errorx.Wrap(err, fmt.Sprintf("find the recipient %q", d.Recipient))
	}

	s.deciding.Lock()
	defer s.deciding.Unlock()

	m := s.message(d.Kind, sender.ID, recipient.ID, d.Body, d.RepliedTo)
	m.Uploads = uploads
	for _, u := range uploads {
		m.Files = append(m.Files, FileInfo{Name: u.Name, Type: u.Type, Size: int64(len(u.Data))})
	}
	if recipient.ID != d.Recipient {
		m.Group = d.Recipient
	}
	running, err := s.place(ctx, &m, sender, d.Task)
	if err != nil {
		return Message{}, err
	}
	if err := s.settleThread(ctx, &m, sender, recipient, d.Thread, running); err != nil {
		return Message{}, err
	}
	if m.Thread != DefaultThread && !s.bots.Fits(headerRoom()+input(longestSender, m.Body, math.MaxInt32)) {
		return Message{}, ErrBody
	}
	about, err := s.about(ctx, m)
	if err != nil {
		return Message{}, err
	}
	answer, err := s.permission.Check(ctx, sender.ID, action, recipient.ID, about)
	if err != nil {
		return Message{}, errorx.Wrap(err, fmt.Sprintf("check the %s to %q", d.Kind, recipient.ID))
	}
	bot := ""
	switch answer {
	case permission.AnswerAllow:
		bot = woken(m, recipient)
	case permission.AnswerNeedsGrant:
		m.State = StateHeld
	default:
		return Message{}, errorx.Wrap(ErrDenied, fmt.Sprintf("send the %s to %q", d.Kind, recipient.ID))
	}
	return m, s.repository.Add(ctx, m, bot)
}

// Fits implements Service. The room kept is for the longest sender and
// the most unread mail a task's input can tell of.
func (s *service) Fits(body string) bool {
	return body != "" && s.bots.Fits(input(longestSender, body, math.MaxInt32))
}

// longestSender is a bot's identifier of the most characters, which
// takes more room in an input than the owner's.
var longestSender = strings.Repeat("a", participant.IDMax)

// place puts m in its wake chain. The owner's message starts one. What
// a bot sends belongs to the task it has in hand, one step deeper, and
// a bot sends nothing outside one, a reply included: else its chain
// could start again at depth 0.
func (s *service) place(
	ctx context.Context, m *Message, sender participant.Participant, task string,
) (*Task, error) {
	if m.RepliedTo != "" {
		from, _, err := s.repository.Received(ctx, sender.ID, m.RepliedTo)
		if err != nil {
			return nil, err
		}
		if from == "" {
			return nil, errorx.Wrap(ErrUnknown, fmt.Sprintf("reply to %q", m.RepliedTo))
		}
	}
	if sender.ID == participant.OwnerID {
		return nil, nil
	}
	running, err := s.inHand(ctx, sender.ID, task, "send")
	if err != nil {
		return nil, err
	}
	m.Chain, m.Depth = running.Message.Chain, running.Message.Depth+1
	return &running, nil
}

// InHand implements Service.
func (s *service) InHand(ctx context.Context, who, task string) error {
	if who == participant.OwnerID {
		return nil
	}
	_, err := s.inHand(ctx, who, task, "act")
	return err
}

// inHand answers bot's task in hand where task names it, and else
// ErrNoTask for what it does from task.
func (s *service) inHand(ctx context.Context, bot, task, does string) (Task, error) {
	running, ok, err := s.repository.Running(ctx, bot)
	if err != nil {
		return Task{}, err
	}
	if !ok || task == "" || running.Message.ID != task {
		return Task{}, errorx.Wrap(ErrNoTask, fmt.Sprintf("%s from %q's task %q", does, bot, task))
	}
	return running, nil
}

// about is what permission is told of m: the message it replies to and
// where its chain stands.
func (s *service) about(ctx context.Context, m Message) (permission.About, error) {
	wakes, err := s.repository.Wakes(ctx, m.Chain)
	if err != nil {
		return permission.About{}, err
	}
	return permission.About{
		RepliedTo: m.RepliedTo,
		Chain:     permission.Chain{Depth: m.Depth, Wakes: wakes},
	}, nil
}

func (s *service) Conversation(ctx context.Context, a, b string) ([]Entry, error) {
	return s.repository.Conversation(ctx, a, b, DefaultThread)
}

func (s *service) File(ctx context.Context, id string, index int) (Upload, error) {
	return s.repository.File(ctx, id, index)
}

func (s *service) ConversationIn(ctx context.Context, a, b, thread string) ([]Entry, error) {
	if thread == "" {
		thread = DefaultThread
	}
	if thread != DefaultThread {
		t, err := s.repository.Thread(ctx, thread)
		if err != nil {
			return nil, err
		}
		if t.Bot != a && t.Bot != b {
			return nil, errorx.Wrap(ErrThread, fmt.Sprintf("%q is not of %q and %q", thread, a, b))
		}
	}
	return s.repository.Conversation(ctx, a, b, thread)
}

func (s *service) RecordToolUse(ctx context.Context, bot, task, tool string) error {
	return s.repository.AddToolUse(ctx, ToolUse{ID: rand.Text(), Bot: bot, Task: task, Tool: tool, At: s.now().UTC()})
}

func (s *service) Events(ctx context.Context, a, b, thread string) ([]Event, error) {
	if thread == "" {
		thread = DefaultThread
	}
	return s.repository.Events(ctx, a, b, thread)
}

func (s *service) Conversations(ctx context.Context, participant string) ([]Conversation, error) {
	return s.repository.Conversations(ctx, participant)
}

func (s *service) Inbox(ctx context.Context, participant string) ([]Mail, error) {
	return s.repository.Inbox(ctx, participant)
}

func (s *service) MarkRead(ctx context.Context, participant, id string) error {
	marked, err := s.repository.Read(ctx, participant, id)
	if err == nil && !marked {
		err = ErrUnknown
	}
	return err
}

// message is a new Message, sent and starting its own chain. Its ID is
// random: the daemon never frees an identifier, so one counted by a
// database that was lost would collide.
func (s *service) message(kind Kind, sender, recipient, body, repliedTo string) Message {
	id := rand.Text()
	return Message{
		ID: id, Kind: kind, Sender: sender, Recipient: recipient, Body: body,
		RepliedTo: repliedTo, SentAt: s.now().UTC(), State: StateSent, Chain: id,
	}
}

func action(kind Kind) (permission.Action, error) {
	switch kind {
	case KindChat:
		return permission.ActionChatSend, nil
	case KindMail:
		return permission.ActionMailSend, nil
	}
	return "", ErrKind
}

// woken is the bot m gives a task to, or empty: only chat wakes.
func woken(m Message, recipient participant.Participant) string {
	if m.Kind == KindChat && recipient.Kind == participant.KindBot {
		return recipient.ID
	}
	return ""
}

// input is a task's input: who sent the message, the owner or a bot,
// the message, and how much mail is unread. The owner is the one
// person, so every other sender is a bot.
func input(sender, body string, unread int) string {
	who := "a bot"
	if sender == participant.OwnerID {
		who = "the owner"
	}
	text := fmt.Sprintf("From: %s (%s)\n\n%s", sender, who, body)
	if unread == 0 {
		return text
	}
	return fmt.Sprintf("%s\n\n(Unread mail in your inbox: %d)", text, unread)
}
