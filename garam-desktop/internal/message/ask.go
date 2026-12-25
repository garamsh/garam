package message

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Choice is one way the owner may answer a bot's ask that they send an
// application. The set is closed: each is something the core does.
type Choice string

// The choices of an ask.
const (
	// ChoiceRegister sends the application the ask carries to its
	// organization (ADR-0335).
	ChoiceRegister Choice = "register"
	// ChoiceLeave closes the ask and does nothing.
	ChoiceLeave Choice = "leave"
)

// choices are what every ask offers, in the order the screen shows
// them.
var choices = []Choice{ChoiceRegister, ChoiceLeave}

// Offer is an application to register one of the owner's bots with an
// organization, which a bot asked the owner to send. SOUL is the text
// the organization would read, shown to the owner before it is sent.
type Offer struct {
	Organization string `json:"organization"`
	// Bot is the owner's bot the application is for, and Name what the
	// organization would list it by.
	Bot  string `json:"bot"`
	Name string `json:"name"`
	SOUL string `json:"soul"`
}

// Registrar sends an application the owner confirmed.
// registeredbot's offer through the app is it.
type Registrar interface {
	Register(ctx context.Context, o Offer) error
}

// AskState says whether the owner answered an ask.
type AskState string

// The states of an ask.
const (
	AskOpen     AskState = "open"
	AskAnswered AskState = "answered"
)

// MaxQuestionRunes is the longest question an ask holds.
const MaxQuestionRunes = 1000

// Ask is a bot's ask that the owner send an application. What else a
// bot asks its owner it asks in a task (ADR-0377).
type Ask struct {
	ID       string   `json:"id"`
	Bot      string   `json:"bot"`
	Question string   `json:"question"`
	Choices  []Choice `json:"choices"`
	State    AskState `json:"state"`
	// Offer is the application a register choice sends.
	Offer *Offer `json:"offer"`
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
	// ErrChoice is a choice the ask does not offer.
	ErrChoice = errorx.NewWithCode(errorx.KindInvalidArgument, "message.ask_choice",
		"the ask does not offer that choice", nil)
	// ErrOffer is an application with no organization, bot, name or
	// SOUL.
	ErrOffer = errorx.NewWithCode(errorx.KindInvalidArgument, "message.ask_offer",
		"an application names the organization, the bot, its name there and its SOUL", nil)
	// errNoRegistrar is a register choice where nothing sends one.
	errNoRegistrar = errorx.New(errorx.KindUnavailable, "this PC cannot send an application now")
)

// AskToRegister implements Service.
func (s *service) AskToRegister(ctx context.Context, bot string, o Offer) (Ask, error) {
	o.Organization, o.Bot, o.Name = strings.TrimSpace(o.Organization), strings.TrimSpace(o.Bot), strings.TrimSpace(o.Name)
	if o.Organization == "" || o.Bot == "" || o.Name == "" || strings.TrimSpace(o.SOUL) == "" {
		return Ask{}, ErrOffer
	}
	question := fmt.Sprintf("Apply to %s for a seat named %s, prepared from %s? The organization reads these instructions, and nothing else of the bot.",
		o.Organization, o.Name, o.Bot)
	if n := len([]rune(question)); n > MaxQuestionRunes {
		return Ask{}, ErrQuestion
	}
	a := Ask{
		ID: rand.Text(), Bot: bot, Question: question, Offer: &o, State: AskOpen,
		Choices: slices.Clone(choices), AskedAt: s.now().UTC().Truncate(time.Millisecond),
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
	// One answer at a time, so an application is sent once.
	s.answering.Lock()
	defer s.answering.Unlock()

	a, err := s.repository.OpenAsk(ctx, id)
	if err != nil {
		return Ask{}, err
	}
	if !slices.Contains(a.Choices, choice) {
		return Ask{}, ErrChoice
	}
	// The ask is closed before the application is sent, so one that was
	// sent is never sent twice; a send that fails opens it again.
	a.State, a.Choice, a.AnsweredAt = AskAnswered, choice, s.now().UTC()
	closed, err := s.repository.AnswerAsk(ctx, a)
	if err != nil {
		return a, err
	}
	if !closed {
		return a, ErrUnknown
	}
	if choice != ChoiceRegister {
		return a, nil
	}
	if err := s.register(ctx, a); err != nil {
		if reopened, rerr := s.repository.ReopenAsk(ctx, a.ID); rerr != nil || !reopened {
			slog.WarnContext(ctx, "the ask was not opened again", "ask", a.ID, "error", rerr)
		}
		return Ask{}, err
	}
	return a, nil
}

// register sends the application a carries, which the owner just
// confirmed with the SOUL in view.
func (s *service) register(ctx context.Context, a Ask) error {
	if a.Offer == nil {
		return ErrChoice
	}
	if s.registrar == nil {
		return errNoRegistrar
	}
	if err := s.registrar.Register(ctx, *a.Offer); err != nil {
		return errorx.Wrap(err, "send the application")
	}
	return nil
}
