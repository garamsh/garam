package ask

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Messages is what the cards need of the hub's messages.
// message.Service is it.
type Messages interface {
	Deciding(f func() error) error
	Turn(ctx context.Context, id string) (message.Message, error)
	InHandOf(ctx context.Context, bot string) (message.Message, bool, error)
	Following(asked message.Message, body, card, note string, pressed bool) (message.Message, error)
	UseTool(ctx context.Context, bot, tool string) error
	Requests(ctx context.Context) ([]message.Request, error)
	StopAsked(ctx context.Context, id string) (bool, error)
	Fits(body string) bool
}

// Permissions checks a grant that is about to be given.
type Permissions interface {
	Grantable(ctx context.Context, g permission.Grant) (permission.Grant, error)
	// Check asks whether principal may do action now, and files no
	// request.
	Check(ctx context.Context, principal string, action permission.Action, resource string, about permission.About) (permission.Answer, error)
}

// Scope is how far allowing a held send for good reaches.
type Scope string

// The scopes. A send whose scope is neither is not allowed for good.
const (
	ScopeRecipient    Scope = "recipient"
	ScopeOrganization Scope = "organization"
)

// Held is a task or a comment that waits for the owner.
type Held struct {
	// To names whom it is for, empty where one of them has no name that
	// can be read.
	To, Title, Body string
	Scope           Scope
	// Organization names the organization of ScopeOrganization, empty
	// where it cannot be read.
	Organization string
	// Move, Due, Parent, Question and Buttons are a task's: whether it
	// is given or asked about, by when, under which page, and what it
	// asks with which buttons.
	Move, Due, Parent, Question string
	Buttons                     []string
	// Links are the pages a new task links, by their titles, or by the
	// link where a title cannot be read.
	Links []string
	// Thread is what began the conversation a comment replies in, and
	// Quote with Before and After the place of the page it is on.
	Thread, Quote, Before, After string
	// Unshown is set on a reply whose conversation cannot be shown.
	Unshown bool
}

// Decision is what the owner decides of a held send. The zero one
// refuses it.
type Decision struct {
	// Allow sends it, and ForGood lets the bot send as far as its scope
	// reaches from then on.
	Allow, ForGood bool
	// Away is set where it was decided on another of the owner's devices,
	// so that what it starts began there.
	Away bool
}

// Ended is a held task or comment whose approval ended it with
// something short of what was asked: not sent, or sent and not allowed
// for good or not kept as the card's answer.
type Ended struct {
	Sent bool
	Err  error
}

func (e *Ended) Error() string { return e.Err.Error() }

// Unwrap answers the refusal the owner is shown.
func (e *Ended) Unwrap() error { return e.Err }

// Outcome is how a call that was handed over ended. With neither Done
// nor NotSent set it is not known whether it was done.
type Outcome struct {
	Done, NotSent bool
	// Failed is set where the service answered that it failed, so that
	// part of it may be done and Text is the service's words.
	Failed bool
	// Text is what the service answered, or why it was not sent or is not
	// known, in words that are not garam's.
	Text string
}

// World is what a card points at, kept outside the cards. Its reads can
// wait on a server, so none is made first under the messages' lock.
type World interface {
	// Contacts answers the names of those of ids that bot can write to
	// now, by ID.
	Contacts(ctx context.Context, bot string, ids []string) (map[string]string, error)
	// Name answers what the participant id is called.
	Name(ctx context.Context, id string) (string, error)
	// Connector answers what the connector id is called, false for none.
	Connector(ctx context.Context, id string) (string, bool, error)
	// Server answers the address the connector id is called at, false for
	// none.
	Server(ctx context.Context, id string) (Place, bool, error)
	// Call calls tool of the connector id once.
	Call(ctx context.Context, id string, at Place, tool string, arguments json.RawMessage) Outcome
	// Own does once what bot asked for by garam's own tool, held to
	// GitHub's number repository.
	Own(ctx context.Context, bot string, repository int64, tool string, arguments json.RawMessage) Outcome
	// Skill answers the skill id as it can be added to bot, false where
	// it cannot be. It is read from this PC alone.
	Skill(ctx context.Context, bot, id string) (Offer, bool, error)
	// AddSkill has bot given the text pin names and answers the ID it
	// reads it by. Another text by now is card.ErrChanged.
	AddSkill(ctx context.Context, bot string, pin SkillPin) (string, error)
	// Held answers the held task or comment id, false where it no longer
	// waits.
	Held(ctx context.Context, ref Ref, id string) (Held, bool, error)
	// Decide approves or refuses the held task or comment id. An
	// approval that ended it short is an *Ended.
	Decide(ctx context.Context, ref Ref, id string, d Decision) error
	// Asking says whether the task page still asks question.
	Asking(ctx context.Context, page, question string) (bool, error)
	// Answer answers the task's question as the owner, with the button
	// pick or in words.
	Answer(ctx context.Context, page, question, pick, words string) error
}
