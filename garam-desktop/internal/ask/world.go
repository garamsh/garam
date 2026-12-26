package ask

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Messages is what the cards need of the hub's messages.
// message.Service is it.
type Messages interface {
	Deciding(f func() error) error
	Turn(ctx context.Context, id string) (message.Message, error)
	InHandOf(ctx context.Context, bot string) (message.Message, bool, error)
	Following(asked message.Message, body, card, note string) (message.Message, error)
	UseTool(ctx context.Context, bot, tool string) error
	Requests(ctx context.Context) ([]message.Request, error)
}

// Permissions checks a grant that is about to be given.
type Permissions interface {
	Grantable(ctx context.Context, g permission.Grant) (permission.Grant, error)
}

// Held is a task or a comment that waits for the owner.
type Held struct {
	// To is whom it is for, as their name.
	To, Title, Body string
}

// World is what a card points at, kept outside the cards.
type World interface {
	// Contacts answers the names of those bot can write to now, by ID.
	Contacts(ctx context.Context, bot string) (map[string]string, error)
	// Name answers what the participant id is called.
	Name(ctx context.Context, id string) (string, error)
	// Connector answers what the connector id is called, false for none.
	Connector(ctx context.Context, id string) (string, bool, error)
	// Held answers the held task or comment id, false where it no longer
	// waits.
	Held(ctx context.Context, ref Ref, id string) (Held, bool, error)
	// Decide approves or refuses the held task or comment id.
	Decide(ctx context.Context, ref Ref, id string, allow, forGood bool) error
	// Asking says whether the task page still asks question.
	Asking(ctx context.Context, page, question string) (bool, error)
	// Answer answers the task's question as the owner, with the button
	// pick or in words.
	Answer(ctx context.Context, page, question, pick, words string) error
}
