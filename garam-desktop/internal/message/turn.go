package message

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// The most of a chat a bot is given again where its engine cannot go on
// with the conversation: how many messages, the bytes of all of them and
// the bytes of one.
const (
	maxEarlier        = 40
	maxEarlierBytes   = 32 << 10
	maxEarlierMessage = 8 << 10
)

// What stands before the messages of a chat a bot is given again.
const (
	earlierNote = "You and the owner spoke before in this chat, and your engine does not hold it. " +
		"These are the latest messages, from the chat's own record, oldest first."
	earlierCut = "Older or longer ones are cut."
)

// turnOfChat reports whether m is a turn of the one conversation the
// owner's chat with a bot is: what they wrote there themselves, and a
// wake, which is garam's line there (ADR-0450 decision 28). A mail, a
// task, an automation's firing, a request from outside and what the hub
// sends in the owner's name are each a conversation of their own, so that
// nothing from outside comes into the person's.
func (m Message) turnOfChat() bool {
	return m.Kind == KindChat && m.Sender == participant.OwnerID && (m.Own || m.Wake) && m.Automation == "" && m.Outside == ""
}

// converse has given continue the conversation of the chat the task is a
// turn of, with what was said in it before for a bot whose engine cannot.
// A bot at a daemon that continues none is given the message alone, as
// every other task is.
func (s *service) converse(ctx context.Context, task Task, given *Given) error {
	apart := task.Message.givenApart()
	if !apart && !task.Message.turnOfChat() {
		return nil
	}
	continues, err := s.bots.Converses(ctx)
	if err != nil || !continues {
		return err
	}
	if apart {
		return s.converseGiven(ctx, task, given)
	}
	name, err := s.repository.ChatConversation(ctx, task.Message.Chat, rand.Text())
	if err != nil {
		return err
	}
	said, err := s.turnsHere(ctx, task)
	if err != nil {
		return err
	}
	now := "What the owner says now"
	if task.Message.Woke != nil {
		now = "What garam says now"
	}
	earlier, cut := earlier(said, now)
	// Kept before the message is given: its task may begin at once.
	if err := s.repository.TurnOf(ctx, task.Message.ID, name, cut); err != nil {
		return err
	}
	given.Conversation, given.Earlier = name, earlier
	return nil
}

// turnsHere are the turns before task that its bot is given, the latest
// first: one more than is given where there are more, which says so.
func (s *service) turnsHere(ctx context.Context, task Task) ([]Message, error) {
	for limit := maxEarlier + 1; ; limit *= 2 {
		said, err := s.repository.Turns(ctx, task.Bot, task.Message.ID, limit)
		if err != nil {
			return nil, err
		}
		all := len(said) < limit
		here, err := s.hereOf(ctx, task.Bot, said)
		if err != nil || all || len(here) > maxEarlier {
			return here, err
		}
	}
}

// hereOf is said without what began away from this PC, where bot is
// kept here: it is given none of that again either.
func (s *service) hereOf(ctx context.Context, bot string, said []Message) ([]Message, error) {
	away := func(m Message) bool { return m.Marks.Away() }
	if s.keptHere == nil || !slices.ContainsFunc(said, away) {
		return said, nil
	}
	kept, err := s.keptHere(ctx, bot)
	if err != nil || !kept {
		return said, err
	}
	return slices.DeleteFunc(said, away), nil
}

// earlier is the messages said, the latest first, as a bot is given them
// again: quoted, so that no line of one reads as the input's own, and
// said to be material. cut says that some of the chat is left out.
func earlier(said []Message, now string) (text string, cut bool) {
	if len(said) == 0 {
		return "", false
	}
	if len(said) > maxEarlier {
		said, cut = said[:maxEarlier], true
	}
	var quoted []string
	size := 0
	for _, m := range said {
		body := plain(m.Body)
		if len(body) > maxEarlierMessage {
			body, cut = head(body, maxEarlierMessage)+"…", true
		}
		who := "You"
		switch {
		case m.Woke != nil:
			who = "garam, not the owner"
		case m.Sender == participant.OwnerID:
			who = "The owner"
		}
		one := who + ":\n" + Quote(body)
		if size += len(one); size > maxEarlierBytes {
			cut = true
			break
		}
		quoted = append(quoted, one)
	}
	slices.Reverse(quoted)
	note := earlierNote
	if cut {
		note += " " + earlierCut
	}
	return note + "\n" + Material + "\n\n" + strings.Join(quoted, "\n\n") + "\n\n---\n\n" + now + ":", cut
}

// head is the first bytes of text, at most size and of whole characters.
func head(text string, size int) string {
	for size > 0 && !utf8.RuneStart(text[size]) {
		size--
	}
	return text[:size]
}
