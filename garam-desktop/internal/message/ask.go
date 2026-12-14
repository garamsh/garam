package message

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Choice is one way the owner may answer a bot's ask. The set is
// closed: each is something the core does, not a label the bot writes.
type Choice string

// The choices of an ask.
const (
	// ChoiceRetry gives the bot the task it asked from again, as the
	// owner's chat of the same text.
	ChoiceRetry Choice = "retry"
	// ChoiceLeave closes the ask and does nothing.
	ChoiceLeave Choice = "leave"
	// ChoiceReply closes the ask and leaves the owner to answer in the
	// chat with the bot, which the screen opens.
	ChoiceReply Choice = "reply"
)

// AskState says whether the owner answered an ask.
type AskState string

// The states of an ask.
const (
	AskOpen     AskState = "open"
	AskAnswered AskState = "answered"
)

// offerable is every choice, in the order the screen shows them.
var offerable = []Choice{ChoiceRetry, ChoiceLeave, ChoiceReply}

// MaxQuestionRunes is the longest question an ask holds.
const MaxQuestionRunes = 1000

// Ask is a choice a bot asks the owner.
type Ask struct {
	ID  string `json:"id"`
	Bot string `json:"bot"`
	// Task is the message of the task the bot asked from, empty for an
	// ask made outside one.
	Task     string   `json:"task"`
	Question string   `json:"question"`
	Choices  []Choice `json:"choices"`
	State    AskState `json:"state"`
	// Choice is the answer, empty while the ask is open.
	Choice     Choice    `json:"choice"`
	AskedAt    time.Time `json:"askedAt"`
	AnsweredAt time.Time `json:"answeredAt"`
}

var (
	// ErrQuestion is a question that is empty or longer than
	// MaxQuestionRunes.
	ErrQuestion = errorx.NewWithCode(errorx.KindInvalidArgument, "message.ask_question",
		fmt.Sprintf("a question is 1 to %d characters", MaxQuestionRunes), nil)
	// ErrChoice is a choice the ask does not offer, or one the core does
	// not know.
	ErrChoice = errorx.NewWithCode(errorx.KindInvalidArgument, "message.ask_choice",
		"the ask does not offer that choice: retry needs a task in hand, and the others are leave and reply", nil)
	// ErrTaskGone is a retry whose task is no longer the one in hand, or
	// was not written by the owner; the ask is left open.
	ErrTaskGone = errorx.NewWithCode(errorx.KindFailedPrecondition, "message.ask_task_gone",
		"the task is no longer in hand, so it cannot be tried again", nil)
)

// AskOwner implements Service.
func (s *service) AskOwner(ctx context.Context, bot, question string, choices []Choice) (Ask, error) {
	question = strings.TrimSpace(question)
	if n := len([]rune(question)); n == 0 || n > MaxQuestionRunes {
		return Ask{}, ErrQuestion
	}
	a := Ask{ID: rand.Text(), Bot: bot, Question: question, State: AskOpen, AskedAt: s.now().UTC().Truncate(time.Millisecond)}
	if len(choices) == 0 {
		choices = []Choice{ChoiceLeave, ChoiceReply}
	}
	task, running, err := s.repository.Running(ctx, bot)
	if err != nil {
		return Ask{}, err
	}
	// Only a task the owner wrote is run again as the owner's chat.
	retryable := running && task.Message.Sender == participant.OwnerID
	if running {
		a.Task = task.Message.ID
	}
	for _, c := range choices {
		if !slices.Contains(offerable, c) || (c == ChoiceRetry && !retryable) {
			return Ask{}, ErrChoice
		}
	}
	// The choices stand in the order of the screen, each once.
	for _, c := range offerable {
		if slices.Contains(choices, c) {
			a.Choices = append(a.Choices, c)
		}
	}
	if err := s.repository.AddAsk(ctx, a); err != nil {
		return Ask{}, err
	}
	return a, nil
}

// Asks implements Service.
func (s *service) Asks(ctx context.Context) ([]Ask, error) {
	return s.repository.Asks(ctx)
}

// AnswerAsk implements Service.
func (s *service) AnswerAsk(ctx context.Context, id string, choice Choice) (Ask, error) {
	// One answer at a time, so a retry is given once.
	s.answering.Lock()
	defer s.answering.Unlock()

	a, err := s.repository.OpenAsk(ctx, id)
	if err != nil {
		return Ask{}, err
	}
	if !slices.Contains(a.Choices, choice) {
		return Ask{}, ErrChoice
	}
	// The ask is closed before the task is given again, so a retry that
	// is sent is never sent twice; a send that fails opens it again.
	a.State, a.Choice, a.AnsweredAt = AskAnswered, choice, s.now().UTC()
	closed, err := s.repository.AnswerAsk(ctx, a)
	if err != nil {
		return a, err
	}
	if !closed {
		return a, ErrUnknown
	}
	if choice == ChoiceRetry {
		if err := s.retry(ctx, a); err != nil {
			if reopened, rerr := s.repository.ReopenAsk(ctx, a.ID); rerr != nil || !reopened {
				slog.WarnContext(ctx, "the ask was not opened again", "ask", a.ID, "error", rerr)
			}
			return Ask{}, err
		}
	}
	return a, nil
}

// retry gives the bot the task of a again as the owner's chat, if that
// task is still the one in hand and the owner wrote it.
func (s *service) retry(ctx context.Context, a Ask) error {
	task, running, err := s.repository.Running(ctx, a.Bot)
	if err != nil {
		return errorx.Wrap(err, "find the task to retry")
	}
	if !running || task.Message.ID != a.Task || task.Message.Sender != participant.OwnerID {
		return ErrTaskGone
	}
	again := Draft{Kind: KindChat, Sender: participant.OwnerID, Recipient: a.Bot, Body: task.Message.Body}
	if _, err = s.Send(ctx, again); err != nil {
		return errorx.Wrap(err, "give the task again")
	}
	return nil
}
