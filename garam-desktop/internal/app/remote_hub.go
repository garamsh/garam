package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// errIsolationUnknown is a daemon that does not say how it runs the
// bots, so that none of them is told of (ADR-0457 decision 18).
var errIsolationUnknown = errorx.New(errorx.KindUnavailable, "the bots' daemon does not say how it runs them")

// chatRecord is what of the owner's chats a device is given beside what
// message.Service answers. The hub's message repository is it.
type chatRecord interface {
	ChatChanges(ctx context.Context, a, b string, after int64, limit int) (message.ChangePage, error)
	ChatEntries(ctx context.Context, a, b string, ids []string) ([]message.PlacedEntry, error)
	ChatAsked(ctx context.Context, a, b string, ids []string) ([]message.PlacedEntry, error)
	ReadChatThrough(ctx context.Context, recipient, sender string, place int64) error
	UnreadIn(ctx context.Context, recipient, sender string) ([]string, error)
	LastPlace(ctx context.Context) (int64, error)
	Chains(ctx context.Context, messages []string) ([]string, error)
	LastChange(ctx context.Context) (int64, error)
}

// daemonStatus is what the bots' daemon says of itself. place.Client is
// it.
type daemonStatus interface {
	Daemon(ctx context.Context) (place.DaemonStatus, error)
}

// RemoteHub is the owner's chats as their other devices are served them.
type RemoteHub struct {
	participants participant.Service
	registered   registeredbot.Service
	daemon       daemonStatus
	messages     message.Service
	record       chatRecord
	// waits is what waits for the owner, set by WithWaiting.
	waits waitingReads
	// workers stops the workers of a bot's chat, set by WithWorkers.
	workers func(ctx context.Context, bot, chat string) error
	// noBots says that this PC holds no bot now, set by WithoutBots.
	noBots func() bool
}

// WithWorkers has a stop from another device stop the chat's workers too,
// by stop.
func (h *RemoteHub) WithWorkers(stop func(ctx context.Context, bot, chat string) error) *RemoteHub {
	h.workers = stop
	return h
}

// WithoutBots has h tell of no bot, and ask the daemon nothing, while
// none says that this PC holds none.
func (h *RemoteHub) WithoutBots(none func() bool) *RemoteHub {
	h.noBots = none
	return h
}

var _ remote.Hub = (*RemoteHub)(nil)

// NewRemoteHub returns the RemoteHub over the hub's parts.
func NewRemoteHub(
	participants participant.Service, registered registeredbot.Service, daemon daemonStatus,
	messages message.Service, record chatRecord,
) *RemoteHub {
	return &RemoteHub{participants: participants, registered: registered, daemon: daemon, messages: messages, record: record}
}

// Shown implements remote.Hub. It is the one place that decides which
// bots leave this PC: those the daemon runs isolated, as it says now of
// each, and that no organization has (ADR-0457 decisions 17 and 18).
func (h *RemoteHub) Shown(ctx context.Context) (remote.Shown, error) {
	// Before all else: what is said from here on is looked at the next
	// time.
	lastPlace, err := h.record.LastPlace(ctx)
	if err != nil {
		return remote.Shown{}, err
	}
	all, err := h.participants.List(ctx)
	if err != nil {
		return remote.Shown{}, err
	}
	registrations, err := h.registered.List(ctx)
	if err != nil {
		return remote.Shown{}, err
	}
	// A PC that holds no bot has no daemon to answer, and none of the
	// bots it keeps the chats of is one to talk with.
	none := h.noBots != nil && h.noBots()
	var daemon place.DaemonStatus
	if !none {
		ctx, cancel := context.WithTimeout(ctx, listWait)
		defer cancel()
		if daemon, err = h.daemon.Daemon(ctx); err != nil {
			return remote.Shown{}, err
		}
	}
	shown := remote.Shown{Place: lastPlace, Run: daemon.Run}
	for _, one := range all {
		if one.Kind != participant.KindBot {
			continue
		}
		shown.All = append(shown.All, one.ID)
		if shown.Names == nil {
			shown.Names = map[string]string{}
		}
		shown.Names[one.ID] = one.Name
		if none {
			continue
		}
		gaps := place.IsolationOf(place.WorkspaceKind(one.WorkspaceKind), daemon, one.ID).Gaps
		if slices.Contains(gaps, place.GapUnknown) {
			return remote.Shown{}, errIsolationUnknown
		}
		if daemon.Unsandboxed(one.ID) || slices.ContainsFunc(registrations, func(r registeredbot.Registration) bool {
			return r.Bot == one.ID && r.State != registeredbot.StateEnded
		}) {
			continue
		}
		// One that an organization has is not told of, so each that is
		// is in the owner's own space.
		bot := remote.Bot{ID: one.ID, Name: one.Name, Look: one.Look, State: "online", Space: &format.Space{Kind: format.SpacePersonal}}
		bot.Run, bot.Since = runOf(one.ID, daemon, registrations)
		inHand, err := h.messages.AllInHandOf(ctx, one.ID)
		if err != nil {
			return remote.Shown{}, err
		}
		for _, m := range inHand {
			// Other work is none of the owner's chat, and may be of a bot that
			// no device knows of.
			if m.Kind == message.KindChat && m.Sender == participant.OwnerID {
				bot.Works = append(bot.Works, remote.ChatMessage{Chat: cmp.Or(m.Chat, one.ID), Message: m.ID})
			}
		}
		shown.Bots = append(shown.Bots, bot)
		chats, err := h.messages.Chats(ctx, one.ID)
		if err != nil {
			return remote.Shown{}, err
		}
		// The first chat has the bot's ID, and is one before anything is
		// said in it.
		shown.Chats = append(shown.Chats, remote.ChatRef{ID: one.ID, Bot: one.ID})
		for _, chat := range chats {
			if !chat.First {
				shown.Chats = append(shown.Chats, remote.ChatRef{ID: chat.ID, Bot: one.ID})
			}
		}
	}
	return shown, nil
}

// runOf names what has had bot shown without a break, and since when: a
// run of the daemon, and the seats at organizations the bot has left.
func runOf(bot string, daemon place.DaemonStatus, registrations []registeredbot.Registration) (run string, since time.Time) {
	if daemon.Run == "" {
		return "", time.Time{}
	}
	run = daemon.Run
	if !daemon.Since.IsZero() {
		// The daemon tells it in whole seconds.
		since = daemon.Since.Add(time.Second)
	}
	var left []string
	for _, r := range registrations {
		if r.Bot != bot {
			continue
		}
		left = append(left, r.ID)
		if r.EndedAt.IsZero() {
			since = time.Time{}
		} else if !since.IsZero() && r.EndedAt.After(since) {
			since = r.EndedAt
		}
	}
	slices.Sort(left)
	return strings.Join(append([]string{run}, left...), " "), since
}

// Conversations implements remote.Hub.
func (h *RemoteHub) Conversations(ctx context.Context) ([]remote.Conversation, error) {
	all, err := h.messages.Conversations(ctx, participant.OwnerID)
	if err != nil {
		return nil, err
	}
	chats := make([]remote.Conversation, len(all))
	for i, one := range all {
		chat := cmp.Or(one.Chat, one.With)
		chats[i] = remote.Conversation{Chat: chat, Bot: one.With, Name: one.Given, NamedAt: one.NamedAt, Archived: one.Archived}
		if one.Unread == 0 {
			continue
		}
		if chats[i].Unread, err = h.record.UnreadIn(ctx, participant.OwnerID, chat); err != nil {
			return nil, err
		}
	}
	return chats, nil
}

func messageOf(m message.Message) remote.Message {
	return remote.Message{
		ID: m.ID, FromOwner: m.Sender == participant.OwnerID, At: m.SentAt, Text: m.Body,
		RepliesTo: m.RepliedTo, Files: len(m.Files),
	}
}

// Changes implements remote.Hub.
func (h *RemoteHub) Changes(ctx context.Context, chat string, after int64, limit int) (changes []remote.MessageChange, through int64, more bool, err error) {
	page, err := h.record.ChatChanges(ctx, participant.OwnerID, chat, after, limit)
	if err != nil {
		return nil, 0, false, err
	}
	// A work that ended changes its message too: a device is given how it
	// ended with the message, also where it was away. So does a card, for
	// the message it is shown under.
	// A card is under no message while its turn is in hand, and the
	// answer that it then goes under was read by then.
	under, answered, err := h.cardsUnder(ctx, chat, page.Changes)
	if err != nil {
		return nil, 0, false, err
	}
	var ended []string
	for _, one := range page.Changes {
		if endedWork(one) {
			ended = append(ended, one.ID)
			if at := answered[one.ID]; at != "" {
				ended = append(ended, at)
			}
		}
		if at := under[one.ID]; one.Kind == message.ChangeCard && at != "" {
			ended = append(ended, at)
		}
	}
	placed := map[string]message.PlacedEntry{}
	if len(ended) > 0 {
		entries, err := h.record.ChatEntries(ctx, participant.OwnerID, chat, ended)
		if err != nil {
			return nil, 0, false, err
		}
		for _, one := range entries {
			placed[one.ID] = one
		}
	}
	through = after
	for _, one := range page.Changes {
		through = one.Number
		change := remote.MessageChange{Number: one.Number, Message: one.ID, Gone: one.Gone}
		switch entry, over := placed[one.ID]; {
		case one.Kind == message.ChangeMessage:
			if one.Message != nil {
				change.Place, change.At = one.Message.Place, one.Message.SentAt
			}
		case one.Kind == message.ChangeWork && over:
			change.Place, change.At = entry.Place, entry.SentAt
		case one.Kind == message.ChangeCard && placed[under[one.ID]].ID != "":
			entry = placed[under[one.ID]]
			change = remote.MessageChange{Number: one.Number, Message: entry.ID, Place: entry.Place, At: entry.SentAt}
		default:
			continue
		}
		// Before the turn's own, so that one that stands later is asked
		// for again.
		if entry, ok := placed[answered[one.ID]]; ok && one.Kind == message.ChangeWork {
			changes = append(changes, remote.MessageChange{Number: one.Number, Message: entry.ID, Place: entry.Place, At: entry.SentAt})
		}
		changes = append(changes, change)
	}
	return changes, through, page.More, nil
}

// Messages implements remote.Hub.
func (h *RemoteHub) Messages(ctx context.Context, chat string, ids []string) ([]remote.Message, error) {
	all, err := h.record.ChatEntries(ctx, participant.OwnerID, chat, ids)
	if err != nil {
		return nil, err
	}
	messages := make([]remote.Message, len(all))
	for i, one := range all {
		m := messageOf(one.Message)
		m.Place, m.Read = one.Place, one.Read
		switch {
		case !m.FromOwner || one.Task == "":
		case one.Task == message.TaskPending:
			m.State = "waiting"
		default:
			m.State = "begun"
		}
		messages[i] = m
	}
	return messages, nil
}

// Write implements remote.Hub. The words are the owner's own, as those
// written in the app: nothing has them start by itself.
func (h *RemoteHub) Write(ctx context.Context, words remote.Words) error {
	// A draft that names no chat goes to the bot's first one.
	if words.Chat == "" {
		return remote.ErrNoBot
	}
	_, err := h.messages.Turn(ctx, words.Message)
	if !errors.Is(err, message.ErrUnknown) {
		// Nil where an earlier run put them there and did not live to say
		// so.
		return err
	}
	_, err = h.messages.Send(ctx, message.Draft{
		ID: words.Message, Kind: message.KindChat, Sender: participant.OwnerID, Own: true,
		Recipient: words.Bot, Chat: words.Chat, Body: words.Text, RepliedTo: words.RepliesTo, Marks: message.MarkAway,
	})
	// A chat that was deleted since, or is another bot's.
	if errors.Is(err, message.ErrUnknownChat) {
		return remote.ErrNoBot
	}
	return err
}

// MarkRead implements remote.Hub.
func (h *RemoteHub) MarkRead(ctx context.Context, chat string, place int64) error {
	return h.record.ReadChatThrough(ctx, participant.OwnerID, chat, place)
}

// Chains implements remote.Hub.
func (h *RemoteHub) Chains(ctx context.Context, messages []string) ([]string, error) {
	return h.record.Chains(ctx, messages)
}

// Works implements remote.Hub.
func (h *RemoteHub) Works(ctx context.Context) ([]remote.Work, error) {
	all, err := h.messages.Works(ctx)
	return worksOf(all), err
}

// WorksOf implements remote.Hub.
func (h *RemoteHub) WorksOf(ctx context.Context, messages []string) ([]remote.Work, error) {
	all, err := h.messages.WorksOf(ctx, messages)
	return worksOf(all), err
}

func worksOf(all []message.Work) []remote.Work {
	works := make([]remote.Work, len(all))
	for i, one := range all {
		works[i] = remote.Work{
			Message: one.Message, Chat: cmp.Or(one.Chat, one.Bot), Bot: one.Bot, Name: one.Name, Done: one.Done, Total: one.Total,
			State: string(one.State), StartedAt: timeOf(one.StartedAt), EndedAt: timeOf(one.EndedAt), Steps: one.Steps,
		}
	}
	return works
}

func timeOf(at *time.Time) time.Time {
	if at == nil {
		return time.Time{}
	}
	return *at
}

// Steps implements remote.Hub. A step says what this PC's own screen says
// of it.
func (h *RemoteHub) Steps(ctx context.Context, id string) ([]remote.WorkStep, error) {
	all, err := h.messages.WorkSteps(ctx, id)
	if err != nil {
		return nil, err
	}
	steps := make([]remote.WorkStep, len(all))
	for i, one := range all {
		steps[i] = remote.WorkStep{
			ID: one.ID, Parent: one.Parent, Name: one.Name, Tool: one.Tool, Kind: one.Kind,
			Title: cmp.Or(one.Label, one.Title), Command: cmp.Or(one.Command, one.Subject),
			State: one.State, Output: one.Output, ExitCode: one.ExitCode,
			StartedAt: one.StartedAt, EndedAt: timeOf(one.EndedAt),
		}
		if one.OutputCut != nil {
			steps[i].OutputBytes = one.OutputCut.Bytes
		}
	}
	return steps, nil
}

// Stop implements remote.Hub. A stop from another device stops the
// chat's workers too (ADR-0505 decision 12), whether or not the lead's
// turn can still be stopped.
func (h *RemoteHub) Stop(ctx context.Context, id string) (err error) {
	if h.workers != nil {
		bot, chat, botErr := h.messages.TaskBot(ctx, id)
		if botErr != nil {
			return botErr
		}
		workersErr := h.workers(ctx, bot, chat)
		defer func() {
			if workersErr != nil {
				err = errors.Join(workersErr, err)
			}
		}()
	}
	switch err := h.messages.StopWork(ctx, id); {
	case errors.Is(err, message.ErrEnded):
		return remote.ErrWorkEnded
	case errors.Is(err, message.ErrStopRefused), errors.Is(err, message.ErrNoStop):
		return remote.ErrStopHere
	default:
		return err
	}
}

// LastChange implements remote.Hub.
func (h *RemoteHub) LastChange(ctx context.Context) (int64, error) {
	return h.record.LastChange(ctx)
}

// KeptHere says of a bot whether the owner's other devices may not know of
// it now, by the rule of RemoteHub.Shown: nothing that began on one of
// them reaches it (ADR-0457 decision 22). It is an error where that cannot
// be told. standing is what the bot is to an organization, and daemon nil
// on a PC that has none.
func KeptHere(
	standing func(ctx context.Context, bot string) (permission.Standing, string, error), daemon daemonStatus,
) func(ctx context.Context, bot string) (bool, error) {
	return func(ctx context.Context, bot string) (bool, error) {
		now, _, err := standing(ctx, bot)
		if err != nil {
			return false, err
		}
		if now != permission.StandingNone && now != permission.StandingLeft {
			return true, nil
		}
		if daemon == nil {
			return false, errIsolationUnknown
		}
		ctx, cancel := context.WithTimeout(ctx, listWait)
		defer cancel()
		says, err := daemon.Daemon(ctx)
		if err != nil {
			return false, err
		}
		if !says.DeveloperModeKnown {
			return false, errIsolationUnknown
		}
		return says.Unsandboxed(bot), nil
	}
}
