package message

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// The most of a topic thread's earlier messages a task's input carries,
// and the most runes it keeps of each. The hand-off holds what these
// leave out.
const (
	historyMessages = 20
	historyRunes    = 500
)

// CreateThread implements Service.
func (s *service) CreateThread(ctx context.Context, bot, title string) (Thread, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return Thread{}, err
	}
	if err := s.requireBot(ctx, bot); err != nil {
		return Thread{}, err
	}
	t := Thread{ID: rand.Text(), Bot: bot, Title: title, CreatedAt: s.now().UTC()}
	return t, s.repository.AddThread(ctx, t)
}

// Threads implements Service.
func (s *service) Threads(ctx context.Context, bot string) ([]Thread, error) {
	if err := s.requireBot(ctx, bot); err != nil {
		return nil, err
	}
	all, err := s.repository.Threads(ctx, bot)
	if err != nil {
		return nil, err
	}
	open := []Thread{{ID: DefaultThread, Bot: bot}}
	for _, t := range all {
		if !t.Closed {
			open = append(open, t)
		}
	}
	return open, nil
}

// RenameThread implements Service.
func (s *service) RenameThread(ctx context.Context, id, title string) error {
	title, err := cleanTitle(title)
	if err != nil {
		return err
	}
	if id == DefaultThread {
		return ErrDefaultThread
	}
	return s.repository.RenameThread(ctx, id, title)
}

// CloseThread implements Service.
func (s *service) CloseThread(ctx context.Context, id string) error {
	if id == DefaultThread {
		return ErrDefaultThread
	}
	return s.repository.CloseThread(ctx, id)
}

// cleanTitle is title without the space around it, if it is 1 to
// ThreadTitleMax runes.
func cleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if n := utf8.RuneCountInString(title); n == 0 || n > ThreadTitleMax {
		return "", ErrThreadTitle
	}
	return title, nil
}

func (s *service) requireBot(ctx context.Context, bot string) error {
	p, err := s.participants.Resolve(ctx, bot)
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("find the bot %q", bot))
	}
	if p.ID != bot || p.Kind != participant.KindBot {
		return errorx.Wrap(ErrThread, fmt.Sprintf("%q is no bot", bot))
	}
	return nil
}

// settleThread gives m the thread it is in. Only a chat between the
// owner and a bot is in a topic thread, and that thread is the bot's
// own and open. requested is the draft's thread, and running the task a
// bot sends from, none for the owner.
func (s *service) settleThread(
	ctx context.Context, m *Message, sender, recipient participant.Participant, requested string, running *Task,
) error {
	m.Thread = DefaultThread
	if requested == "" && running != nil && m.Kind == KindChat && recipient.ID == participant.OwnerID {
		requested = running.Message.Thread
	}
	if requested == "" || requested == DefaultThread {
		return nil
	}
	bot, ok := botOf(sender, recipient)
	if !ok || m.Kind != KindChat || m.Group != "" {
		return errorx.Wrap(ErrThread, fmt.Sprintf("%q is no conversation of this message", requested))
	}
	t, err := s.repository.Thread(ctx, requested)
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("find the conversation %q", requested))
	}
	if t.Bot != bot {
		return errorx.Wrap(ErrThread, fmt.Sprintf("%q is not %q's", requested, bot))
	}
	if t.Closed {
		return errorx.Wrap(ErrThreadClosed, fmt.Sprintf("send to %q", requested))
	}
	m.Thread = t.ID
	return nil
}

// botOf is the bot of a chat between the owner and one.
func botOf(a, b participant.Participant) (string, bool) {
	switch {
	case a.ID == participant.OwnerID && b.Kind == participant.KindBot:
		return b.ID, true
	case b.ID == participant.OwnerID && a.Kind == participant.KindBot:
		return a.ID, true
	}
	return "", false
}

// threadHeader opens a topic thread's task input: which conversation it
// is, where its hand-off is, and what was said in it before. earlier is
// each of those, oldest first.
func threadHeader(t Thread, earlier []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Conversation: %q (id %s)\n", t.Title, t.ID)
	fmt.Fprintf(&b, "Hand-off of this conversation: /workspace/handoff/%s--%s.md\n", participant.OwnerID, t.ID)
	b.WriteString("Answer it with chat, naming this id as the conversation. " +
		"Only this conversation's messages are below; the other conversations are not.\n")
	if len(earlier) > 0 {
		b.WriteString("Earlier in this conversation:\n")
		for _, line := range earlier {
			b.WriteString("- " + line + "\n")
		}
	}
	b.WriteString("\n")
	return b.String()
}

// taskInput is the input the bot is given for task: the message, and
// for a topic thread the thread's own earlier messages as far as the
// daemon takes them, newest kept first.
func (s *service) taskInput(ctx context.Context, task Task, unread int) (string, error) {
	m := task.Message
	text := input(m.Sender, m.Body, unread)
	if m.Thread == "" || m.Thread == DefaultThread {
		return text, nil
	}
	t, err := s.repository.Thread(ctx, m.Thread)
	if err != nil {
		return "", err
	}
	entries, err := s.repository.Conversation(ctx, participant.OwnerID, task.Bot, t.ID)
	if err != nil {
		return "", err
	}
	var earlier []string
	for _, e := range entries {
		if e.ID == m.ID {
			break
		}
		who := participant.OwnerID
		if e.Sender == task.Bot {
			who = "you"
		}
		earlier = append(earlier, who+": "+clip(e.Body))
	}
	if len(earlier) > historyMessages {
		earlier = earlier[len(earlier)-historyMessages:]
	}
	for {
		content := threadHeader(t, earlier) + text
		if len(earlier) == 0 || s.bots.Fits(content) {
			return content, nil
		}
		earlier = earlier[1:]
	}
}

// clip is the start of text, one line.
func clip(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= historyRunes {
		return text
	}
	return string([]rune(text)[:historyRunes]) + "…"
}

// headerRoom is the longest a topic thread's header is without its
// earlier messages, which Fits keeps room for.
func headerRoom() string {
	return threadHeader(Thread{
		ID: strings.Repeat("a", len(rand.Text())), Title: strings.Repeat("\x00", ThreadTitleMax),
	}, nil)
}
