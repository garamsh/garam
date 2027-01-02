package tasktool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrArguments is a call whose arguments its tool's schema does not admit.
var ErrArguments = errors.New("the arguments do not fit the tool's input schema")

// me is how a call names the bot itself.
const me = "me"

// pageID is the shape of a page's ID, which is no address and no words.
var pageID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// arguments are what the tools take. Each tool's schema says which are its own, and a pointer tells
// one left out from an empty one.
type (
	listArguments struct {
		Done bool `json:"done"`
	}
	readArguments struct {
		ID string `json:"id"`
	}
	giveArguments struct {
		To       string   `json:"to"`
		Title    string   `json:"title"`
		Body     string   `json:"body"`
		Due      string   `json:"due"`
		Links    []string `json:"links"`
		ID       string   `json:"id"`
		Over     *string  `json:"over"`
		Question string   `json:"question"`
		Context  string   `json:"context"`
		Multiple bool     `json:"multiple"`
		Buttons  []Button `json:"buttons"`
	}
	overArguments struct {
		ID   string  `json:"id"`
		Over *string `json:"over"`
	}
	updateArguments struct {
		overArguments
		State string `json:"state"`
		Note  string `json:"note"`
	}
	askArguments struct {
		overArguments
		Question string   `json:"question"`
		Context  string   `json:"context"`
		Multiple bool     `json:"multiple"`
		Buttons  []Button `json:"buttons"`
		To       string   `json:"to"`
	}
	answerArguments struct {
		overArguments
		Question string `json:"question"`
		Button   *int   `json:"button"`
		Words    string `json:"words"`
	}
	commentArguments struct {
		ID   string `json:"id"`
		Body string `json:"body"`
	}
	returnArguments struct {
		overArguments
		Reason string `json:"reason"`
	}
)

// Call answers a call of the tool named name on tasks, as the text the bot reads. An error's text is
// what the bot is told of a call that did nothing.
func Call(ctx context.Context, tasks Tasks, name string, arguments json.RawMessage) (string, error) {
	switch name {
	case ListTasks:
		return list(ctx, tasks, arguments)
	case ReadTask:
		return read(ctx, tasks, arguments)
	}
	t, err := write(ctx, tasks, name, arguments)
	if err != nil {
		return "", Refused(err)
	}
	return Render(t)
}

// Refused is err as the bot that wrote is told it: a task that moved is to be read again.
func Refused(err error) error {
	if errors.Is(err, ErrMoved) {
		return fmt.Errorf("%w you read it, so nothing was done: read it again with %s, and decide by what it says now", ErrMoved, ReadTask)
	}
	return err
}

// Decode reads arguments into into, refusing a member it does not name.
func Decode(arguments json.RawMessage, into any) error {
	raw := bytes.TrimSpace(arguments)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		raw = []byte("{}")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("%w: %w", ErrArguments, err)
	}
	return nil
}

func list(ctx context.Context, tasks Tasks, arguments json.RawMessage) (string, error) {
	var a listArguments
	if err := Decode(arguments, &a); err != nil {
		return "", err
	}
	l, err := tasks.List(ctx, a.Done)
	if err != nil {
		return "", err
	}
	return renderList(l)
}

func read(ctx context.Context, tasks Tasks, arguments json.RawMessage) (string, error) {
	var a readArguments
	if err := Decode(arguments, &a); err != nil {
		return "", err
	}
	if a.ID == "" {
		return "", fmt.Errorf("%w: id is missing", ErrArguments)
	}
	p, err := tasks.Read(ctx, a.ID)
	if err != nil {
		return "", err
	}
	return renderDetail(p)
}

func write(ctx context.Context, tasks Tasks, name string, arguments json.RawMessage) (Task, error) {
	switch name {
	case GiveTask:
		return give(ctx, tasks, arguments)
	case TakeTask, FinishTask:
		var a overArguments
		if err := Decode(arguments, &a); err != nil {
			return Task{}, err
		}
		move := MoveTake
		if name == FinishTask {
			move = MoveFinish
		}
		return a.move(ctx, tasks, MoveDraft{Move: move})
	case UpdateTask:
		var a updateArguments
		if err := Decode(arguments, &a); err != nil {
			return Task{}, err
		}
		if a.State != MoveProgress && a.State != MoveWait {
			return Task{}, fmt.Errorf("%w: state is progress or wait", ErrArguments)
		}
		return a.move(ctx, tasks, MoveDraft{Move: a.State, Note: a.Note})
	case AskAboutTask:
		var a askArguments
		if err := Decode(arguments, &a); err != nil {
			return Task{}, err
		}
		ask, err := NewAsk(a.Question, a.Context, a.Multiple, a.Buttons)
		if err != nil {
			return Task{}, err
		}
		if ask == nil {
			return Task{}, fmt.Errorf("%w: question is missing", ErrArguments)
		}
		return a.move(ctx, tasks, MoveDraft{Move: MoveAsk, To: a.To, Ask: ask})
	case AnswerTask:
		var a answerArguments
		if err := Decode(arguments, &a); err != nil {
			return Task{}, err
		}
		over, err := a.over()
		if err != nil {
			return Task{}, err
		}
		if a.Question == "" || (a.Button == nil) == (a.Words == "") {
			return Task{}, fmt.Errorf("%w: name a question, and answer with a button or with words", ErrArguments)
		}
		return tasks.Answer(ctx, a.ID, a.Question, AnswerDraft{Over: over, Button: a.Button, Words: a.Words})
	case ReturnTask:
		var a returnArguments
		if err := Decode(arguments, &a); err != nil {
			return Task{}, err
		}
		return a.move(ctx, tasks, MoveDraft{Move: MoveReturn, Note: a.Reason})
	case CommentOnTask:
		var a commentArguments
		if err := Decode(arguments, &a); err != nil {
			return Task{}, err
		}
		if a.ID == "" || a.Body == "" {
			return Task{}, fmt.Errorf("%w: a comment names the task's id and has a body", ErrArguments)
		}
		return tasks.Comment(ctx, a.ID, a.Body)
	}
	return Task{}, fmt.Errorf("there is no task tool %q", name)
}

// over answers the move a write names, which it may not leave out.
func (a overArguments) over() (string, error) {
	if a.ID == "" || a.Over == nil {
		return "", fmt.Errorf("%w: a write names the task's id and its over, from %s", ErrArguments, ReadTask)
	}
	return *a.Over, nil
}

func (a overArguments) move(ctx context.Context, tasks Tasks, d MoveDraft) (Task, error) {
	over, err := a.over()
	if err != nil {
		return Task{}, err
	}
	d.Over = over
	return tasks.Move(ctx, a.ID, d)
}

func give(ctx context.Context, tasks Tasks, arguments json.RawMessage) (Task, error) {
	var a giveArguments
	if err := Decode(arguments, &a); err != nil {
		return Task{}, err
	}
	ask, err := NewAsk(a.Question, a.Context, a.Multiple, a.Buttons)
	if err != nil {
		return Task{}, err
	}
	// Refused before anything is kept: what a link holds is shown outside
	// material, and on a card only by its page's title.
	for _, link := range a.Links {
		if !pageID.MatchString(link) {
			return Task{}, fmt.Errorf("%w: a link is a page's id, as find_in_cowork and read_node give it", ErrArguments)
		}
	}
	to := a.To
	if to == "" {
		return Task{}, fmt.Errorf("%w: to is missing", ErrArguments)
	}
	if to == me {
		if to, err = tasks.Self(ctx); err != nil {
			return Task{}, err
		}
	}
	if a.ID == "" {
		if a.Over != nil || a.Title == "" {
			return Task{}, fmt.Errorf("%w: a new task has a title, and one that is there has its id and over", ErrArguments)
		}
		return tasks.Give(ctx, Draft{Title: a.Title, Text: a.Body, Assignee: to, Due: a.Due, Links: a.Links, Ask: ask})
	}
	if a.Title != "" || a.Body != "" || a.Due != "" || len(a.Links) > 0 {
		return Task{}, fmt.Errorf("%w: title, body, due and links are a new task's", ErrArguments)
	}
	return overArguments{ID: a.ID, Over: a.Over}.move(ctx, tasks, MoveDraft{Move: MoveAssign, To: to, Ask: ask})
}

// NewAsk is the question a call sends, nil for none, with the kind default on a button that names
// none. A bot's question has a context, and each of its buttons a note: the person asked decides from
// the card alone.
func NewAsk(text, context string, multiple bool, buttons []Button) (*Ask, error) {
	if text == "" {
		if len(buttons) > 0 || context != "" || multiple {
			return nil, fmt.Errorf("%w: buttons, context and multiple go with a question", ErrArguments)
		}
		return nil, nil
	}
	if err := CheckContext(context); err != nil {
		return nil, err
	}
	ask := &Ask{Text: text, Context: context, Multiple: multiple}
	for _, b := range buttons {
		if err := CheckNote(b.Label, b.Note); err != nil {
			return nil, err
		}
		if b.Kind == "" {
			b.Kind = "default"
		}
		ask.Buttons = append(ask.Buttons, b)
	}
	return ask, nil
}

// CheckContext refuses a bot's question that has no context, in the words the bot is told.
func CheckContext(context string) error {
	if strings.TrimSpace(context) == "" {
		return fmt.Errorf("%w: context is missing, so nobody was asked: give context, one or two plain "+
			"sentences on the situation, so that they can decide from this card alone", ErrArguments)
	}
	return nil
}

// CheckNote refuses a choice of a bot's question that has no note, in the words the bot is told.
func CheckNote(label, note string) error {
	if strings.TrimSpace(note) == "" {
		return fmt.Errorf("%w: the choice %q has no note, so nobody was asked: give every choice a note, one "+
			"line on what choosing it brings about", ErrArguments, label)
	}
	return nil
}
