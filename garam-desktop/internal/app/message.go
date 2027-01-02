package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	"github.com/google/uuid"
)

// MessageService is the owner's chat, mail, inbox and the sends and
// tool calls waiting for the owner, and the owner's chat with the bots
// their organizations placed on a cluster.
type MessageService struct {
	messages message.Service
	opens    Opens
	cluster  ClusterChat
	held     *bottool.HeldTasks
	// cards are what bots ask the owner with; nil keeps none.
	cards *cardask.Service
	// granting runs the grant of a secret's use as the secrets do.
	granting func(ctx context.Context, id string, grant func(context.Context) error) error
	// chatsOpened holds the bots whose chats were opened, each with a
	// line in its record, since the app started.
	chatsOpened sync.Map
	// unconfirmed holds, by clusterSend, the request ID of each message
	// to a cluster bot whose sending failed, which the same words sent
	// again go under.
	unconfirmed sync.Map
}

// clusterSend is what is said to a bot on a cluster.
type clusterSend struct{ org, bot, body, repliedTo string }

// ClusterChat is the signed-in person's chat with the bots their
// organizations placed on a cluster, kept by the platform (ADR-0303).
// *account.Client is one.
type ClusterChat interface {
	// Suggestions reports whether the person has the bot with's answers
	// come with a suggestion, and SetSuggestions keeps it.
	Suggestions(ctx context.Context, org, with string) (bool, error)
	SetSuggestions(ctx context.Context, org, with string, on bool) error
	// SetChat names or archives the person's chat with the bot with.
	SetChat(ctx context.Context, org, with string, name *string, archived *bool) error
	// DeleteChat deletes that chat.
	DeleteChat(ctx context.Context, org, with string) error
	// ChatBots lists the bots org placed on its clusters that the
	// person may chat with.
	ChatBots(ctx context.Context, org string) ([]account.ChatBot, error)
	// PostChat says body to the bot to in org's chat, answering the
	// message repliedTo where that is one, once however often it is said
	// under requestID.
	PostChat(ctx context.Context, org, to, body, repliedTo, requestID string) (account.ChatMessage, error)
	// ChatMessages answers a page of the person's chat with the bot with
	// in org, oldest first: the latest where pageToken is empty, and
	// next, which reads the page before it, empty at the chat's start;
	// the latest has suggestion, what the person might say next.
	ChatMessages(ctx context.Context, org, with, pageToken string) (
		said []account.ChatMessage, next, suggestion string, err error)
	// MyOrgChats reads the person's conversations in every
	// organization, or in only alone; orgs are those read one at a
	// time where the platform has no list of them all.
	MyOrgChats(ctx context.Context, only string, orgs []string) (account.OrgChats, error)
	// ReadChat marks the person's chat with the bot with in org read up
	// to the message upTo.
	ReadChat(ctx context.Context, org, with, upTo string) error
	// ChatCards answers the cards of the person's chat with the bot
	// with, MyChatCards those that wait in every organization, and
	// AnswerChatCard answers one as it was shown at revision.
	ChatCards(ctx context.Context, org, with string) ([]cardask.Card, error)
	MyChatCards(ctx context.Context) ([]account.OrgCard, error)
	AnswerChatCard(ctx context.Context, org, id, revision string, a card.Answer) (cardask.Card, error)
}

var _ ClusterChat = (*account.Client)(nil)

// ErrClusterBotFiles refuses files in a chat to a bot placed on a
// cluster: the platform's chat carries text alone.
var ErrClusterBotFiles = errorx.New(errorx.KindInvalidArgument, "a chat to a bot on a cluster carries no files")

// ErrChatNotOpened refuses the steps of a work whose conversation was
// not opened.
var ErrChatNotOpened = errorx.New(errorx.KindFailedPrecondition, "open the bot's chat to read its work's steps")

// WithClusterChat has s chat with the bots placed on the clusters of
// the person's organizations through chat. It is a function rather than
// a method so the page's bindings do not carry it.
func WithClusterChat(s *MessageService, chat ClusterChat) *MessageService {
	s.cluster = chat
	return s
}

// WithHeldTasks has s answer and decide the tasks held waits for the
// owner with. It is a function rather than a method so the page's
// bindings do not carry it.
func WithHeldTasks(s *MessageService, held *bottool.HeldTasks) *MessageService {
	s.held = held
	return s
}

// clusterBot answers the organization of bot where bot is the GRN of a
// bot placed on one of its clusters, `grn:<org>/iam/bot/<id>`, which no
// participant of the hub is named by.
func clusterBot(bot string) (string, bool) {
	g, err := grn.Parse(bot)
	if err != nil || g.Service != "iam" || g.ServiceType != "bot" || g.Organization == "" {
		return "", false
	}
	return g.Organization, true
}

// ChatBots lists the bots org placed on its clusters that the signed-in
// person may chat with, each with where it runs (ADR-0303). A chat to
// one is SendMessage with its GRN.
func (s *MessageService) ChatBots(ctx context.Context, org string) ([]account.ChatBot, error) {
	if s.cluster == nil {
		return nil, organization.ErrSignedOut
	}
	return s.cluster.ChatBots(ctx, org)
}

// OrgChats answers the owner's conversations in every organization;
// orgs are those this PC joined.
func (s *MessageService) OrgChats(ctx context.Context, orgs []string) (account.OrgChats, error) {
	return s.orgChats(ctx, "", orgs)
}

// ChatsOfOrg answers the owner's conversations in one organization
// alone, which "Try again" on it reads.
func (s *MessageService) ChatsOfOrg(ctx context.Context, org string) (account.OrgChats, error) {
	return s.orgChats(ctx, org, []string{org})
}

func (s *MessageService) orgChats(ctx context.Context, only string, orgs []string) (account.OrgChats, error) {
	if s.cluster == nil {
		return account.OrgChats{Chats: []account.OrgChat{}}, nil
	}
	return s.cluster.MyOrgChats(ctx, only, orgs)
}

// ReadOrgChat marks the owner's chat with a bot placed on a cluster read
// up to the message upTo.
func (s *MessageService) ReadOrgChat(ctx context.Context, bot, upTo string) error {
	org, ok := clusterBot(bot)
	if !ok || s.cluster == nil {
		return organization.ErrSignedOut
	}
	return s.cluster.ReadChat(ctx, org, bot, upTo)
}

// SetChat names or archives the owner's chat chat, which for a bot's
// first chat is the bot. An archived chat set back is listed again.
func (s *MessageService) SetChat(ctx context.Context, chat string, change message.ChatChange) error {
	if org, ok := clusterBot(chat); ok {
		if s.cluster == nil {
			return organization.ErrSignedOut
		}
		return s.cluster.SetChat(ctx, org, chat, change.Name, change.Archived)
	}
	if _, err := s.openedChat(ctx, chat); err != nil {
		return err
	}
	return s.messages.SetChat(ctx, chat, change)
}

// DeleteChat deletes the owner's chat chat, which for a bot's first chat
// is the bot: the words, their files and the engine's records of it. The
// bot, its memory and its other chats stay. It answers only when
// everything is gone, but for what it says is kept. The workers of the
// chat and what they keep are WorkerService.Workers, to show before it.
func (s *MessageService) DeleteChat(ctx context.Context, chat string) (message.Deletion, error) {
	if org, ok := clusterBot(chat); ok {
		if s.cluster == nil {
			return message.Deletion{}, organization.ErrSignedOut
		}
		return message.Deletion{}, s.cluster.DeleteChat(ctx, org, chat)
	}
	bot, err := s.openedChat(ctx, chat)
	if err != nil {
		return message.Deletion{}, err
	}
	deleted, err := s.messages.DeleteChat(ctx, chat)
	if err != nil {
		return deleted, err
	}
	// After, so that what is held while the bot is being stopped is
	// refused too, and a delete that fails refuses nothing.
	if s.cards != nil {
		if err := s.cards.ForgetChat(ctx, bot, chat, deleted.AskedAt); err != nil {
			return deleted, err
		}
	}
	// Last, so that a deletion cut off before this is finished later.
	return deleted, s.messages.EndDeletion(context.WithoutCancel(ctx), chat)
}

// TakeKept answers what deletions finished with nobody waiting left of
// bot's chats, once, which the chat with bot says.
func (s *MessageService) TakeKept(ctx context.Context, bot string) (message.Deletion, error) {
	if _, ok := clusterBot(bot); ok {
		return message.Deletion{}, nil
	}
	return s.messages.TakeLeft(ctx, bot)
}

// NewChats says whether BeginChat begins further chats here, which the
// page offers nothing of without.
func (s *MessageService) NewChats() bool { return s.messages.NewChats() }

// BeginChat begins another chat with a bot of this PC by its first
// message, and answers that message, whose chat is the new one's ID.
func (s *MessageService) BeginChat(
	ctx context.Context, bot, body string, files []message.Upload,
) (message.Message, error) {
	if _, ok := clusterBot(bot); ok {
		return message.Message{}, message.ErrNoNewChats
	}
	return s.chat(ctx, message.Draft{Recipient: bot, Body: body, Files: files, Here: true, NewChat: true})
}

// SendInChat is SendMessageWithFiles into one chat of the bot's. A bot
// placed on a cluster has the one chat, named by the bot.
func (s *MessageService) SendInChat(
	ctx context.Context, bot, chat, body, repliedTo string, files []message.Upload,
) (message.Message, error) {
	if _, ok := clusterBot(bot); ok {
		if chat != bot {
			return message.Message{}, message.ErrUnknownChat
		}
		return s.chat(ctx, message.Draft{Recipient: bot, Body: body, RepliedTo: repliedTo, Files: files})
	}
	return s.chat(ctx, message.Draft{
		Recipient: bot, Chat: chat, Body: body, RepliedTo: repliedTo, Files: files, Here: true,
	})
}

// botOfChat answers the bot whose chat chat is: a chat the hub keeps
// none of is named by the bot, as a first chat is.
func (s *MessageService) botOfChat(ctx context.Context, chat string) (string, error) {
	kept, err := s.messages.Chat(ctx, chat)
	if errors.Is(err, message.ErrUnknownChat) {
		return chat, nil
	}
	return kept.Bot, err
}

// openedChat is opened of the bot whose chat chat is, which it answers.
func (s *MessageService) openedChat(ctx context.Context, chat string) (string, error) {
	bot, err := s.botOfChat(ctx, chat)
	if err != nil {
		return "", err
	}
	return bot, s.opened(ctx, bot, botaccess.TargetChat)
}

// sendCluster says body to the bot placed on a cluster of org, as the
// owner, answering the message repliedTo where that is one, and answers
// it as the hub answers a chat it sent.
func (s *MessageService) sendCluster(
	ctx context.Context, org, bot, body, repliedTo string,
) (message.Message, error) {
	if s.cluster == nil {
		return message.Message{}, organization.ErrSignedOut
	}
	key := clusterSend{org, bot, body, repliedTo}
	held, _ := s.unconfirmed.LoadOrStore(key, uuid.NewString())
	name := held.(string)
	sent, err := s.cluster.PostChat(ctx, org, bot, body, repliedTo, name)
	if err != nil {
		// The answer may be all that was lost.
		said, _, _, readErr := s.cluster.ChatMessages(ctx, org, bot, "")
		at := slices.IndexFunc(said, func(m account.ChatMessage) bool { return m.RequestID == name })
		if readErr != nil || at < 0 {
			return message.Message{}, err
		}
		sent = said[at]
	}
	s.unconfirmed.CompareAndDelete(key, name)
	return clusterMessage(sent, bot), nil
}

// forgetAnswered drops the request ID of each message in said that the
// bot has answered since: the same words after that are a new message.
func (s *MessageService) forgetAnswered(bot string, said []account.ChatMessage) {
	s.unconfirmed.Range(func(key, name any) bool {
		at := slices.IndexFunc(said, func(m account.ChatMessage) bool { return m.RequestID == name })
		if at >= 0 && slices.ContainsFunc(said[at+1:], func(m account.ChatMessage) bool { return m.Sender == bot }) {
			s.unconfirmed.CompareAndDelete(key, name)
		}
		return true
	})
}

// clusterMessage is m of the owner's chat with bot as the hub words a
// chat: the owner is whichever side is not the bot.
func clusterMessage(m account.ChatMessage, bot string) message.Message {
	sender, recipient := participant.OwnerID, bot
	if m.Sender == bot {
		sender, recipient = bot, participant.OwnerID
	}
	out := message.Message{
		ID: m.ID, Kind: message.KindChat, Sender: sender, Recipient: recipient, Body: m.Body,
		RepliedTo: m.RepliedTo, SentAt: m.SentAt, State: message.StateSent,
		ContentFrom: m.ContentFrom,
	}
	if q := m.Quoted; q != nil {
		writer := func(sender string) string {
			if sender == bot {
				return bot
			}
			return participant.OwnerID
		}
		out.Quoted = &message.Quoted{Sender: writer(q.Sender), Body: q.Body, Again: q.Again}
		if said := q.Quoted; said != nil {
			out.Quoted.Quoted = &message.Said{Sender: writer(said.Sender), Body: said.Body}
		}
	}
	return out
}

// clusterEntry is m of the owner's chat with bot as a conversation shows
// it.
func clusterEntry(m account.ChatMessage, bot string) message.Entry {
	entry := message.Entry{Message: clusterMessage(m, bot)}
	if f := m.Failure; f != nil {
		entry.Failure = &message.Failure{Reason: f.Reason, Alone: f.Alone}
	}
	return entry
}

// NewMessageService returns the service over messages.
func NewMessageService(messages message.Service) *MessageService {
	return &MessageService{messages: messages}
}

// NewAccessedMessageService returns the service over messages whose
// owner's reads of another bot's mailbox and chat go through the rule
// table, which writes each to that bot's record (ADR-0258). The owner's
// sends do, through the messages given to the service. It is a function
// rather than a method so the page's bindings do not carry it.
func NewAccessedMessageService(messages message.Service, opens Opens) *MessageService {
	return &MessageService{messages: messages, opens: opens}
}

// WithSecretGrants has the approval of a bot's request for a secret
// grant it through secrets, whose gateway follows the grants. It is a
// function rather than a method so the page's bindings do not carry it.
func WithSecretGrants(s *MessageService, secrets secret.Service) *MessageService {
	s.granting = secrets.Granting
	return s
}

// opened is the owner's open of target of bot, which no bot but another
// is.
func (s *MessageService) opened(ctx context.Context, bot string, target botaccess.Target) error {
	if s.opens.Access == nil || bot == participant.OwnerID {
		return nil
	}
	if err := s.opens.open(ctx, participant.OwnerID, bot, target); err != nil {
		return err
	}
	if target == botaccess.TargetChat {
		s.chatsOpened.Store(bot, true)
	}
	return nil
}

// SendMessage keeps the owner's chat to the bot, which the courier
// gives it as a task. repliedTo is the message of the chat it quotes,
// empty for none. A bot placed on a cluster of an organization,
// named by its GRN, is chatted with on the platform, where the
// organization decides whether the owner may (ADR-0303).
func (s *MessageService) SendMessage(ctx context.Context, bot, body, repliedTo string) (message.Message, error) {
	return s.chat(ctx, message.Draft{Recipient: bot, Body: body, RepliedTo: repliedTo, Here: true})
}

// CheckTasks has the bot look at its tasks now, by instruction, the
// screen's fixed words: a chat as SendMessage sends, but none the owner
// wrote themselves (message.Draft.Own). What the bot reads for it is
// what others gave it, so a task it gives another in it is held as one
// from any other task is.
func (s *MessageService) CheckTasks(ctx context.Context, bot, instruction string) (message.Message, error) {
	if org, ok := clusterBot(bot); ok {
		return s.sendCluster(ctx, org, bot, instruction, "")
	}
	return s.messages.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: bot, Body: instruction,
		ForOrganization: true,
	})
}

// SendAgain sends the owner's chat id to the bot once more, as a reply
// to it, so both the app and the console read the first as sent again.
// What an automation sent goes out as that automation's still.
func (s *MessageService) SendAgain(ctx context.Context, bot, id string) (message.Message, error) {
	org, ok := clusterBot(bot)
	if !ok {
		return s.messages.Send(ctx, message.Draft{Sender: participant.OwnerID, Recipient: bot, Again: id})
	}
	if s.cluster == nil {
		return message.Message{}, organization.ErrSignedOut
	}
	said, _, _, err := s.cluster.ChatMessages(ctx, org, bot, "")
	if err != nil {
		return message.Message{}, err
	}
	for _, m := range said {
		if m.ID == id && m.Sender != bot {
			return s.sendCluster(ctx, org, bot, m.Body, id)
		}
	}
	return message.Message{}, errorx.Wrap(message.ErrUnknown, "send the chat again")
}

// SendMessageWithFiles keeps the owner's chat to the bot with the
// files attached to it. The core keeps their bytes.
func (s *MessageService) SendMessageWithFiles(
	ctx context.Context, bot, body, repliedTo string, files []message.Upload,
) (message.Message, error) {
	return s.chat(ctx, message.Draft{Recipient: bot, Body: body, RepliedTo: repliedTo, Files: files, Here: true})
}

// chat keeps draft as the owner's chat to its recipient, a bot of this
// PC or of a cluster, named as SendMessage names it.
func (s *MessageService) chat(ctx context.Context, draft message.Draft) (message.Message, error) {
	if org, ok := clusterBot(draft.Recipient); ok {
		if len(draft.Files) > 0 {
			return message.Message{}, ErrClusterBotFiles
		}
		return s.sendCluster(ctx, org, draft.Recipient, draft.Body, draft.RepliedTo)
	}
	draft.Kind = message.KindChat
	return s.send(ctx, draft)
}

// PassedOn is s for the app's other screens that send the owner's chat
// with words from somewhere else, a document's or a bot's memory: what
// they send is the owner's and is not taken as given in the chat
// (message.Draft.Here). It is a function so the page's bindings do not
// carry it.
func PassedOn(s *MessageService) PassedOnChats { return PassedOnChats{s} }

// PassedOnChats is what PassedOn answers.
type PassedOnChats struct{ service *MessageService }

// SendMessage is MessageService's, of words passed on.
func (p PassedOnChats) SendMessage(ctx context.Context, bot, body, repliedTo string) (message.Message, error) {
	return p.service.chat(ctx, message.Draft{Recipient: bot, Body: body, RepliedTo: repliedTo})
}

// SendMessageWithFiles is MessageService's, of words passed on.
func (p PassedOnChats) SendMessageWithFiles(
	ctx context.Context, bot, body, repliedTo string, files []message.Upload,
) (message.Message, error) {
	return p.service.chat(ctx, message.Draft{Recipient: bot, Body: body, RepliedTo: repliedTo, Files: files})
}

// MessageFile answers the file at index of a message of the owner's
// chat, in the order it was attached.
func (s *MessageService) MessageFile(ctx context.Context, id string, index int) (message.Upload, error) {
	return s.messages.File(ctx, id, index)
}

// SendMail keeps the owner's mail to recipient, answering the message
// repliedTo where that is one.
func (s *MessageService) SendMail(
	ctx context.Context, recipient, body, repliedTo string,
) (message.Message, error) {
	return s.send(ctx, message.Draft{
		Kind: message.KindMail, Recipient: recipient, Body: body, RepliedTo: repliedTo,
	})
}

func (s *MessageService) send(ctx context.Context, draft message.Draft) (message.Message, error) {
	// This is the one sender of what the owner wrote themselves: whatever
	// else sends as the owner leaves Own unset.
	draft.Sender, draft.Own = participant.OwnerID, true
	return s.messages.Send(ctx, draft)
}

// ConversationEvents answers what happened in the owner's chat chat
// besides messages: the tools the bot used and the answers other bots
// sent it, in order.
func (s *MessageService) ConversationEvents(ctx context.Context, chat string) ([]message.Event, error) {
	if _, ok := clusterBot(chat); ok {
		// The platform keeps none of a cluster bot's tools or workers.
		return nil, nil
	}
	if _, err := s.openedChat(ctx, chat); err != nil {
		return nil, err
	}
	return s.messages.Events(ctx, participant.OwnerID, chat)
}

// Waiting answers the messages whose tasks wait in the hub for the bot,
// oldest first.
func (s *MessageService) Waiting(ctx context.Context, bot string) ([]message.Entry, error) {
	if _, ok := clusterBot(bot); ok {
		// No task of the hub's waits for a bot on a cluster.
		return nil, nil
	}
	if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
		return nil, err
	}
	return s.messages.Waiting(ctx, bot)
}

// Works answers what every bot of this PC works on: the works that
// wait, run or ended within the last hour, in the order of their
// messages.
func (s *MessageService) Works(ctx context.Context) ([]message.Work, error) {
	return s.messages.Works(ctx)
}

// ChatWorks answers the works of the owner's chat with bot. A bot on a
// cluster has none here: the platform keeps them. A chat's works, their
// steps are of an open conversation, whose reading is what the bot's
// record holds: the screen reads them every few seconds, and none of
// those reads is an open of its own.
func (s *MessageService) ChatWorks(ctx context.Context, bot string) ([]message.Work, error) {
	if _, ok := clusterBot(bot); ok {
		return nil, nil
	}
	return s.messages.ChatWorks(ctx, bot)
}

// WorkSteps answers the steps of the work of the message id. It is read
// for an open conversation alone: while the work runs, the read has its
// running output reported.
func (s *MessageService) WorkSteps(ctx context.Context, id string) ([]message.Step, error) {
	if s.opens.Access != nil {
		bot, err := s.messages.WorkBot(ctx, id)
		if err != nil {
			return nil, err
		}
		if err := s.open(bot); err != nil {
			return nil, err
		}
	}
	return s.messages.WorkSteps(ctx, id)
}

// StopWork stops the work of the message id, and no other of the bot's,
// which the bot's record holds.
func (s *MessageService) StopWork(ctx context.Context, id string) error {
	if s.opens.Access != nil {
		bot, err := s.messages.WorkBot(ctx, id)
		if err != nil {
			return err
		}
		if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
			return err
		}
	}
	return s.messages.StopWork(ctx, id)
}

// Conversation answers the owner's chat chat, which for a bot's first
// chat is the bot: all of it, oldest first, or its latest page for a bot
// placed on a cluster.
func (s *MessageService) Conversation(ctx context.Context, chat string) ([]message.Entry, error) {
	if org, ok := clusterBot(chat); ok {
		return s.clusterConversation(ctx, org, chat)
	}
	bot, err := s.openedChat(ctx, chat)
	if err != nil {
		return nil, err
	}
	entries, err := s.messages.Conversation(ctx, participant.OwnerID, chat)
	if err != nil || len(entries) == 0 {
		return entries, err
	}
	last := &entries[len(entries)-1]
	last.Suggestion = s.messages.Suggested(bot, last.ID)
	return entries, nil
}

// SetSuggestions has the bot asked, or not, for what the owner might say
// next (ADR-0424). A bot of this PC is named by its name and a cluster's
// by its GRN, whose setting garam keeps.
func (s *MessageService) SetSuggestions(ctx context.Context, bot string, on bool) error {
	if org, ok := clusterBot(bot); ok {
		if s.cluster == nil {
			return organization.ErrSignedOut
		}
		return s.cluster.SetSuggestions(ctx, org, bot, on)
	}
	if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
		return err
	}
	return s.messages.SetSuggestions(ctx, bot, on)
}

// Suggestions reports whether the bot is asked for them.
func (s *MessageService) Suggestions(ctx context.Context, bot string) (bool, error) {
	if org, ok := clusterBot(bot); ok {
		if s.cluster == nil {
			return false, organization.ErrSignedOut
		}
		return s.cluster.Suggestions(ctx, org, bot)
	}
	if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
		return false, err
	}
	return s.messages.Suggestions(ctx, bot)
}

func (s *MessageService) clusterConversation(ctx context.Context, org, bot string) ([]message.Entry, error) {
	if s.cluster == nil {
		return nil, organization.ErrSignedOut
	}
	said, _, suggestion, err := s.cluster.ChatMessages(ctx, org, bot, "")
	if err != nil {
		return nil, err
	}
	s.forgetAnswered(bot, said)
	entries := make([]message.Entry, 0, len(said))
	for _, m := range said {
		entries = append(entries, clusterEntry(m, bot))
	}
	if len(entries) > 0 {
		entries[len(entries)-1].Suggestion = suggestion
	}
	return entries, nil
}

// ChatPage is a page of a chat read back from its latest.
type ChatPage struct {
	Messages []message.Entry `json:"messages"`
	// Next reads the page before this one, empty at the chat's start.
	Next string `json:"next"`
}

// EarlierChat answers a page of the owner's chat with bot older than
// what Conversation answers: the page pageToken reads, or, with none,
// the latest, whose Next reads the first earlier one. A bot of this PC
// has its whole chat in Conversation, so it has none.
func (s *MessageService) EarlierChat(ctx context.Context, bot, pageToken string) (ChatPage, error) {
	org, ok := clusterBot(bot)
	if !ok {
		return ChatPage{}, nil
	}
	if s.cluster == nil {
		return ChatPage{}, organization.ErrSignedOut
	}
	said, next, _, err := s.cluster.ChatMessages(ctx, org, bot, pageToken)
	if err != nil {
		return ChatPage{}, err
	}
	page := ChatPage{Messages: make([]message.Entry, 0, len(said)), Next: next}
	for _, m := range said {
		page.Messages = append(page.Messages, clusterEntry(m, bot))
	}
	return page, nil
}

// ConversationBetween answers the chat between two participants, which
// the owner reads and does not take part in.
func (s *MessageService) ConversationBetween(ctx context.Context, a, b string) ([]message.Entry, error) {
	for _, bot := range []string{a, b} {
		if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
			return nil, err
		}
	}
	return s.messages.Conversation(ctx, a, b)
}

// Conversations answers every chat the participant takes part in, the
// latest first.
func (s *MessageService) Conversations(ctx context.Context, participant string) ([]message.Conversation, error) {
	if err := s.opened(ctx, participant, botaccess.TargetChat); err != nil {
		return nil, err
	}
	return s.messages.Conversations(ctx, participant)
}

// Exchanged answers the mail the participant sent or received, its
// threads with each participant on the other end, in order. What it
// sent reads as read.
func (s *MessageService) Exchanged(ctx context.Context, participant string) ([]message.Mail, error) {
	if err := s.opened(ctx, participant, botaccess.TargetMailbox); err != nil {
		return nil, err
	}
	return s.messages.Exchanged(ctx, participant)
}

// MarkRead marks one of the owner's mails read.
func (s *MessageService) MarkRead(ctx context.Context, id string) error {
	return s.messages.MarkRead(ctx, participant.OwnerID, id)
}

// MarkChatRead marks read what with chatted to the owner.
func (s *MessageService) MarkChatRead(ctx context.Context, with string) error {
	return s.messages.MarkChatRead(ctx, participant.OwnerID, with)
}

// HeldMessages answers the messages waiting for the owner.
func (s *MessageService) HeldMessages(ctx context.Context) ([]message.Message, error) {
	held, err := s.messages.Held(ctx)
	if err != nil {
		return nil, err
	}
	return uncarded(ctx, s, cardask.RefHeldMessage, held, func(m message.Message) string { return m.ID })
}

// ApproveMessage sends the held message, once or granting it for good.
func (s *MessageService) ApproveMessage(ctx context.Context, id string, forGood bool) error {
	return s.messages.Approve(ctx, id, forGood)
}

// RefuseMessage refuses the held message.
func (s *MessageService) RefuseMessage(ctx context.Context, id string) error {
	return s.messages.Refuse(ctx, id)
}

// HeldTasks answers what bots give or ask others in tasks that waits
// for the owner, the oldest first.
func (s *MessageService) HeldTasks(ctx context.Context) ([]bottool.HeldTask, error) {
	if s.held == nil {
		return []bottool.HeldTask{}, nil
	}
	held, err := s.held.List(ctx)
	if page.IsLocked(err) {
		// Held in the locked personal Cowork, which says so itself.
		return []bottool.HeldTask{}, nil
	}
	if err != nil {
		return nil, err
	}
	out, err := uncarded(ctx, s, cardask.RefHeldTask, held, func(t bottool.HeldTask) string { return t.ID })
	for i, t := range out {
		out[i].LinkTitles = s.held.LinkTitles(ctx, t)
	}
	return out, err
}

// ApproveTask does the held task as its bot wrote it, once, and where
// forGood lets the bot's tasks and mail to its scope go from now on.
// One that can no longer be done is dropped, and the error says why. One
// that may have been done or not is never done again, and waits as
// unknown for RefuseTask.
func (s *MessageService) ApproveTask(ctx context.Context, id string, forGood bool) error {
	if s.held == nil {
		return bottool.ErrNotHeld
	}
	return s.held.Approve(ctx, id, forGood)
}

// RefuseTask drops the held task, which nobody is given, or one that is
// unknown.
func (s *MessageService) RefuseTask(ctx context.Context, id string) error {
	if s.held == nil {
		return bottool.ErrNotHeld
	}
	return s.held.Refuse(ctx, id)
}

// HeldComments answers the comments of bots that wait for the owner,
// the oldest first: each mentions someone who has not written in its
// conversation.
func (s *MessageService) HeldComments(ctx context.Context) ([]bottool.HeldComment, error) {
	if s.held == nil {
		return []bottool.HeldComment{}, nil
	}
	held, err := s.held.Comments(ctx)
	if page.IsLocked(err) {
		// Held in the locked personal Cowork, which says so itself.
		return []bottool.HeldComment{}, nil
	}
	if err != nil {
		return nil, err
	}
	return uncarded(ctx, s, cardask.RefHeldComment, held, func(c bottool.HeldComment) string { return c.ID })
}

// ApproveComment makes the held comment as its bot wrote it, once, and
// ends as ApproveTask does.
func (s *MessageService) ApproveComment(ctx context.Context, id string, forGood bool) error {
	if s.held == nil {
		return bottool.ErrCommentNotHeld
	}
	return s.held.ApproveComment(ctx, id, forGood)
}

// RefuseComment drops the held comment, which is not made, or one that
// is unknown.
func (s *MessageService) RefuseComment(ctx context.Context, id string) error {
	if s.held == nil {
		return bottool.ErrCommentNotHeld
	}
	return s.held.RefuseComment(ctx, id)
}

// GrantRequests answers the grant requests waiting for the owner.
func (s *MessageService) GrantRequests(ctx context.Context) ([]message.Request, error) {
	open, err := s.messages.Requests(ctx)
	if err != nil {
		return nil, err
	}
	return uncarded(ctx, s, cardask.RefGrant, open, func(r message.Request) string { return r.ID })
}

// ApproveGrantRequest grants what the request asks for.
func (s *MessageService) ApproveGrantRequest(ctx context.Context, id string) error {
	grant := func(ctx context.Context) error { return s.messages.Grant(ctx, id) }
	if s.granting == nil {
		return grant(ctx)
	}
	open, err := s.messages.Requests(ctx)
	if err != nil {
		return err
	}
	for _, r := range open {
		if r.ID == id && r.Action == permission.ActionSecretUse {
			return s.granting(ctx, r.Resource, grant)
		}
	}
	return grant(ctx)
}

// RefuseGrantRequest closes the request without a grant.
func (s *MessageService) RefuseGrantRequest(ctx context.Context, id string) error {
	return s.messages.Decline(ctx, id)
}

// OwnerAsks answers the applications bots asked the owner to send that
// wait for an answer, the oldest first.
func (s *MessageService) OwnerAsks(ctx context.Context) ([]message.Ask, error) {
	return s.messages.Asks(ctx)
}

// AnswerOwnerAsk answers the ask with one of its choices.
func (s *MessageService) AnswerOwnerAsk(ctx context.Context, id string, choice message.Choice) (message.Ask, error) {
	return s.messages.AnswerAsk(ctx, id, choice)
}

// deliverEvery is how often the tasks are moved on, and deliverWait how
// long one pass may take.
const (
	deliverEvery = 2 * time.Second
	deliverWait  = 30 * time.Second
)

// Courier carries the hub's tasks to the bots and their replies back.
type Courier struct {
	messages message.Service
	sleep    place.Sleep
}

// NewCourier returns the Courier of messages, which paces itself by
// sleep.
func NewCourier(messages message.Service, sleep place.Sleep) *Courier {
	return &Courier{messages: messages, sleep: sleep}
}

// Run delivers at once, so what ended while the app was closed arrives,
// and again until ctx ends.
func (c *Courier) Run(ctx context.Context, failed func(error)) {
	for ctx.Err() == nil {
		passCtx, cancel := context.WithTimeout(ctx, deliverWait)
		_, err := c.messages.Deliver(passCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		if c.sleep(ctx, deliverEvery) != nil {
			return
		}
	}
}

// open refuses a read of what bot's chat holds where its conversation
// was not opened and what is opened is watched.
func (s *MessageService) open(bot string) error {
	if s.opens.Access == nil {
		return nil
	}
	if _, open := s.chatsOpened.Load(bot); !open {
		return ErrChatNotOpened
	}
	return nil
}
